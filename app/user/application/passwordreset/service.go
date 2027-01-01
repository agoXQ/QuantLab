package passwordreset

import (
	"context"
	"crypto/hmac"
	"errors"
	userErr "github.com/agoXQ/QuantLab/app/user/domain/errors"
	d "github.com/agoXQ/QuantLab/app/user/domain/passwordreset"
	"github.com/google/uuid"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

type Hasher interface {
	Verify(string, string) error
	Hash(string) (string, error)
}
type Service struct {
	Store   d.Store
	Key     []byte
	Origin  string
	Hash    Hasher
	Updated func(context.Context, int64)
}
type Request struct {
	Email         string  `json:"email"`
	Target        string  `json:"target_id"`
	Proof         string  `json:"proof"`
	Until         string  `json:"proof_until"`
	Previous      *string `json:"previous_id"`
	Issue         string  `json:"issue_id"`
	Verified      bool    `json:"verified"`
	Method        string  `json:"method"`
	Reason        string  `json:"reason"`
	AdminPassword string  `json:"admin_password"`
	Token         string  `json:"token"`
	Password      string  `json:"password"`
	Confirmation  string  `json:"confirmation"`
}
type Data = map[string]any
type Result struct {
	Status int
	Reason string
	Data   Data
	Retry  int
}

func Fail(status int, reason string) Result { return Result{Status: status, Reason: reason} }
func success(data Data) Result              { return Result{Status: 200, Reason: "OK", Data: data} }
func wait(n int) Result                     { return Result{429, "RATE_LIMITED", nil, n} }

var down = Fail(503, "UNAVAILABLE")
var invalid = Fail(410, "LINK_INVALID")
var stale = Fail(409, "STALE_TARGET")
var denied = Fail(403, "DENIED")
var bad = Fail(400, "INVALID_INPUT")

func (s *Service) Execute(ctx context.Context, id, op string, caller d.Identity, in Request) (result Result) {
	public := op == "inspect" || op == "complete"
	ev := &d.Event{Request: id, Action: op, ActorType: "ADMIN", Actor: caller.UserID}
	if public {
		ev.ActorType = "LINK_HOLDER"
		ev.Actor = 0
	}
	if s.Store.Record(ctx, *ev, "START") != nil {
		return down
	}
	defer func() {
		if result.Status != 200 && result.Reason != "RESULT_UNKNOWN" {
			if s.Store.Record(ctx, *ev, result.Reason) != nil {
				result = down
			}
		}
	}()
	if !public && caller.UserID != 1 && op != "access" {
		return denied
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if op == "lookup" || op == "issue" {
		a, e := mail.ParseAddress(in.Email)
		if e != nil || a.Address != in.Email || len(in.Email) > 256 {
			return bad
		}
	}
	var target int64
	var email string
	var before d.Account
	var hash string
	var e error
	switch op {
	case "access":
	case "lookup":
		email = in.Email
	case "issue", "revoke":
		target, e = strconv.ParseInt(in.Target, 10, 64)
		if e != nil || target <= 1 || in.Target != strconv.FormatInt(target, 10) {
			return denied
		}
		ev.Target = target
		if op == "issue" {
			if !in.Verified || (in.Method != "PRIOR_PRIVATE" && in.Method != "AUTHENTICATED_CONTACT") || (in.Reason != "FORGOT" && in.Reason != "REISSUE") || len(in.AdminPassword) < 1 || len(in.AdminPassword) > 72 {
				return bad
			}
			ev.Method = in.Method
			ev.Reason = in.Reason
			before, e = s.Store.Account(ctx, 1)
			if e != nil {
				return down
			}
			if before.Status != 1 || before.Session != caller.Version {
				return denied
			}
			n, release, e := s.Store.Reserve(ctx, "admin:1", 10*time.Minute, 5)
			if e != nil {
				return down
			}
			if n > 0 {
				return wait(n)
			}
			if s.Hash.Verify(before.Hash, in.AdminPassword) != nil {
				return Fail(403, "REAUTH_FAILED")
			}
			if release() != nil {
				return down
			}
		}
	case "inspect", "complete":
		digest := d.Digest(in.Token)
		if digest == nil {
			return invalid
		}
		target, e = s.Store.ByDigest(ctx, digest)
		if e == nil && target == 0 {
			return invalid
		}
		if e != nil {
			return down
		}
	default:
		return bad
	}
	// For a submission, release the first lock before bcrypt and check the
	// entire snapshot again under the final transaction.
	if op == "complete" {
		tx, snap, e := s.Store.Lock(ctx, target, "")
		if e != nil {
			return down
		}
		tx.Rollback()
		if !valid(snap, in.Token) {
			return invalid
		}
		ev.Issue = snap.Link.ID
		ev.Issuer = 1
		ev.Target = target
		if conflict(snap, caller) {
			return Fail(409, "ACCOUNT_CONFLICT")
		}
		n, _, e := s.Store.Reserve(ctx, "submit:"+snap.Link.ID, time.Minute, 5)
		if e != nil {
			return down
		}
		if n > 0 {
			return wait(n)
		}
		if len(in.Password) < 8 || len(in.Password) > 72 {
			return Fail(422, "PASSWORD_LENGTH")
		}
		if in.Password != in.Confirmation {
			return Fail(422, "PASSWORD_MISMATCH")
		}
		before = snap.Target
		if err := s.Hash.Verify(before.Hash, in.Password); err == nil {
			return Fail(422, "PASSWORD_UNCHANGED")
		} else if !errors.Is(err, userErr.ErrInvalidCredentials) {
			return down
		}
		hash, e = s.Hash.Hash(in.Password)
		if e != nil {
			return down
		}
	}
	tx, a, e := s.Store.Lock(ctx, target, email)
	if e != nil {
		return down
	}
	defer tx.Rollback()
	ev.Target = a.Target.ID
	if !public && caller.UserID == 1 && (a.Actor.Status != 1 || a.Actor.Session != caller.Version || !caller.ExpiresAt.After(a.Now)) {
		return denied
	}
	if public {
		if !valid(a, in.Token) {
			return invalid
		}
		ev.Issue = a.Link.ID
		ev.Issuer = 1
		if conflict(a, caller) {
			return Fail(409, "ACCOUNT_CONFLICT")
		}
	}
	var data Data
	switch op {
	case "access":
		data = Data{"enabled": caller.UserID == 1}
	case "lookup":
		data = Data{"found": false}
		if a.Target.ID != 0 && strings.EqualFold(a.Target.Email, in.Email) {
			data = Data{"found": true, "target_id": strconv.FormatInt(a.Target.ID, 10), "email_hint": d.MaskEmail(a.Target.Email), "username_hint": d.Mask(a.Target.Name), "eligible": a.Eligible()}
			if a.Link.ID != "" {
				a.Link.State = a.State()
				data["latest"] = a.Link
			}
			if a.Eligible() {
				until := a.Now.Add(5 * time.Minute).UTC().Format(time.RFC3339Nano)
				data["proof_until"] = until
				data["proof"] = a.Proof(s.Key, until)
			}
		}
	case "issue":
		if !a.Eligible() || before.Eligibility != a.Actor.Eligibility || before.Hash != a.Actor.Hash || !strings.EqualFold(in.Email, a.Target.Email) || !a.Matches(s.Key, in.Until, in.Proof) {
			return stale
		}
		prev := ""
		if in.Previous != nil {
			prev = *in.Previous
		}
		if prev != a.Link.ID {
			return stale
		}
		if n := a.Remaining(); n > 0 {
			return wait(n)
		}
		secret, digest, e := d.NewToken()
		if e != nil {
			return down
		}
		ev.Issuer = 1
		if a.Link.State == "PENDING" {
			ev.Issue = a.Link.ID
			state := a.State()
			if state == "PENDING" {
				state = "REPLACED"
			}
			if tx.Record(ctx, *ev, state) != nil {
				return down
			}
		}
		ev.Issue = uuid.NewString()
		if tx.Put(a, ev.Issue, digest) != nil {
			return down
		}
		data = Data{"link": s.Origin + "/reset-password#token=" + secret, "latest": d.Link{ID: ev.Issue, State: "PENDING", Issued: a.Now, Expires: a.Now.Add(15 * time.Minute), Next: a.Now.Add(time.Minute)}}
	case "revoke":
		if a.Link.ID == "" || in.Issue != a.Link.ID {
			return stale
		}
		ev.Issue = a.Link.ID
		ev.Issuer = 1
		switch a.State() {
		case "USED":
			return Fail(409, "ALREADY_USED")
		case "REVOKED":
		case "PENDING":
			if tx.CloseLink(a, "REVOKED") != nil {
				return down
			}
		default:
			return stale
		}
		data = Data{"issue_id": a.Link.ID, "state": "REVOKED"}
	case "inspect":
		data = Data{"username_hint": d.Mask(a.Target.Name), "expires_at": a.Link.Expires}
	case "complete":
		if before.Hash != a.Target.Hash || before.Eligibility != a.Target.Eligibility {
			return invalid
		}
		if tx.Consume(a, hash) != nil {
			return down
		}
		data = Data{"completed": true}
	}
	if tx.Record(ctx, *ev, "OK") != nil {
		return down
	}
	if tx.Commit() != nil {
		return Fail(503, "RESULT_UNKNOWN")
	}
	if op == "complete" && s.Updated != nil {
		s.Updated(ctx, target)
	}
	return success(data)
}

func conflict(a d.Snapshot, c d.Identity) bool {
	return c.UserID != 0 && (a.Target.ID != c.UserID || c.Version != a.Target.Session)
}
func valid(a d.Snapshot, tok string) bool {
	return a.State() == "PENDING" && hmac.Equal(d.Digest(tok), a.Link.Digest)
}
