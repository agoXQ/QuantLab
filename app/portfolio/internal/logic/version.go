package logic

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
	"github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strings"
)

func normalizePlan(in *pb.VersionPlan) error {
	name, err := nameValue(in.Name)
	if err != nil {
		return err
	}
	in.Name = name
	if in.PortfolioId < 0 || in.ExpectedVersion < 0 || strings.TrimSpace(in.RequestId) == "" || len(in.RequestId) > 128 || in.DrawdownUnits <= 0 || in.DrawdownUnits > 1000000 || len(in.Members) < 2 {
		return status.Error(codes.InvalidArgument, "组合至少需要两项，回撤上限须在 0 到 100% 之间")
	}
	switch in.Rebalance {
	case "none", "monthly", "quarterly", "deviation_5":
	default:
		return status.Error(codes.InvalidArgument, "调仓方式无效")
	}
	seen := map[int64]bool{}
	sum := int64(0)
	for i, m := range in.Members {
		if m == nil || m.StrategyId <= 0 || m.VersionId <= 0 || seen[m.StrategyId] || m.WeightUnits <= 0 {
			return status.Error(codes.InvalidArgument, "请选择不重复的策略版本并填写正权重")
		}
		seen[m.StrategyId] = true
		sum += int64(m.WeightUnits)
		in.Members[i] = &pb.PortfolioItem{StrategyId: m.StrategyId, VersionId: m.VersionId, WeightUnits: m.WeightUnits, Weight: float64(m.WeightUnits) / 10000, SortOrder: int32(i + 1)}
	}
	if sum != 1000000 {
		return status.Error(codes.InvalidArgument, "权重合计必须等于 100%")
	}
	in.Version = 0
	in.VersionId = 0
	return nil
}

func SaveVersion(ctx context.Context, db *sql.DB, available availability, in *pb.VersionPlan) (*pb.VersionPlan, error) {
	owner := middleware.UserIDFromContext(ctx)
	if owner <= 0 {
		return nil, status.Error(codes.Unauthenticated, "请先登录")
	}
	if err := normalizePlan(in); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(payload))
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, dbError(err)
	}
	defer tx.Rollback()
	// Serialize identical submissions, including the first save with no parent id.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,$2))", in.RequestId, owner); err != nil {
		return nil, dbError(err)
	}
	var previous string
	out := &pb.VersionPlan{}
	err = tx.QueryRowContext(ctx, "SELECT portfolio_id,version,version_id,request_hash FROM portfolio_version WHERE owner_id=$1 AND request_id=$2", owner, in.RequestId).Scan(&out.PortfolioId, &out.Version, &out.VersionId, &previous)
	if err == nil {
		if previous != hash {
			return nil, status.Error(codes.AlreadyExists, "请求已使用")
		}
		return out, nil
	}
	if err != sql.ErrNoRows {
		return nil, dbError(err)
	}
	id := in.PortfolioId
	var base int32
	if id == 0 {
		err = tx.QueryRowContext(ctx, "INSERT INTO portfolio(owner_id,name,status,visibility) VALUES($1,$2,$3,$4) RETURNING id", owner, in.Name, common.Status_DRAFT, common.Visibility_PRIVATE).Scan(&id)
	} else {
		err = tx.QueryRowContext(ctx, "SELECT greatest(current_version,draft_version) FROM portfolio WHERE id=$1 AND owner_id=$2 AND status<>$3 FOR UPDATE", id, owner, common.Status_DELETED).Scan(&base)
	}
	if err != nil {
		return nil, dbError(err)
	}
	if in.ExpectedVersion != base {
		return nil, status.Error(codes.AlreadyExists, "组合已更新，请保留输入并刷新版本")
	}
	ids := make([]int64, 0, len(in.Members))
	for _, m := range in.Members {
		ids = append(ids, m.StrategyId)
	}
	if err = checkMembers(ctx, tx, available, ids...); err != nil {
		return nil, err
	}
	out.PortfolioId = id
	out.Version = base + 1
	members, err := json.Marshal(in.Members)
	if err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO portfolio_version(portfolio_id,version,items,name,owner_id,request_id,request_hash,rebalance,drawdown_units)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING version_id`, id, out.Version, string(members), in.Name, owner, in.RequestId, hash, in.Rebalance, in.DrawdownUnits).Scan(&out.VersionId)
	if err != nil {
		return nil, dbError(err)
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM portfolio_item WHERE portfolio_id=$1", id); err != nil {
		return nil, dbError(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO portfolio_item(portfolio_id,strategy_id,version_id,weight)
 SELECT $1,strategy_id,version_id,weight_units/10000.0 FROM jsonb_to_recordset($2::jsonb) AS m(strategy_id bigint,version_id bigint,weight_units integer)`, id, string(members))
	if err != nil {
		return nil, dbError(err)
	}
	_, err = tx.ExecContext(ctx, "UPDATE portfolio SET draft_version=$2,updated_at=now() WHERE id=$1", id, out.Version)
	if err != nil {
		return nil, dbError(err)
	}
	if err = tx.Commit(); err != nil {
		return nil, dbError(err)
	}
	return out, nil
}

func ReadVersion(ctx context.Context, db *sql.DB, key *pb.VersionKey) (*pb.VersionPlan, error) {
	out := &pb.VersionPlan{PortfolioId: key.PortfolioId, Version: key.Version}
	var items []byte
	err := db.QueryRowContext(ctx, `SELECT v.version_id,coalesce(v.name,p.name),v.items,coalesce(v.rebalance,''),coalesce(v.drawdown_units,0)
 FROM portfolio_version v JOIN portfolio p ON p.id=v.portfolio_id WHERE p.id=$1 AND v.version=$2 AND p.status<>$3
 AND (p.owner_id=$4 OR (p.current_version=v.version AND p.status=$5 AND p.visibility IN ($6,$7)))`, key.PortfolioId, key.Version, common.Status_DELETED, middleware.UserIDFromContext(ctx), common.Status_PUBLISHED, common.Visibility_PUBLIC, common.Visibility_UNLISTED).Scan(&out.VersionId, &out.Name, &items, &out.Rebalance, &out.DrawdownUnits)
	if err != nil {
		return nil, dbError(err)
	}
	if err = json.Unmarshal(items, &out.Members); err != nil {
		return nil, dbError(err)
	}
	return out, nil
}

func (s portfolioStore) publishVersion(ctx context.Context, available availability, id int64, v int32) error {
	return s.locked(ctx, id, true, func(tx *sql.Tx) error {
		if err := checkPublication(ctx, tx, available, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE portfolio p SET name=s.name,status=$3,current_version=$2 FROM portfolio_version s
 WHERE p.id=$1 AND p.draft_version=$2 AND s.portfolio_id=p.id AND s.version=$2 AND s.request_id IS NOT NULL`, id, v, common.Status_PUBLISHED)
		if err != nil {
			return dbError(err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return status.Error(codes.AlreadyExists, "组合版本已变化")
		}
		return nil
	})
}
