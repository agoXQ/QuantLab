package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/portfolio/pb"
	"github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type portfolioStore struct{ db *sql.DB }

func dbError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return status.Error(codes.NotFound, "组合不存在或无权查看")
	}
	log.Printf("portfolio storage: %v", err)
	return status.Error(codes.Internal, "组合服务暂时不可用")
}

func nameValue(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return "", status.Error(codes.InvalidArgument, "请输入 1–60 字的组合名称")
	}
	return name, nil
}

func validVisibility(v common.Visibility) bool {
	return v == common.Visibility_PRIVATE || v == common.Visibility_PUBLIC || v == common.Visibility_UNLISTED
}

func (s portfolioStore) create(ctx context.Context, in *pb.CreatePortfolioRequest) (int64, error) {
	owner := middleware.UserIDFromContext(ctx)
	if owner == 0 {
		return 0, status.Error(codes.Unauthenticated, "请先登录")
	}
	name, err := nameValue(in.Name)
	if err != nil {
		return 0, err
	}
	visibility := in.Visibility
	if visibility == common.Visibility_VISIBILITY_UNSPECIFIED {
		visibility = common.Visibility_PRIVATE
	}
	if !validVisibility(visibility) {
		return 0, status.Error(codes.InvalidArgument, "组合可见范围无效")
	}
	var id int64
	err = s.db.QueryRowContext(ctx, `INSERT INTO portfolio (owner_id, name, description, status, visibility)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, owner, name, strings.TrimSpace(in.Description), common.Status_DRAFT, visibility).Scan(&id)
	if err != nil {
		return 0, dbError(err)
	}
	return id, nil
}

const liveItemsSQL = `SELECT COALESCE(jsonb_agg(jsonb_build_object(
	'id', i.id, 'strategy_id', i.strategy_id, 'weight', i.weight,'weight_units', (i.weight*10000)::integer, 'version_id',i.version_id) ORDER BY i.id), '[]'::jsonb)
	FROM portfolio_item i WHERE i.portfolio_id = p.id`

const portfolioReadSQL = `SELECT p.id, p.owner_id,
 CASE WHEN p.owner_id=$1 THEN coalesce((SELECT name FROM portfolio_version WHERE portfolio_id=p.id AND version=p.draft_version),p.name) ELSE p.name END, p.description, p.status, p.visibility,
	p.current_version, CASE WHEN p.owner_id=$1 THEN p.draft_version ELSE 0 END, p.created_at, p.updated_at,
	CASE WHEN p.owner_id = $1 THEN (` + liveItemsSQL + `)
	ELSE COALESCE((SELECT v.items FROM portfolio_version v
		WHERE v.portfolio_id = p.id AND v.version = p.current_version), '[]') END
	FROM portfolio p`

func scanPortfolio(row interface{ Scan(...any) error }) (*pb.Portfolio, error) {
	out := &pb.Portfolio{}
	var created, updated time.Time
	var items []byte
	if err := row.Scan(&out.Id, &out.OwnerId, &out.Name, &out.Description, &out.Status, &out.Visibility,
		&out.CurrentVersion, &out.DraftVersion, &created, &updated, &items); err != nil {
		return nil, dbError(err)
	}
	if err := json.Unmarshal(items, &out.Items); err != nil {
		return nil, dbError(err)
	}
	for i, item := range out.Items {
		item.SortOrder = int32(i + 1)
	}
	out.CreatedAt, out.UpdatedAt = created.Unix(), updated.Unix()
	return out, nil
}

func (s portfolioStore) get(ctx context.Context, id int64) (*pb.Portfolio, error) {
	return scanPortfolio(s.db.QueryRowContext(ctx, portfolioReadSQL+`
		WHERE p.id = $2 AND p.status <> $3
		AND (p.owner_id = $1 OR (p.status = $4 AND p.visibility IN ($5, $6)))`,
		middleware.UserIDFromContext(ctx), id, common.Status_DELETED, common.Status_PUBLISHED,
		common.Visibility_PUBLIC, common.Visibility_UNLISTED))
}

func (s portfolioStore) list(ctx context.Context, in *pb.ListPortfoliosRequest) (*pb.ListPortfoliosResponse, error) {
	var cursor int64
	if raw := in.GetCursor().GetNextCursor(); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return nil, status.Error(codes.InvalidArgument, "组合分页游标无效")
		}
		cursor = value
	}
	limit := int(in.GetLimit())
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 100)
	caller := middleware.UserIDFromContext(ctx)
	if in.PublicOnly {
		caller = 0
	}
	rows, err := s.db.QueryContext(ctx, portfolioReadSQL+`
		WHERE p.status <> $2 AND (p.owner_id = $1 OR (p.status = $3 AND p.visibility = $4))
		AND ($5 = 0 OR p.owner_id = $5) AND ($6 = 0 OR p.status = $6)
		AND ($7 = 0 OR p.id < $7) ORDER BY p.id DESC LIMIT $8`,
		caller, common.Status_DELETED, common.Status_PUBLISHED, common.Visibility_PUBLIC,
		in.OwnerId, in.Status, cursor, limit+1)
	if err != nil {
		return nil, dbError(err)
	}
	defer rows.Close()
	out := &pb.ListPortfoliosResponse{Portfolios: make([]*pb.Portfolio, 0, limit)}
	for rows.Next() {
		item, err := scanPortfolio(rows)
		if err != nil {
			return nil, err
		}
		out.Portfolios = append(out.Portfolios, item)
	}
	if err := rows.Err(); err != nil {
		return nil, dbError(err)
	}
	if len(out.Portfolios) > limit {
		out.Portfolios = out.Portfolios[:limit]
		out.Cursor = &common.Cursor{HasMore: true, NextCursor: strconv.FormatInt(out.Portfolios[limit-1].Id, 10)}
	}
	return out, nil
}

// Lock the parent row so item edits and version snapshots see a consistent draft.
func (s portfolioStore) change(ctx context.Context, id int64, mutate func(tx *sql.Tx) error) error {
	return s.locked(ctx, id, false, mutate)
}

func (s portfolioStore) locked(ctx context.Context, id int64, allowPlan bool, mutate func(*sql.Tx) error) error {
	caller := middleware.UserIDFromContext(ctx)
	if caller == 0 {
		return status.Error(codes.Unauthenticated, "请先登录")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return dbError(err)
	}
	defer tx.Rollback()
	var owner int64
	var draft int32
	err = tx.QueryRowContext(ctx, `SELECT owner_id,draft_version FROM portfolio WHERE id = $1 AND status <> $2 FOR UPDATE`,
		id, common.Status_DELETED).Scan(&owner, &draft)
	if err != nil {
		return dbError(err)
	}
	if owner != caller {
		return status.Error(codes.PermissionDenied, "只有组合创建者可以修改")
	}
	if draft > 0 && !allowPlan {
		return status.Error(codes.FailedPrecondition, "请使用组合版本编辑器")
	}
	if err := mutate(tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE portfolio SET updated_at = now() WHERE id = $1`, id); err != nil {
		return dbError(err)
	}
	if err := tx.Commit(); err != nil {
		return dbError(err)
	}
	return nil
}

