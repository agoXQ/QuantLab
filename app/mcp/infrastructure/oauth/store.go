// Package oauth stores each authorization as a separate revocable token family.
package oauth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/ory/fosite"
	"github.com/ory/fosite/token/hmac"
)

//go:embed schema.sql
var schema string
var refreshBusy = errors.New("refresh already in progress")
var invalid = errors.New("invalid_grant")
var verifierFormat = regexp.MustCompile(`^[a-zA-Z0-9._~-]{43,128}$`)

type Store struct {
	DB       *sql.DB
	Secret   []byte
	Resource string
}
type Pair struct{ Access, Refresh string }

func (s Store) Migrate() error { _, e := s.DB.Exec(schema); return e }
func (s Store) token() (string, error) {
	h := hmac.HMACStrategy{Config: &fosite.Config{GlobalSecret: s.Secret}}
	v, _, e := h.Generate(context.Background())
	return v, e
}
func digest(v string) []byte { h := sha256.Sum256([]byte(v)); return h[:] }
func callbackURL(raw string) (*url.URL, bool) {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return nil, false
	}
	local := u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
	return u, local || u.Scheme == "https"
}
func match(registered, redirect string) bool {
	r, ok := callbackURL(registered)
	if !ok {
		return false
	}
	d, ok := callbackURL(redirect)
	if !ok {
		return false
	}
	if r.Scheme == "http" && d.Scheme == "http" && r.Hostname() == d.Hostname() {
		d.Host = r.Host
		return r.String() == d.String()
	}
	return registered == redirect
}
func (s Store) Register(client, callback string) error {
	if _, ok := callbackURL(callback); !ok || client == "" {
		return invalid
	}
	_, e := s.DB.Exec("INSERT INTO mcp.clients(client_id,callback) VALUES($1,$2)", client, callback)
	return e
}

func (s Store) Exchange(client, callback, resource, code, verifier string) (Pair, error) {
	if resource != s.Resource || !verifierFormat.MatchString(verifier) {
		return Pair{}, invalid
	}
	return s.redeem(client, code, callback, base64.RawURLEncoding.EncodeToString(digest(verifier)))
}
func (s Store) Refresh(client, resource, refresh string) (Pair, error) {
	if resource != s.Resource {
		return Pair{}, invalid
	}
	return s.redeem(client, refresh, "", "")
}

// Only the most recently consumed refresh can be a near-simultaneous duplicate.
// Never return the winning credentials or move the cutoff on a retry.
func refreshConflict(age time.Duration, latest bool) bool {
	return latest && age >= 0 && age < 250*time.Millisecond
}

func (s Store) redeem(client, raw, callback, challenge string) (Pair, error) {
	tx, e := s.DB.Begin()
	if e != nil {
		return Pair{}, e
	}
	defer tx.Rollback()
	var id string
	var usedAt sql.NullTime
	key := digest(raw)
	if challenge != "" {
		e = tx.QueryRow(`SELECT grant_id,used_at FROM mcp.codes WHERE digest=$1
 AND callback=$2 AND challenge=$3 AND expires_at>now() FOR UPDATE`, key, callback, challenge).Scan(&id, &usedAt)
	} else {
		e = tx.QueryRow(`SELECT grant_id,used_at FROM mcp.tokens WHERE digest=$1
 AND kind='refresh' AND expires_at>clock_timestamp() FOR UPDATE NOWAIT`, key).Scan(&id, &usedAt)
		var pgErr *pq.Error
		if errors.As(e, &pgErr) && pgErr.Code == "55P03" {
			return Pair{}, refreshBusy
		}
	}
	if e != nil {
		return Pair{}, e
	}
	// Evaluate the deadline only after FOR UPDATE has acquired the grant lock.
	var active bool
	e = tx.QueryRow(`WITH locked_grant AS MATERIALIZED (
 SELECT revoked_at,expires_at FROM mcp.grants
 WHERE id=$1 AND client_id=$2 AND resource=$3 FOR UPDATE
)
SELECT revoked_at IS NULL AND expires_at>clock_timestamp() FROM locked_grant`, id, client, s.Resource).Scan(&active)
	if e != nil {
		return Pair{}, e
	}
	if !active {
		return Pair{}, invalid
	}
	if usedAt.Valid {
		if challenge != "" {
			return Pair{}, invalid
		}

		// Read after locking the grant so a completed successor rotation is visible.
		// Equal timestamps are ambiguous and must not exempt an older generation.
		var checked time.Time
		var latest bool
		e = tx.QueryRow(`SELECT clock_timestamp(), NOT EXISTS (
 SELECT 1 FROM mcp.tokens WHERE grant_id=$1 AND kind='refresh' AND digest<>$2 AND used_at >= $3
)`, id, key, usedAt.Time).Scan(&checked, &latest)
		if e != nil {
			return Pair{}, e
		}
		if refreshConflict(checked.Sub(usedAt.Time), latest) {
			return Pair{}, refreshBusy
		}

		if _, e = tx.Exec("UPDATE mcp.grants SET revoked_at=now() WHERE id=$1", id); e != nil {
			return Pair{}, e
		}
		if e = tx.Commit(); e != nil {
			return Pair{}, e
		}
		return Pair{}, invalid
	}
	stmt := "UPDATE mcp.tokens SET used_at=clock_timestamp() WHERE digest=$1"
	if challenge != "" {
		stmt = "UPDATE mcp.codes SET used_at=now() WHERE digest=$1"
	}
	if _, e = tx.Exec(stmt, key); e != nil {
		return Pair{}, e
	}
	a, e := s.token()
	if e != nil {
		return Pair{}, e
	}
	r, e := s.token()
	if e != nil {
		return Pair{}, e
	}
	_, e = tx.Exec(`INSERT INTO mcp.tokens(digest,grant_id,kind,expires_at)
 SELECT $1::bytea,id,'access',least(expires_at,now()+interval '15 minutes') FROM mcp.grants WHERE id=$3
 UNION ALL SELECT $2::bytea,id,'refresh',expires_at FROM mcp.grants WHERE id=$3`, digest(a), digest(r), id)
	if e != nil {
		return Pair{}, e
	}
	if e = tx.Commit(); e != nil {
		return Pair{}, e
	}
	return Pair{a, r}, nil
}
func (s Store) Owner(access string) (int64, error) {
	a, e := s.principal(context.Background(), access)
	return a.Owner, e
}
