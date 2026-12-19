package transport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"log"
	"time"
)

func (a Access) operation(ctx context.Context, in object) *mcp.CallToolResult {
	o, e := a.Store.Lookup(ctx, a.Principal, in["operation_id"].(string), nil)
	return a.receipt(o, e)
}
func (a Access) receipt(o oauth.Operation, e error) *mcp.CallToolResult {
	switch e {
	case sql.ErrNoRows:
		return failure("", "NOT_FOUND", 0)
	case oauth.Conflict:
		return failure("", "IDEMPOTENCY_CONFLICT", 0)
	case nil:
	default:
		return failure("", "TEMPORARILY_UNAVAILABLE", 1000)
	}
	data := object{"operation_id": o.ID, "state": o.State, "reason": o.Reason, "usage_delta": 0, "request_id": o.Command}
	if o.State == "awaiting_confirmation" {
		if !o.FormPending {
			data["confirm_url"] = a.Origin + "/mcp/confirm/" + o.Command
		}
		data["expires_at"] = o.Expires
	}
	data["action"] = o.Action
	if o.Action == "backtest_run" {
		switch o.State {
		case "succeeded":
			data["reservation"] = "consumed"
		case "rejected":
			data["reservation"] = "released"
			if o.Reason == "PREVIEW_EXPIRED_OR_USED" {
				data["next_action"] = "预检已过期或已使用，请先核对原操作。仍需提交时，重新预检并使用新的操作号。"
			}
		default:
			data["reservation"] = "held"
			data["retry_after_ms"] = 2000
		}
	}
	if o.State == "succeeded" && o.Job > 0 {
		data["job_id"] = fmt.Sprint(o.Job)
		data["job_status"] = o.JobStatus
		data["url"] = fmt.Sprintf("%s/backtests/%d", a.Origin, o.Job)
		if o.Action == "backtest_run" {
			lookup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			applyUsage(lookup, a, data, o.Job)
			data["reservation"] = data["quota_status"]
			data["url"] = a.jobURL(o.Job)
		}
	} else if o.State == "succeeded" {
		data["strategy_id"] = fmt.Sprint(o.Strategy)
		data["version_id"] = fmt.Sprint(o.Version)
		data["url"] = fmt.Sprintf("%s/strategies/%d/edit?version_id=%d", a.Origin, o.Strategy, o.Version)
	}
	return result(data)
}
func (a Access) save(ctx context.Context, in object) *mcp.CallToolResult {
	var d draft
	var t target
	if decode(in["draft"], &d) != nil || decode(in["target"], &t) != nil {
		return failure("", "INVALID_INPUT", 0)
	}
	read := t.Mode != "new"
	if read && !a.allows("strategy:read") {
		return failure("", "PERMISSION_REQUIRED", 0)
	}
	id := in["operation_id"].(string)
	hash := sha256.Sum256(canonical([]any{"strategy_save/v1", d, t, in["digest"]}))
	if o, e := a.Store.Lookup(ctx, a.Principal, id, hash[:]); e != sql.ErrNoRows {
		return a.receipt(o, e)
	}
	view := a.preview(ctx, in)
	if view.IsError {
		return view
	}
	body := view.StructuredContent.(object)
	if body["valid"] != true || body["digest"] != in["digest"] {
		return failure("", "BASE_CHANGED", 0)
	}
	session, _ := ctx.Value(dialogKey{}).(*mcp.ServerSession)
	form := a.Dialog && session != nil && a.Principal.ConfirmationVersion == 1
	o, err := a.Store.CreateIntent(ctx, a.Principal, id, in["digest"].(string), hash[:], canonical(body), read, form)
	if err != nil || !form || !o.Created || !o.FormPending || o.State != "awaiting_confirmation" {
		return a.receipt(o, err)
	}
	return a.confirm(ctx, session, o, confirmationPrompt(a.Owner, d, t, body))
}

// After a lost reply, read the domain receipt before retrying the same command.
func DispatchOne(ctx context.Context, s oauth.Store, client pb.StrategyServiceClient) error {
	o, e := s.Claim(ctx)
	if e != nil {
		return e
	}
	var r *pb.CommandResult
	if o.Attempt > 1 {
		q := &pb.CommandQuery{CommandId: o.Command}
		r, e = client.GetCommandResult(privatecommand.Sign(ctx, o.Owner, q), q)
		if e != nil {
			return s.Resolve(ctx, o, 0, 0, "UNKNOWN")
		}
	}
	if r == nil || r.State == "unknown" {
		var view struct {
			Draft      draft
			Target     target
			Digest     string
			Visibility string `json:"base_visibility"`
			Status     string `json:"base_status"`
			Base       string `json:"base_title"`
			Revision   string `json:"rule_revision"`
		}
		if json.Unmarshal(o.Payload, &view) != nil || view.Digest != o.Digest || view.Revision != revision {
			return s.Resolve(ctx, o, 0, 0, "BASE_CHANGED")
		}
		p, err := previewRequest(view.Draft, view.Target, true)
		if err != nil {
			return s.Resolve(ctx, o, 0, 0, "INVALID_TARGET")
		}
		c := &pb.PrivateCommand{CommandId: o.Command, Preview: p, Digest: o.Digest, BaseTitle: view.Base, BaseVisibility: view.Visibility, BaseStatus: view.Status}
		r, e = client.CommitPrivateVersion(privatecommand.Sign(ctx, o.Owner, c), c)
	}
	if e == nil && r.GetState() == "committed" && r.StrategyId > 0 && r.VersionId > 0 {
		return s.Resolve(ctx, o, r.StrategyId, r.VersionId, "")
	}
	if e == nil && r.GetState() == "rejected" && r.Reason != "" {
		return s.Resolve(ctx, o, 0, 0, r.Reason)
	}
	return s.Resolve(ctx, o, 0, 0, "UNKNOWN")
}
func RunDispatcher(ctx context.Context, s oauth.Store, client pb.StrategyServiceClient) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Minute)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			e := s.Expire(c)
			cancel()
			if e != nil {
				log.Print("intent cleanup failed")
			}
		case <-tick.C:
			c, cancel := context.WithTimeout(ctx, 12*time.Second)
			e := DispatchOne(c, s, client)
			cancel()
			if e != nil && e != sql.ErrNoRows {
				log.Print("command dispatch interrupted")
			}
		}
	}
}
