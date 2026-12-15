package logic

import (
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var ownerMissing = status.Error(codes.NotFound, "strategy not found")

func requestField(ctx context.Context, key string) string {
	values := metadata.ValueFromIncomingContext(ctx, key)
	if len(values) != 1 {
		return ""
	}
	return values[0]
}

// Owner view is an additional restriction for the MCP client, never an identity.
func ownerView(ctx context.Context) bool { return requestField(ctx, "x-ql-owner-view") == "1" }
