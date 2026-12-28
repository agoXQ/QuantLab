package console

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type object = map[string]any

var actorID = regexp.MustCompile("^[1-9][0-9]{0,18}$")
var tokenID = regexp.MustCompile("^[0-9a-f]{64}$")
var ident = regexp.MustCompile("^[a-z_][a-z0-9_]{0,62}$")
var alias = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")
var uuid = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func secret() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func (s *Service) digest(vals ...any) string {
	h := hmac.New(sha256.New, s.key)
	enc := json.NewEncoder(h)
	for _, v := range vals {
		if err := enc.Encode(v); err != nil {
			panic("invalid binding")
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

type request struct {
	Path, Actor, Token, Session, RequestID string    `json:"-"`
	Expires                                time.Time `json:"-"`
	TargetID                               string    `json:"targetId"`
	SQL                                    string    `json:"sql"`
	ID                                     string    `json:"operationId"`
	Confirmation                           string    `json:"confirmation"`
	Resolve                                bool      `json:"resolvePending"`
	Cursor                                 string    `json:"cursor"`
	Limit                                  int       `json:"limit"`
}

var fields = map[string]string{"access": "", "open": "", "revoke": "", "catalog": "targetId", "query": "targetId sql", "preview": "targetId sql", "confirm": "targetId sql operationId confirmation", "cancel": "operationId", "status": "operationId resolvePending?", "history": "cursor? limit?"}

func parseBody(b []byte, q *request) bool {
	spec, ok := fields[q.Path]
	if !ok {
		return false
	}
	valid := map[string]bool{}
	for _, f := range strings.Fields(spec) {
		valid[strings.TrimSuffix(f, "?")] = !strings.HasSuffix(f, "?")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if tok, e := d.Token(); e != nil || tok != json.Delim('{') {
		return false
	}
	for d.More() {
		k, e := d.Token()
		if e != nil {
			return false
		}
		key, ok := k.(string)
		if !ok {
			return false
		}
		if _, ok := valid[key]; !ok {
			return false
		}
		delete(valid, key)
		v, e := d.Token()
		if e != nil || v == nil {
			return false
		}
		if key != "resolvePending" && key != "limit" {
			if str, ok := v.(string); !ok || str == "" {
				return false
			}
		}
	}
	for _, required := range valid {
		if required {
			return false
		}
	}
	if decode(b, q) != nil {
		return false
	}
	if q.TargetID != "" && !alias.MatchString(q.TargetID) || q.ID != "" && !uuid.MatchString(q.ID) {
		return false
	}
	return q.Limit >= 1 && q.Limit <= 50
}
func (t *target) allowed(actor string) bool {
	if t.DirectSQL && actor != "1" {
		return false
	}
	return slices.Contains(t.Readers, actor) || slices.Contains(t.Admins, actor)
}
func (t *target) writable(actor string) bool {
	return t.WriteEnabled && t.allowed(actor) && slices.Contains(t.Admins, actor)
}
func (t *target) public(actor string) object {
	return object{"targetId": t.ID, "env": t.Env, "database": t.Database, "writeEnabled": t.writable(actor)}
}

var codes = map[string]int{"DENIED": 403, "INVALID_SQL": 400, "UNSUPPORTED": 400, "TOO_LARGE": 413, "UNSAFE_WRITE": 422, "WRITE_LIMIT": 422, "BUSY": 409, "PREVIEW_STALE": 409, "CONSTRAINT": 409, "EXPIRED": 409, "CAPACITY": 429, "TIMEOUT": 504, "AUTH_UNAVAILABLE": 503, "TARGET_UNAVAILABLE": 503, "AUDIT_UNAVAILABLE": 503}

const responseLimit = 2 << 20

func successEnvelope(id string, data any) object {
	return object{"request_id": id, "code": 0, "data": data}
}

func fitsResponse(id string, data any) bool {
	b, err := json.Marshal(successEnvelope(id, data))
	return err == nil && len(b) <= responseLimit
}

func respond(w http.ResponseWriter, id string, data any, err error) {
	code := 200
	out := successEnvelope(id, data)
	if err != nil {
		reason := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "TIMEOUT"
		}
		if codes[reason] == 0 {
			reason = "TARGET_UNAVAILABLE"
		}
		code = codes[reason]
		out = object{"request_id": id, "code": code, "reason": reason, "message": "操作未完成，请核对操作状态"}
	} else if op, ok := data.(object); ok && (op["state"] == "EXECUTING" || op["state"] == "UNKNOWN") {
		code = 202
	}
	b, e := json.Marshal(out)
	if e != nil || len(b) > responseLimit {
		respond(w, id, nil, errors.New("TOO_LARGE"))
		return
	}
	w.WriteHeader(code)
	_, _ = w.Write(b)
}
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	id := r.Header.Get("X-Request-Id")
	if !uuid.MatchString(id) {
		id = newID()
	}
	defer func() {
		if recover() != nil {
			respond(w, id, nil, errors.New("AUDIT_UNAVAILABLE"))
		}
	}()
	q := request{Actor: r.Header.Get("X-Actor"), Token: r.Header.Get("X-Token-Id"), Path: strings.TrimPrefix(r.URL.Path, "/"), RequestID: id, Limit: 20}
	exp, _ := strconv.ParseInt(r.Header.Get("X-Token-Expires"), 10, 64)
	q.Expires = time.Unix(exp, 0)
	if !s.cfg.Enabled || r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("Origin") != s.cfg.Origin || !actorID.MatchString(q.Actor) || !tokenID.MatchString(q.Token) || !s.now().Before(q.Expires) {
		respond(w, id, nil, errors.New("DENIED"))
		return
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
	if e != nil {
		respond(w, id, nil, errors.New("TOO_LARGE"))
		return
	}
	if !parseBody(b, &q) {
		respond(w, id, nil, errors.New("INVALID_SQL"))
		return
	}
	enabled := false
	for _, t := range s.targets {
		enabled = enabled || t.allowed(q.Actor)
	}
	if q.Path == "access" {
		respond(w, id, object{"enabled": enabled}, nil)
		return
	}
	t := s.targets[q.TargetID]
	if !enabled && q.Path != "revoke" || q.TargetID != "" && (t == nil || !t.allowed(q.Actor) || (q.Path == "preview" || q.Path == "confirm") && !t.writable(q.Actor)) {
		respond(w, id, nil, errors.New("DENIED"))
		return
	}
	if len(q.SQL) > 16384 {
		respond(w, id, nil, errors.New("TOO_LARGE"))
		return
	}
	q.Session = s.digest(r.Header.Get("X-SQL-Session"))
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	data, err := s.dispatch(ctx, q, t)
	respond(w, id, data, err)
}
