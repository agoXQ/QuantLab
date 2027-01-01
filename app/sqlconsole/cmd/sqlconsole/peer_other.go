//go:build !linux

package main

import "net"

// A missing peer credential check must never relax access on other platforms.
func permitted(*net.UnixConn, uint32) bool { return false }
