// Package serveraddr centralizes the optional host binding for HTTP listeners.
package serveraddr

import (
	"net"
	"os"
	"strconv"
)

// HTTP retains local development defaults. Production sets the host to loopback.
func HTTP(port int) string {
	host := os.Getenv("QUANTLAB_HTTP_HOST")
	if host == "" {
		host = "0.0.0.0"
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}
