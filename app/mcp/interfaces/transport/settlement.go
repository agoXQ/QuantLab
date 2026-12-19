package transport

import (
	"context"
	"database/sql"
	"errors"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"log"
	"strconv"
	"time"
)

func applyUsage(ctx context.Context, a Access, item object, id int64) {
	delete(item, "usage_delta")
	item["quota_status"] = "unknown"
	if a.Store == nil || a.Store.DB == nil {
		return
	}
	v, e := a.Store.Usage(ctx, a.Owner, id)
	if e != nil {
		return
	}
	item["quota_status"] = v
	switch v {
	case "consumed":
		item["usage_delta"] = 1
	case "released", "refunded":
		item["usage_delta"] = 0
	case "held":
		item["usage_delta"] = 0
		item["reserved"] = 1
	}
}
func reconcileTerminals(ctx context.Context, s oauth.Store, client bt.BacktestServiceClient) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		for range 16 {
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			e := ReconcileTerminal(c, s, client)
			cancel()
			if e == sql.ErrNoRows {
				break
			}
			if e != nil {
				log.Print("MCP terminal reconciliation deferred")
				break
			}
		}
	}
}
func ReconcileTerminal(ctx context.Context, s oauth.Store, client bt.BacktestServiceClient) (err error) {
	t, e := s.ClaimSettlement(ctx)
	if e != nil {
		return e
	}
	defer func() {
		if err == nil {
			return
		}
		// The existing claim lease bounds recovery if the ledger itself is down.
		short, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_, _ = s.DB.ExecContext(short, `UPDATE mcp.usage_ledger SET delivery_failures=least(delivery_failures+1,10),
 next_check=clock_timestamp()+interval '1 second'*least(300,10*power(2,least(delivery_failures,5))*(1+random()/4))
 WHERE command_id=$1 AND NOT acknowledged`, t.Command)
	}()
	q := &bt.ResearchSettlement{CommandId: t.Command, JobId: t.Job}
	r, e := client.SettleResearch(privatecommand.Sign(ctx, t.Owner, q), q)
	if e != nil || r.GetTerminal() == "" {
		return e
	}
	if _, parseErr := time.Parse(time.RFC3339Nano, r.OccurredAt); parseErr != nil || r.CommandId != t.Command || r.EventId != t.Command || r.OwnerId != strconv.FormatInt(t.Owner, 10) || r.JobId != t.Job {
		return errors.New("unbound terminal receipt")
	}
	t.Generation = r.Generation
	t.Status = r.Terminal
	t.Cause = r.Cause
	t.Started = r.Started
	decision, e := s.Settle(ctx, t)
	if e != nil {
		return e
	}
	// A newer terminal classification may supersede pending between commit and send.
	if e = s.DB.QueryRowContext(ctx, "select settlement_revision from mcp.usage_ledger where command_id=$1 and decision=$2", t.Command, decision).Scan(&q.SettlementRevision); e != nil {
		return e
	}
	q.Decision = decision
	q.Generation = r.Generation
	if _, e = client.SettleResearch(privatecommand.Sign(ctx, t.Owner, q), q); e != nil {
		return e
	}
	if decision == "pending" {
		return nil
	}
	_, e = s.DB.ExecContext(ctx, "UPDATE mcp.usage_ledger SET acknowledged=true,delivery_failures=0 WHERE command_id=$1 AND decision=$2 AND settled_generation=$3 AND settlement_revision=$4", t.Command, decision, t.Generation, q.SettlementRevision)
	return e
}