func (s portfolioStore) update(ctx context.Context, in *pb.UpdatePortfolioRequest) error {
	var name *string
	if in.Name != nil {
		value, err := nameValue(*in.Name)
		if err != nil {
			return err
		}
		name = &value
	}
	visibility := in.Visibility
	if visibility != common.Visibility_VISIBILITY_UNSPECIFIED && !validVisibility(visibility) {
		return status.Error(codes.InvalidArgument, "组合可见范围无效")
	}
	return s.change(ctx, in.PortfolioId, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE portfolio SET name = COALESCE($2, name),
			description = COALESCE($3, description), visibility = COALESCE(NULLIF($4, 0), visibility) WHERE id = $1`,
			in.PortfolioId, name, in.Description, visibility)
		if err != nil {
			return dbError(err)
		}
		return nil
	})
}

func (s portfolioStore) remove(ctx context.Context, id int64) error {
	return s.locked(ctx, id, true, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE portfolio SET status = $2 WHERE id = $1`, id, common.Status_DELETED)
		if err != nil {
			return dbError(err)
		}
		return nil
	})
}

func validWeight(weight float64) bool {
	return !math.IsNaN(weight) && weight >= 0.0001 && weight <= 100
}

func (s portfolioStore) addItem(ctx context.Context, available availability, in *pb.AddItemRequest) (int64, error) {
	if in.StrategyId <= 0 || !validWeight(in.Weight) {
		return 0, status.Error(codes.InvalidArgument, "请选择策略并填写大于 0、至多 100% 的权重")
	}
	var id int64
	err := s.change(ctx, in.PortfolioId, func(tx *sql.Tx) error {
		if err := checkMembers(ctx, tx, available, in.StrategyId); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `INSERT INTO portfolio_item (portfolio_id, strategy_id, weight)
			VALUES ($1, $2, $3) ON CONFLICT DO NOTHING RETURNING id`, in.PortfolioId, in.StrategyId, in.Weight).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return status.Error(codes.AlreadyExists, "该策略已在组合中")
		}
		if err != nil {
			return dbError(err)
		}
		return nil
	})
	return id, err
}

