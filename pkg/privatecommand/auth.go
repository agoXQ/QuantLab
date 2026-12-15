// Package privatecommand binds an internal strategy RPC to its service and owner.
package privatecommand

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"os"
)

func Enabled() bool { return len(os.Getenv("MCP_SAVE_SECRET")) >= 32 }
func signature(owner int64, in proto.Message) string {
	b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(in)
	if err != nil {
		return ""
	}
	h := hmac.New(sha256.New, []byte(os.Getenv("MCP_SAVE_SECRET")))
	fmt.Fprintf(h, "%T/%d/", in, owner)
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}
func Sign(ctx context.Context, owner int64, in proto.Message) context.Context {
	return metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", fmt.Sprint(owner), "x-command-signature", signature(owner, in)))
}
func Valid(ctx context.Context, owner int64, in proto.Message) bool {
	v := metadata.ValueFromIncomingContext(ctx, "x-command-signature")
	return Enabled() && owner > 0 && len(v) == 1 && v[0] != "" && hmac.Equal([]byte(v[0]), []byte(signature(owner, in)))
}
