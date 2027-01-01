package main

import (
	"context"
	app "github.com/agoXQ/QuantLab/app/user/application/passwordreset"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/password"
	pg "github.com/agoXQ/QuantLab/app/user/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/interfaces/reset"
	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	wire "github.com/agoXQ/QuantLab/pkg/resetwire"
	"log"
	"net/http"
	"os"
)

func startReset(sc *svc.ServiceContext) *http.Server {
	if os.Getenv("QUANTLAB_RESET_ENABLED") != "true" {
		return nil
	}
	cfg, e := wire.Load()
	if e != nil {
		log.Fatal("invalid reset configuration")
	}
	key, e := os.ReadFile(os.Getenv("QUANTLAB_RESET_PROOF_KEY_FILE"))
	if e != nil || len(key) != 32 || sc.DB == nil {
		log.Fatal("reset store or key unavailable")
	}
	s := &app.Service{Store: pg.ResetStore{DB: sc.DB, ConfigDigest: cfg.Digest, ProtectedIDs: cfg.ProtectedIDs}, Origin: cfg.Origin, Key: key, Hash: password.NewBcryptHasher(sc.Config.Password.BcryptCost), Updated: func(ctx context.Context, id int64) { sc.NotifyReset(ctx, id) }}
	server, e := reset.Listen(cfg, s, sc.TokenIssuer())
	if e != nil {
		log.Fatal("reset listener unavailable")
	}
	return server
}
