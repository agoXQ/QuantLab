package transport

import (
	"context"
	"database/sql"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
)

// First fence the expired preview locally. An interrupted RPC is retried;
// a delayed Accept that sampled the clock before expiry cannot race this.
func ReleaseUnused(ctx context.Context, s oauth.Store, client bt.BacktestServiceClient) error {
	for range 32 {
		q := new(bt.ExpiredPreview)
		var owner int64
		err := s.DB.QueryRowContext(ctx, `WITH candidate AS (
 SELECT id FROM mcp.run_preview WHERE command_id IS NULL AND expires_at<now()
 AND (release_due IS NULL OR release_due<=now()) ORDER BY expires_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE mcp.run_preview p SET release_due=now()+interval '2 minutes'
 FROM candidate c,mcp.grants g WHERE p.id=c.id AND g.id=p.grant_id AND p.command_id IS NULL
 RETURNING p.id,p.grant_id,p.digest,g.owner_id`).Scan(&q.PreviewId, &q.GrantId, &q.Digest, &owner)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		result, e := client.ReleaseUnusedPreview(privatecommand.Sign(ctx, owner, q), q)
		if e != nil {
			return e
		}
		if result.GetReleased() {
			if _, err = s.DB.ExecContext(ctx, "DELETE FROM mcp.run_preview WHERE id=$1 AND command_id IS NULL AND release_due IS NOT NULL", q.PreviewId); err != nil {
				return err
			}
		}
	}
	return nil
}
