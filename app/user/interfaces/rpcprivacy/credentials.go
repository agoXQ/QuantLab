// Package rpcprivacy keeps credentials out of go-zero RPC statistics.
// The server and client have separate logging interceptors.
package rpcprivacy

import (
	"github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/zeromicro/go-zero/zrpc"
)

var credentials = [...]string{
	pb.UserService_Register_FullMethodName,
	pb.UserService_Login_FullMethodName,
	pb.UserService_RefreshToken_FullMethodName,
	pb.UserService_ChangePassword_FullMethodName,
}

// ProtectServer preserves existing exclusions and duration metrics.
func ProtectServer(c *zrpc.RpcServerConf) {
	stats := &c.Middlewares.StatConf
	stats.IgnoreContentMethods = append(stats.IgnoreContentMethods, credentials[:]...)
}

// ProtectClient suppresses both arguments and replies on failed or slow calls.
func ProtectClient() {
	for _, method := range credentials {
		zrpc.DontLogClientContentForMethod(method)
	}
}
