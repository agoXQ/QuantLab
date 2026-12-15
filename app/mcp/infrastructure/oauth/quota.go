package oauth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

var InvalidQuota = errors.New("invalid quota change")

type Quota struct {
	Limit, Used, Remaining, Version int64
	Source                          string
}

type QuotaEdit struct {
	Version, Limit int64
	Reason         string
	Reset          bool
}

// Serialize updates and reservations even while no override row exists.
func lockQuota(ctx context.Context, tx *sql.Tx, owner int64) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1296257056, hashint8($1::bigint))", owner); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "SELECT owner_id FROM mcp.compute_limits WHERE owner_id=$1 FOR UPDATE", owner)
	return err
}

// MyQuota shares the account ledger calculation without taking a write lock.
func (s Store) MyQuota(ctx context.Context, owner int64) (Quota, error) {
	if owner <= 0 {
		return Quota{}, InvalidQuota
	}
	return readQuota(ctx, s.DB, owner)
}

type quotaReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readQuota(ctx context.Context, tx quotaReader, owner int64) (Quota, error) {
	var q Quota
	err := tx.QueryRowContext(ctx, `SELECT coalesce(c.daily_limit,20),
 CASE WHEN c.owner_id IS NULL THEN 'default' WHEN c.expires_at<=statement_timestamp() THEN 'expired' ELSE 'custom' END,
 (SELECT count(*) FROM mcp.usage_ledger WHERE owner_id=$1 AND period=(statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date AND state!='released'),
 coalesce((SELECT max(version) FROM mcp.quota_audit WHERE owner_id=$1),0)
 FROM (SELECT $1::bigint AS id) t LEFT JOIN mcp.compute_limits c ON c.owner_id=t.id`, owner).Scan(&q.Limit, &q.Source, &q.Used, &q.Version)
	if q.Source != "expired" {
		q.Remaining = max(0, q.Limit-q.Used)
	}
	return q, err
}

func (s Store) AccountQuota(ctx context.Context, admin, owner int64, edit *QuotaEdit) (Quota, error) {
	if admin <= 0 || owner <= 0 {
		return Quota{}, InvalidQuota
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Quota{}, err
	}
	defer tx.Rollback()
	if edit == nil {
		return readQuota(ctx, tx, owner)
	}
	reason := strings.TrimSpace(edit.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 200 || edit.Limit < 0 || edit.Limit > 2147483647 {
		return Quota{}, InvalidQuota
	}
	if err = lockQuota(ctx, tx, owner); err != nil {
		return Quota{}, err
	}
	old, err := readQuota(ctx, tx, owner)
	if err != nil {
		return Quota{}, err
	}
	if old.Version != edit.Version {
		return Quota{}, Conflict
	}
	next, source := edit.Limit, "custom"
	if edit.Reset {
		next, source = 20, "default"
		_, err = tx.ExecContext(ctx, "DELETE FROM mcp.compute_limits WHERE owner_id=$1", owner)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO mcp.compute_limits(owner_id,daily_limit,expires_at) VALUES($1,$2,'infinity')
 ON CONFLICT (owner_id) DO UPDATE SET daily_limit=EXCLUDED.daily_limit,expires_at=EXCLUDED.expires_at`, owner, next)
	}
	if err != nil {
		return Quota{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO mcp.quota_audit(owner_id,version,actor_id,old_limit,old_source,new_limit,new_source,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, owner, old.Version+1, admin, old.Limit, old.Source, next, source, reason)
	if err != nil {
		return Quota{}, err
	}
	result, err := readQuota(ctx, tx, owner)
	if err != nil {
		return Quota{}, err
	}
	return result, tx.Commit()
}
