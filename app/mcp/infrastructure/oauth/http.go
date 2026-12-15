package oauth

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/time/rate"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code string) { reply(w, 400, map[string]string{"error": code}) }
func unique(v url.Values) bool {
	for _, vals := range v {
		if len(vals) != 1 {
			return false
		}
	}
	return true
}

func (s Store) Handler() http.Handler {
	routes := http.NewServeMux()
	limiter := rate.NewLimiter(rate.Every(time.Second), 10)
	routes.HandleFunc("POST /oauth/register", func(w http.ResponseWriter, r *http.Request) {
		if !limiter.Allow() {
			w.WriteHeader(429)
			return
		}
		var reg struct {
			Redirects []string `json:"redirect_uris"`
			Method    string   `json:"token_endpoint_auth_method"`
		}
		if json.NewDecoder(r.Body).Decode(&reg) != nil || reg.Method != "none" || len(reg.Redirects) != 1 {
			fail(w, "invalid_client_metadata")
			return
		}
		client := uuid.NewString()
		if s.Register(client, reg.Redirects[0]) != nil {
			fail(w, "invalid_redirect_uri")
			return
		}
		reply(w, 201, map[string]any{"client_id": client, "redirect_uris": reg.Redirects, "token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}})
	})
	routes.HandleFunc("GET /oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || !unique(q) || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" {
			fail(w, "invalid_request")
			return
		}
		scopes := strings.Fields(q.Get("scope"))
		if len(scopes) == 0 {
			scopes = []string{"research:guide"}
		}
		id, err := s.Begin(Login{q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge"), q.Get("state"), q.Get("resource"), scopes})
		if err != nil {
			fail(w, "invalid_request")
			return
		}
		http.Redirect(w, r, "/mcp/authorize/"+id, http.StatusFound)
	})
	routes.HandleFunc("POST /oauth/token", s.exchangeHTTP)
	routes.HandleFunc("POST /oauth/revoke", func(w http.ResponseWriter, r *http.Request) {
		if r.ParseForm() != nil || !unique(r.PostForm) {
			fail(w, "invalid_request")
			return
		}
		_, err := s.DB.ExecContext(r.Context(), `UPDATE mcp.grants SET revoked_at=now() WHERE client_id=$1
 AND resource=$2 AND revoked_at IS NULL AND id IN(SELECT grant_id FROM mcp.tokens WHERE digest=$3)`, r.PostForm.Get("client_id"), s.Resource, digest(r.PostForm.Get("token")))
		if err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		routes.ServeHTTP(w, r)
	})
}
func (s Store) exchangeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil || !unique(r.PostForm) {
		fail(w, "invalid_request")
		return
	}
	q := r.PostForm
	var p Pair
	var err error
	switch q.Get("grant_type") {
	case "authorization_code":
		p, err = s.Exchange(q.Get("client_id"), q.Get("redirect_uri"), q.Get("resource"), q.Get("code"), q.Get("code_verifier"))
	case "refresh_token":
		// Single-resource grants may omit the indicator during refresh.
		// Explicit empty or mismatched values still fail. redeem checks the stored binding.
		resource := q.Get("resource")
		if !q.Has("resource") {
			resource = s.Resource
		}
		p, err = s.Refresh(q.Get("client_id"), resource, q.Get("refresh_token"))
		if err == refreshBusy {
			w.Header().Set("Retry-After", "1")
			reply(w, http.StatusServiceUnavailable, map[string]string{"error": "temporarily_unavailable"})
			return
		}
	default:
		fail(w, "unsupported_grant_type")
		return
	}
	if err != nil {
		fail(w, "invalid_grant")
		return
	}
	a, err := s.principal(r.Context(), p.Access)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	reply(w, 200, map[string]any{"access_token": p.Access, "refresh_token": p.Refresh, "token_type": "Bearer", "expires_in": int(time.Until(a.Expires).Seconds()), "scope": strings.Join(a.Scopes, " ")})
}

type Principal struct {
	ConfirmationVersion int32
	Owner               int64
	Grant, Client       string
	Scopes              []string
	Expires             time.Time
}
type principalKey struct{}

func Current(ctx context.Context) (Principal, bool) {
	v, ok := ctx.Value(principalKey{}).(Principal)
	return v, ok
}
func (s Store) principal(ctx context.Context, access string) (Principal, error) {
	var a Principal
	e := s.DB.QueryRowContext(ctx, `SELECT g.owner_id,g.id,g.client_id,g.scopes,t.expires_at,g.confirmation_version
 FROM mcp.tokens t JOIN mcp.grants g ON g.id=t.grant_id WHERE t.digest=$1 AND t.kind='access'
 AND t.expires_at>now() AND g.expires_at>now() AND g.resource=$2 AND g.revoked_at IS NULL`, digest(access), s.Resource).Scan(&a.Owner, &a.Grant, &a.Client, pq.Array(&a.Scopes), &a.Expires, &a.ConfirmationVersion)
	return a, e
}
func (s Store) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		a, e := s.principal(r.Context(), token)
		if !ok || e != nil || len(r.Header.Values("Authorization")) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", resource_metadata="`+strings.TrimSuffix(s.Resource, "/mcp")+`/.well-known/oauth-protected-resource/mcp"`)
			w.WriteHeader(401)
			return
		}
		r.Header.Del("Authorization")
		r.Header.Del("X-User-Id")
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, a)))
	})
}
