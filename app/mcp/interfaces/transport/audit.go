package transport

import (
	"context"
	"errors"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"time"
)

func audit(store oauth.Store, p oauth.Principal) mcp.Middleware {
	catalog := contracts.Load()
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, r mcp.Request) (mcp.Result, error) {
			action := method
			switch method {
			case "tools/call":
				action = "unknown_tool"
				if call, ok := r.(*mcp.CallToolRequest); ok && call.Params != nil {
					if _, known := catalog.Tools[call.Params.Name]; known {
						action = call.Params.Name
					}
				}
			case "resources/read", "resources/list", "tools/list":
			default:
				return next(ctx, method, r)
			}
			id := uuid.NewString()
			allowed, e := store.Start(ctx, p, id, action, 120)
			if e != nil {
				return nil, errors.New("audit unavailable")
			}
			if !allowed {
				if method == "tools/call" {
					return failure(id, "RATE_LIMITED", 60000), nil
				}
				return nil, errors.New("rate limited, retry after 60s")
			}
			result, err := next(ctx, method, r)
			outcome := "ok"
			if err != nil {
				outcome = "invalid_request"
			}
			if out, ok := result.(*mcp.CallToolResult); ok && out != nil {
				if out.IsError {
					outcome = "failed"
				}
				if out.Meta == nil {
					out.Meta = mcp.Meta{}
				}
				out.Meta["request_id"] = id
			}
			finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			if store.Finish(finish, id, outcome) != nil {
				return nil, errors.New("audit unavailable")
			}
			return result, err
		}
	}
}
