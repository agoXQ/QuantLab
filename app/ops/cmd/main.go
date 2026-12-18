package main

import (
	"github.com/agoXQ/QuantLab/app/ops"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	const path = "/run/quantlab-ops/query.sock"
	if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSocket != 0 {
		if e = os.Remove(path); e != nil {
			log.Fatal(e)
		}
	}
	l, e := net.Listen("unix", path)
	if e != nil {
		log.Fatal(e)
	}
	if e = os.Chmod(path, 0660); e != nil {
		log.Fatal(e)
	}
	s := http.Server{Handler: ops.New("http://loki:3100", "http://prometheus:9090"), ReadTimeout: 3 * time.Second, WriteTimeout: 7 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(s.Serve(l))
}
