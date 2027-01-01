package main

import (
	"bytes"
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	u "github.com/agoXQ/QuantLab/app/user/application/user"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/password"
	pg "github.com/agoXQ/QuantLab/app/user/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc"
	"log"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestResetProxy(t *testing.T) {
	b, e := os.ReadFile("../../deploy/production/nginx.conf")
	if e != nil {
		t.Fatal(e)
	}
	for _, ensure := range []string{"location = /reset-password", "password-reset/", "Referrer-Policy", "frame-ancestors 'none'", "proxy_set_header Authorization"} {
		if !strings.Contains(string(b), ensure) {
			t.Error("missing proxy safeguard", ensure)
		}
	}
}
func TestResetFailClosed(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	r.exec(t, "update auth_reset_policy set protected_ids='{1,2,42}';update auth_reset_policy set protected_ids='{1,2}'")
	r.call(t, "inspect", obj{"token": tok}, 410)
}
func TestResetRollbackSwitch(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	r.exec(t, "update auth_reset_policy set enabled=false")
	r.call(t, "complete", form(tok, "must-fail"), 503)
	r.exec(t, "update auth_reset_policy set enabled=true")
	r.call(t, "inspect", obj{"token": tok}, 410)
}

type sessionDB struct {
	user.UserServiceClient
	db *sql.DB
}

func (s sessionDB) CheckSession(ctx context.Context, in *user.CheckSessionRequest, _ ...grpc.CallOption) (*user.CheckSessionResponse, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, "select exists(select from app_user where id=$1 and session_version=$2)", in.GetUserId(), in.GetSessionVersion()).Scan(&ok)
	return &user.CheckSessionResponse{Valid: &ok}, err
}
func TestResetTwoDevices(t *testing.T) {
	r := setupReset(t)
	ctx := context.Background()
	repo := pg.NewUserRepository(r.db)
	j := r.jwt
	hasher := password.NewBcryptHasher(4)
	service := u.NewService(u.Dependencies{Users: repo, Tokens: j, RefreshVerifier: token.NewRefreshVerifier(j), Hasher: hasher})
	login := func(email, pw string) (*u.LoginResult, error) {
		return service.Login(ctx, u.LoginRequest{Email: email, Password: pw})
	}
	const email = "user42@example.org"
	r.exec(t, "update app_user set strategy_count=12,backtest_count=7,bio='private',membership_tier='FREE' where id=42")
	var devices []*u.LoginResult
	for range 2 {
		d, e := login(email, "prior-password")
		if e != nil {
			t.Fatal(e)
		}
		devices = append(devices, d)
	}
	other, e := login("user43@example.org", "prior-password")
	if e != nil {
		t.Fatal(e)
	}
	before, _ := repo.Get(ctx, 42)
	var buf bytes.Buffer
	out := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(out)
	tok, _ := r.issue(t)
	r.call(t, "complete", form(tok, "reset-marker-private"), 200)
	r.call(t, "complete", form(tok, "reset-marker-repeat"), 410)
	// Recreate the verifier after disabling issuance. The feature switch must
	// have no bearing on revocation.
	t.Setenv("QUANTLAB_RESET_ENABLED", "false")
	sc := &svc.ServiceContext{TokenVerifier: j, User: sessionDB{db: r.db}}
	h, _ := gatewayHTTP(sc)
	for _, d := range devices {
		req := httptest.NewRequest("GET", "/api/v1/users/42", nil)
		req.Header.Set("Authorization", "Bearer "+d.AccessToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatalf("old access got %d", w.Code)
		}
		if _, e = service.RefreshToken(ctx, u.RefreshTokenRequest{RefreshToken: d.RefreshToken}); e == nil {
			t.Fatal("old refresh accepted")
		}
	}
	if _, e = login(email, "prior-password"); e == nil {
		t.Fatal("old password accepted")
	}
	if e = repo.RecordLogin(ctx, before); e == nil {
		t.Fatal("late login accepted")
	}
	if e = repo.SavePassword(ctx, before); e == nil {
		t.Fatal("late password accepted")
	}
	fresh, e := login(email, "reset-marker-private")
	if e != nil {
		t.Fatal(e)
	}
	for _, d := range []*u.LoginResult{fresh, other} {
		if _, e = sc.TokenVerifier.VerifyAccessIdentity(d.AccessToken); e != nil {
			t.Fatal(e)
		}
		if _, e = service.RefreshToken(ctx, u.RefreshTokenRequest{RefreshToken: d.RefreshToken}); e != nil {
			t.Fatal(e)
		}
	}
	after, e := repo.Get(ctx, 42)
	if e != nil || after.Bio != "private" || after.StrategyCount != 12 || after.BacktestCount != 7 || after.Email != email || after.MembershipTier != before.MembershipTier {
		t.Fatal("unrelated data changed")
	}
	var audit string
	e = r.db.QueryRow("select json_agg(a)::text from auth_reset_audit a").Scan(&audit)
	if e != nil {
		t.Fatal(e)
	}
	for _, secret := range []string{tok, "reset-marker", "prior-password", after.PasswordHash, before.PasswordHash, email} {
		if strings.Contains(audit+buf.String(), secret) {
			t.Fatal("private value in log or audit")
		}
	}
	if !strings.Contains(audit, "LINK_HOLDER") || !strings.Contains(audit, "PRIOR_PRIVATE") {
		t.Fatal("audit incomplete")
	}
}
func TestResetOutage(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	r.exec(t, "alter table app_user add constraint reject_rotation check(session_version=0)")
	r.call(t, "complete", form(tok, "next-password"), 503)
	r.exec(t, "alter table app_user drop constraint reject_rotation")
	r.call(t, "inspect", obj{"token": tok}, 200)
	r.call(t, "complete", form(tok, "next-password"), 200)
}
