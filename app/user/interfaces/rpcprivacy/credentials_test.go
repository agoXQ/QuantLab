package rpcprivacy

import (
	"github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"slices"
	"strings"
	"testing"
)

func TestCredentialRPCLogPolicy(t *testing.T) {
	var c zrpc.RpcServerConf
	stats := &c.Middlewares.StatConf
	stats.IgnoreContentMethods = []string{"/prior/keep"}
	ProtectServer(&c)
	if !slices.Contains(stats.IgnoreContentMethods, "/prior/keep") {
		t.Fatal("prior policy lost")
	}
	svc := pb.File_api_user_v1_user_proto.Services().ByName("UserService")
	for i := 0; i < svc.Methods().Len(); i++ {
		m := svc.Methods().Get(i)
		full := "/" + string(svc.FullName()) + "/" + string(m.Name())
		for _, msg := range []protoreflect.MessageDescriptor{m.Input(), m.Output()} {
			for j := 0; j < msg.Fields().Len(); j++ {
				key := string(msg.Fields().Get(j).Name())
				if strings.Contains(key, "password") || strings.HasSuffix(key, "token") {
					if !slices.Contains(stats.IgnoreContentMethods, full) || !slices.Contains(credentials[:], full) {
						t.Errorf("%s exposes %s to RPC logging", full, key)
					}
				}
			}
		}
	}
}
