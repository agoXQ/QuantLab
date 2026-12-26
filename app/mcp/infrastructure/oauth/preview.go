package oauth

import (
	"context"
	"database/sql"
	"time"
)

// RememberAfterAck fences Accept until the backtest service has confirmed it
// will defer cleanup to the MCP outbox. No transaction spans the RPC. A crash
// in either gap leaves an unusable row eligible for normal expiry.
func (s Store) RememberAfterAck(ctx context.Context, p Principal, id, digest string, expires int64, ack func(context.Context) (bool, error)) error {
	deadline := time.UnixMilli(expires)
	err := s.DB.QueryRowContext(ctx, `
 INSERT INTO mcp.run_preview(id, grant_id, digest, expires_at, release_due)
 SELECT $1,g.id,$3,$4,$4 FROM mcp.grants g
 WHERE g.id=$2 AND g.owner_id=$5 AND g.client_id=$6 AND g.revoked_at IS NULL
 AND g.expires_at>clock_timestamp() AND $4::timestamptz>clock_timestamp()
 RETURNING id`, id, p.Grant, digest, deadline, p.Owner, p.Client).Scan(new(string))
	if err == sql.ErrNoRows {
		return Stale
	}
	if err != nil {
		return err
	}
	ok, err := ack(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return Stale
	}
	err = s.DB.QueryRowContext(ctx, `
 UPDATE mcp.run_preview p SET release_due=NULL FROM mcp.grants g
 WHERE p.id=$1 AND p.grant_id=$2 AND p.digest=$3 AND p.expires_at=$4
 AND p.release_due=p.expires_at AND p.command_id IS NULL AND p.expires_at>clock_timestamp()
 AND g.id=p.grant_id AND g.owner_id=$5 AND g.client_id=$6
 AND g.revoked_at IS NULL AND g.expires_at>clock_timestamp()
 RETURNING p.id`, id, p.Grant, digest, deadline, p.Owner, p.Client).Scan(new(string))
	if err == sql.ErrNoRows {
		return Stale
	}
	return err
}
