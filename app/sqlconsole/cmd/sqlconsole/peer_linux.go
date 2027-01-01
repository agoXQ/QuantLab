package main

import (
	"net"
	"syscall"
)

func permitted(c *net.UnixConn, uid uint32) bool {
	raw, e := c.SyscallConn()
	if e != nil {
		return false
	}
	var ok bool
	e = raw.Control(func(fd uintptr) {
		cred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = err == nil && cred.Uid == uid
	})
	return ok && e == nil
}
