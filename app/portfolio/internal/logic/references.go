package logic

import (
	"context"
	"database/sql"
	"sort"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type availability func(context.Context, int64) (bool, error)

// Both the admission check and the reference scan serialize on the
// negative strategy id. Read references in a fresh statement after waiting.
func lockReference(ctx context.Context, tx *sql.Tx, id int64) error {
	if id <= 0 {
		return status.Error(codes.InvalidArgument, "无效策略编号")
	}
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", -id)
	if err != nil {
		return dbError(err)
	}
	return nil
}

func checkMembers(ctx context.Context, tx *sql.Tx, available availability, ids ...int64) error {
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if err := lockReference(ctx, tx, id); err != nil {
			return err
		}
		if available == nil {
			return status.Error(codes.Unavailable, "无法核实策略状态")
		}
		ok, err := available(ctx, id)
		if err != nil {
			return status.Error(codes.Unavailable, "无法核实策略状态")
		}
		if !ok {
			return status.Error(codes.AlreadyExists, "策略已归档或正在删除，请刷新组合")
		}
	}
	return nil
}

func checkPublication(ctx context.Context, tx *sql.Tx, available availability, id int64) error {
	rows, err := tx.QueryContext(ctx, "SELECT strategy_id FROM portfolio_item WHERE portfolio_id=$1", id)
	if err != nil {
		return dbError(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var sid int64
		if err = rows.Scan(&sid); err != nil {
			return dbError(err)
		}
		ids = append(ids, sid)
	}
	if err = rows.Err(); err != nil {
		return dbError(err)
	}
	return checkMembers(ctx, tx, available, ids...)
}

func Referenced(ctx context.Context, db *sql.DB, id int64) (bool, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, dbError(err)
	}
	defer tx.Rollback()
	if err = lockReference(ctx, tx, id); err != nil {
		return false, err
	}
	var found bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT FROM portfolio p JOIN portfolio_item i ON i.portfolio_id=p.id
 WHERE p.status<>$2 AND i.strategy_id=$1
 UNION ALL
 SELECT FROM portfolio p JOIN portfolio_version v ON v.portfolio_id=p.id AND v.version=p.current_version
 WHERE p.status=$3 AND v.items::jsonb @> jsonb_build_array(jsonb_build_object('strategy_id',$1::bigint)))`, id, common.Status_DELETED, common.Status_PUBLISHED).Scan(&found)
	if err != nil {
		return false, dbError(err)
	}
	return found, nil
}
