// Command sqlconsole serves the dedicated Gateway group on a local Unix socket.
package main

import (
	"context"
	"errors"
	"github.com/agoXQ/QuantLab/app/sqlconsole/internal/console"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type guarded struct {
	net.Listener
	uid uint32
}

func (g guarded) Accept() (net.Conn, error) {
	for {
		c, err := g.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if u, ok := c.(*net.UnixConn); ok && permitted(u, g.uid) {
			return c, nil
		}
		c.Close()
	}
}
func main() {
	if err := serve(); err != nil {
		log.Fatal("sql console unavailable")
	}
}
func serve() error {
	const socket = "/run/quantlab-sql/console.sock"
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	cfg, e := console.ReadConfig("/etc/ql-sql/config.json")
	if e != nil {
		return e
	}
	if !cfg.Enabled {
		<-ctx.Done()
		return nil
	}
	svc, e := console.Open(ctx, cfg)
	if e != nil {
		return e
	}
	defer svc.Close()
	if info, err := os.Lstat(socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("unexpected socket path")
		}
		c, err := net.DialTimeout("unix", socket, time.Second)
		if err == nil {
			c.Close()
			return errors.New("in use")
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return err
		}
		if err = os.Remove(socket); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if e = os.Chmod(socket, 0660); e != nil {
		return e
	}
	srv := &http.Server{Handler: svc, ReadTimeout: 3 * time.Second, WriteTimeout: 6 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				shutdown, cancel := context.WithTimeout(context.Background(), 7*time.Second)
				defer cancel()
				_ = srv.Shutdown(shutdown)
				return
			case <-ticker.C:
				tick, cancel := context.WithTimeout(ctx, 8*time.Second)
				if svc.Reconcile(tick) != nil {
					log.Print("sql console reconciliation unavailable")
				}
				cancel()
			}
		}
	}()
	err = srv.Serve(guarded{listener, *cfg.GatewayUID})
	stop()
	<-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
