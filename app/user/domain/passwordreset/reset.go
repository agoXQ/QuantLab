package passwordreset

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"

	"encoding/json"
	"math"
	"strings"
	"time"
)

type Account struct {
	ID, Status, Eligibility, Session int64
	Email, Name, Hash                string
}
type Link struct {
	ID                          string    `json:"issue_id"`
	State                       string    `json:"state"`
	Issued                      time.Time `json:"issued_at"`
	Expires                     time.Time `json:"expires_at"`
	Next                        time.Time `json:"next_issue_at"`
	Digest                      []byte    `json:"-"`
	ActorVersion, TargetVersion int64     `json:"-"`
}
type Snapshot struct {
	Actor, Target Account
	Link          Link
	Now           time.Time
	Revision      int64
	Protected     bool
}

func (s Snapshot) Eligible() bool {
	return s.Actor.Status == 1 && s.Target.ID > 1 && s.Target.Status == 1 && !s.Protected
}
func (s Snapshot) State() string {
	l := s.Link
	if l.State != "PENDING" {
		return l.State
	}
	if !s.Eligible() || l.ActorVersion != s.Actor.Eligibility || l.TargetVersion != s.Target.Eligibility {
		return "INVALIDATED"
	}
	if !s.Now.Before(l.Expires) {
		return "EXPIRED"
	}
	return l.State
}
func (s Snapshot) Remaining() int {
	return int(math.Max(0, math.Ceil(s.Link.Next.Sub(s.Now).Seconds())))
}
func (s Snapshot) Proof(key []byte, until string) string {
	b, _ := json.Marshal([]any{s.Actor.ID, s.Target.ID, s.Target.Email, s.Actor.Eligibility, s.Target.Eligibility, s.Revision, s.Link.ID, until})
	m := hmac.New(sha256.New, key)
	m.Write(b)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func (s Snapshot) Matches(key []byte, until, proof string) bool {
	limit, e := time.Parse(time.RFC3339Nano, until)
	return e == nil && s.Now.Before(limit) && hmac.Equal([]byte(proof), []byte(s.Proof(key, until)))
}
func NewToken() (string, []byte, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", nil, e
	}
	token := base64.RawURLEncoding.EncodeToString(b[:])
	return token, Digest(token), nil
}
func Digest(token string) []byte {
	b, e := base64.RawURLEncoding.Strict().DecodeString(token)
	if e != nil || len(b) != 32 || len(token) != 43 {
		return nil
	}
	d := sha256.Sum256(b)
	return d[:]
}
func Mask(s string) string {
	v := []rune(s)
	if len(v) < 2 {
		return "***"
	}
	return string(v[:1]) + "***"
}
func MaskEmail(s string) string {
	local, domain, _ := strings.Cut(s, "@")
	return Mask(local) + "@" + domain
}
