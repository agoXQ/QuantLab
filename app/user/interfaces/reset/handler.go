package reset

import (
	"context"
	"encoding/json"
	"errors"
	app "github.com/agoXQ/QuantLab/app/user/application/passwordreset"
	d "github.com/agoXQ/QuantLab/app/user/domain/passwordreset"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	wire "github.com/agoXQ/QuantLab/pkg/resetwire"
	"github.com/google/uuid"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func Listen(c wire.Config, s *app.Service, j *token.JWTIssuer) (*http.Server, error) {
	if s.Store == nil || len(s.Key) != 32 {
		return nil, errors.New("reset prerequisites missing")
	}
	ln, e := net.Listen("unix", c.Socket)
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(c.Socket, 0660); e != nil {
		ln.Close()
		return nil, e
	}
	server := &http.Server{ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, Handler: Handler(c, s, j)}
	go server.Serve(ln)
	return server, nil
}
func Handler(c wire.Config, s *app.Service, j *token.JWTIssuer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		fail := func(code int, msg string) { wire.Reply(w, id, code, msg, nil, 0) }
		defer func() {
			if recover() != nil {
				fail(503, "RESULT_UNKNOWN")
			}
		}()
		op, ok := wire.Operation(r.URL.Path)
		if !ok || r.Method != "POST" || uuid.Validate(id) != nil || r.Header.Get("X-Policy") != c.Digest {
			fail(503, "UNAVAILABLE")
			return
		}
		var caller token.AccessIdentity
		admin := strings.HasPrefix(r.URL.Path, wire.Admin)
		if admin || r.Header.Get("Authorization") != "" {
			raw, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !found {
				fail(401, "LOGIN_REQUIRED")
				return
			}
			who, e := j.VerifyAccessIdentity(raw)
			if e == token.ErrSessionUnavailable {
				fail(503, "UNAVAILABLE")
				return
			}
			if e != nil {
				fail(401, "LOGIN_REQUIRED")
				return
			}
			caller = who
		}
		body, ok := wire.Read(r, op)
		var input app.Request
		if !ok || json.Unmarshal(body, &input) != nil {
			fail(400, "INVALID_INPUT")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		result := s.Execute(ctx, id, op, d.Identity{UserID: caller.UserID, Version: caller.Version, ExpiresAt: caller.ExpiresAt}, input)
		wire.Reply(w, id, result.Status, result.Reason, result.Data, result.Retry)
	})
}
