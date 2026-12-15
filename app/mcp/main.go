// Command mcp starts the QuantLab remote research endpoint.
package main

import (
	"context"
	"database/sql"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	formulapb "github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/control"
	strategy "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc"
)

// During emergency recovery the control channel and workers keep running.
// Only revocation remains exposed over HTTP.
func routesFor(config transport.Config, store oauth.Store, recovery bool) http.Handler {
	routes := http.NewServeMux()
	if config.Enabled {
		if recovery {
			routes.Handle("POST /oauth/revoke", store.Handler())
			return routes
		}
		routes.Handle("/oauth/", store.Handler())
	}
	routes.Handle("/", transport.Handler(config, nil))
	return routes
}

func main() {
	base := os.Getenv("MCP_PUBLIC_ORIGIN")
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" || base != "https://"+u.Host {
		log.Fatal("MCP_PUBLIC_ORIGIN must be an HTTPS origin")
	}
	addr := os.Getenv("MCP_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8190"
	}
	config := transport.Config{Enabled: os.Getenv("MCP_ENABLED") == "true", Origin: base, Issuer: base, Resource: base + "/mcp"}

	recovery := os.Getenv("MCP_RECOVERY_ONLY") == "true"
	var store oauth.Store
	if config.Enabled {
		secret := os.Getenv("MCP_TOKEN_SECRET")
		dsn := os.Getenv("MCP_DB_DSN")
		if len(secret) < 32 || dsn == "" {
			log.Fatal("MCP_TOKEN_SECRET (32 bytes minimum) and MCP_DB_DSN required")
		}
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			log.Fatal("MCP database configuration invalid")
		}
		defer db.Close()
		if db.Ping() != nil {
			log.Fatal("MCP database unreachable")
		}
		store = oauth.Store{DB: db, Secret: []byte(secret), Resource: config.Resource}
		if !recovery {
			creds, err := control.TLSCredentials(false, "quantlab-user.internal")
			if err != nil {
				log.Fatal(err)
			}
			address := os.Getenv("MCP_USER_ADDR")
			if address == "" {
				log.Fatal("MCP_USER_ADDR is required")
			}
			conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(creds))
			if err != nil {
				log.Fatal(err)
			}
			defer conn.Close()
			config.Auth = transport.AccountAuth(store, userpb.NewUserServiceClient(conn))
			if addr := os.Getenv("MCP_FORMULA_ADDR"); addr != "" {
				creds, e := control.TLSCredentials(false, "quantlab-formula.internal")
				if e != nil {
					log.Fatal(e)
				}
				f, e := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
				if e != nil {
					log.Fatal(e)
				}
				defer f.Close()
				config.Formula = formulapb.NewFormulaServiceClient(f)
			}
		}
		if addr := os.Getenv("MCP_STRATEGY_ADDR"); addr != "" {
			creds, e := control.TLSCredentials(false, "quantlab-strategy.internal")
			if e != nil {
				log.Fatal(e)
			}
			f, e := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
			if e != nil {
				log.Fatal(e)
			}
			defer f.Close()
			config.Strategy = strategy.NewStrategyServiceClient(f)
			config.SaveEnabled = !recovery && os.Getenv("MCP_SAVE_ENABLED") == "true"
			config.DialogEnabled = config.SaveEnabled && os.Getenv("MCP_DIALOG_ENABLED") == "true"
			if config.SaveEnabled && !privatecommand.Enabled() {
				log.Fatal("MCP_SAVE_SECRET required for strategy writes")
			}
			if privatecommand.Enabled() {
				config.DrainOnly = !config.SaveEnabled
				go transport.RunDispatcher(context.Background(), store, config.Strategy)
			}
		}
		if addr := os.Getenv("MCP_BACKTEST_ADDR"); addr != "" {
			if len(os.Getenv("MCP_BACKTEST_SECRET")) < 32 {
				log.Fatal("MCP_BACKTEST_SECRET required")
			}
			creds, e := control.TLSCredentials(false, "quantlab-backtest.internal")
			if e != nil {
				log.Fatal(e)
			}
			conn, e := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
			if e != nil {
				log.Fatal(e)
			}
			defer conn.Close()
			config.Backtest = bt.NewBacktestServiceClient(conn)
			config.StopCompare = os.Getenv("MCP_COMPARE_ENABLED") != "true"
			config.StopRuns = os.Getenv("MCP_RUN_ENABLED") != "true"
			go transport.RunCompute(context.Background(), store, config.Backtest)
		}
		if target := os.Getenv("MCP_CONTROL_ADDR"); target != "" {
			service := &control.Service{Store: store, StopGrants: recovery, StopSaves: !config.SaveEnabled}
			go func() { log.Fatal(control.Serve(target, service)) }()
		}
	}
	routes := routesFor(config, store, recovery)
	srv := http.Server{Addr: addr, Handler: routes, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	if config.DialogEnabled {
		srv.WriteTimeout = 150 * time.Second
	}
	log.Fatal(srv.ListenAndServe())
}
