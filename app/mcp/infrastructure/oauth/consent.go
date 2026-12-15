package oauth

import (
	"database/sql"
	"encoding/base64"
	"net/url"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

type Login struct {
	Client, Callback, Challenge, State, Resource string
	Scopes                                       []string
}
type Consent struct {
	Client   string    `json:"client_id"`
	Callback string    `json:"redirect_uri"`
	Scopes   []string  `json:"scopes"`
	Expires  time.Time `json:"expires_at"`
}
type Decision struct {
	ConfirmationVersion int32    `json:"confirmation_version"`
	Approve             bool     `json:"approve"`
	Scopes              []string `json:"scopes"`
	Minutes             int      `json:"minutes"`
	Tasks               int      `json:"tasks"`
}

func (s Store) Begin(l Login) (string, error) {
	b, e := base64.RawURLEncoding.Strict().DecodeString(l.Challenge)
	if e != nil || len(b) != 32 || len(l.Challenge) != 43 || l.State == "" || len(l.State) > 1024 || l.Resource != s.Resource || len(l.Scopes) == 0 {
		return "", invalid
	}
	for _, v := range l.Scopes {
		switch v {
		case "research:guide", "strategy:read", "strategy:write", "backtest:read", "backtest:run":
		default:
			return "", invalid
		}
	}
	var registered string
	if e = s.DB.QueryRow("SELECT callback FROM mcp.clients WHERE client_id=$1", l.Client).Scan(&registered); e != nil {
		return "", e
	}
	if !match(registered, l.Callback) {
		return "", invalid
	}
	id := uuid.NewString()
	_, e = s.DB.Exec(`INSERT INTO mcp.oauth_transactions(id,client_id,callback,state,resource,challenge,scopes,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,now()+interval '10 minutes')`, id, l.Client, l.Callback, l.State, l.Resource, l.Challenge, pq.Array(l.Scopes))
	return id, e
}

// Bind ties the action to the signed-in website account on first display.
func (s Store) Bind(id string, owner int64) (Consent, error) {
	if owner < 1 {
		return Consent{}, invalid
	}
	var c Consent
	e := s.DB.QueryRow(`UPDATE mcp.oauth_transactions SET owner_id=$2 WHERE id=$1 AND
 (owner_id IS NULL OR owner_id=$2) AND resource=$3 AND decided_at IS NULL AND expires_at>now()
 RETURNING client_id,callback,scopes,expires_at`, id, owner, s.Resource).Scan(&c.Client, &c.Callback, pq.Array(&c.Scopes), &c.Expires)
	return c, e
}
func (s Store) Decide(id string, owner int64, d Decision) (string, error) {
	tx, e := s.DB.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	var l Login
	e = tx.QueryRow(`UPDATE mcp.oauth_transactions SET decided_at=now()
 WHERE id=$1 AND owner_id=$2 AND resource=$3 AND expires_at>now() AND decided_at IS NULL
 RETURNING client_id,callback,state,challenge,scopes`, id, owner, s.Resource).Scan(&l.Client, &l.Callback, &l.State, &l.Challenge, pq.Array(&l.Scopes))
	if e != nil {
		return "", e
	}
	u, e := url.Parse(l.Callback)
	if e != nil {
		return "", e
	}
	q := u.Query()
	q.Set("state", l.State)
	if d.Approve {
		code, e := s.issue(tx, l, owner, d)
		if e != nil {
			return "", e
		}
		q.Set("code", code)
	} else {
		q.Set("error", "access_denied")
	}
	u.RawQuery = q.Encode()
	if e = tx.Commit(); e != nil {
		return "", e
	}
	return u.String(), nil
}
func (s Store) issue(tx *sql.Tx, l Login, owner int64, d Decision) (string, error) {
	if d.ConfirmationVersion != 0 && (d.ConfirmationVersion != 1 || !slices.Contains(d.Scopes, "strategy:write")) {
		return "", invalid
	}
	if d.Minutes < 1 || d.Minutes > 43200 || d.Tasks < 0 || len(d.Scopes) == 0 || d.Tasks > 0 && !slices.Contains(d.Scopes, "backtest:run") {
		return "", invalid
	}
	for _, scope := range d.Scopes {
		if !slices.Contains(l.Scopes, scope) {
			return "", invalid
		}
	}
	id := uuid.NewString()
	code, e := s.token()
	if e != nil {
		return "", e
	}
	_, e = tx.Exec(`INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at,confirmation_version)
 VALUES($1,$2,$3,$4,$5,now()+make_interval(mins=>$6),$7)`, id, owner, l.Client, s.Resource, pq.Array(d.Scopes), d.Minutes, d.ConfirmationVersion)
	if e != nil {
		return "", e
	}
	if _, e = tx.Exec("INSERT INTO mcp.authorization_limits(grant_id,task_limit) VALUES($1,$2)", id, d.Tasks); e != nil {
		return "", e
	}
	_, e = tx.Exec(`INSERT INTO mcp.codes(digest,grant_id,callback,challenge,expires_at)
 VALUES($1,$2,$3,$4,now()+interval '60 seconds')`, digest(code), id, l.Callback, l.Challenge)
	return code, e
}