func (s portfolioStore) removeItem(ctx context.Context, in *pb.RemoveItemRequest) error {
	return s.change(ctx, in.PortfolioId, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `DELETE FROM portfolio_item WHERE portfolio_id = $1 AND id = $2 RETURNING id`,
			in.PortfolioId, in.ItemId).Scan(&id)
		if err != nil {
			return dbError(err)
		}
		return nil
	})
}

func (s portfolioStore) updateWeights(ctx context.Context, in *pb.UpdateWeightsRequest) error {
	seen := make(map[int64]bool, len(in.Items))
	for _, item := range in.Items {
		if item == nil || item.StrategyId <= 0 || seen[item.StrategyId] || !validWeight(item.Weight) {
			return status.Error(codes.InvalidArgument, "策略重复或权重超出有效范围")
		}
		seen[item.StrategyId] = true
	}
	return s.change(ctx, in.PortfolioId, func(tx *sql.Tx) error {
		for _, item := range in.Items {
			var id int64
			err := tx.QueryRowContext(ctx, `UPDATE portfolio_item SET weight = $3
				WHERE portfolio_id = $1 AND strategy_id = $2 RETURNING id`,
				in.PortfolioId, item.StrategyId, item.Weight).Scan(&id)
			if err != nil {
				return dbError(err)
			}
		}
		return nil
	})
}

func (s portfolioStore) publish(ctx context.Context, available availability, id int64) error {
	return s.change(ctx, id, func(tx *sql.Tx) error {
		if err := checkPublication(ctx, tx, available, id); err != nil {
			return err
		}
		var ready bool
		if err := tx.QueryRowContext(ctx, `SELECT ABS(COALESCE(SUM(weight), 0) - 100) <= 0.001
			FROM portfolio_item WHERE portfolio_id = $1`, id).Scan(&ready); err != nil {
			return dbError(err)
		}
		if !ready {
			return status.Error(codes.FailedPrecondition, "发布前请将权重合计调至 100%")
		}
		var version int32
		if err := tx.QueryRowContext(ctx, `UPDATE portfolio SET status = $2, current_version = current_version + 1
			WHERE id = $1 RETURNING current_version`, id, common.Status_PUBLISHED).Scan(&version); err != nil {
			return dbError(err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO portfolio_version (portfolio_id, version, items)
			SELECT p.id, $2, (`+liveItemsSQL+`) FROM portfolio p WHERE p.id = $1`, id, version); err != nil {
			return dbError(err)
		}
		return nil
	})
}
