package transport

import (
	"context"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"strings"
)

// Each item has its own signed preview, reservation and durable operation.
// Validate the entire envelope before accepting any write.
func (a Access) batch(ctx context.Context, in object) *mcp.CallToolResult {
	key := "previews"
	if in["runs"] != nil {
		key = "runs"
	}
	items, _ := in[key].([]any)
	if len(items) < 1 || len(items) > 6 {
		return failure("", "INVALID_INPUT", 0)
	}
	seen := map[string]bool{}
	for _, raw := range items {
		v := raw.(object)
		if key == "runs" {
			for _, field := range []string{"preview_id", "operation_id"} {
				id := strings.ToLower(v[field].(string))
				if uuid.Validate(id) != nil || seen[field+id] {
					return failure("", "INVALID_INPUT", 0)
				}
				seen[field+id] = true
			}
		}
	}
	rows := make([]any, len(items))
	for i, raw := range items {
		if ctx.Err() != nil {
			rows[i] = object{"reason": "NOT_ATTEMPTED"}
			continue
		}
		item := raw.(object)
		var reply *mcp.CallToolResult
		if key == "runs" {
			reply = a.compute(ctx, item)
		} else {
			batchCtx := context.WithValue(ctx, peerKey{}, warmupPeers(items, i))
			batchCtx = context.WithValue(batchCtx, batchSlotKey{}, i+1)
			reply = a.preflight(context.WithValue(batchCtx, batchQueueKey{}, true), item)
		}
		rows[i] = reply.StructuredContent
	}
	return result(object{"items": rows, "count": len(rows), "atomic": false})
}
