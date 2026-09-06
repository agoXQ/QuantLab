package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/ranking/pb"
)

// Repository reads ranking projections from completed backtest reports and
// K-line training results.
type Repository struct {
	db         *sql.DB
	trainingDB *sql.DB
}

// NewRepository wires the read-only ranking repository.
func NewRepository(db *sql.DB, trainingDB ...*sql.DB) *Repository {
	repo := &Repository{db: db}
	if len(trainingDB) > 0 {
		repo.trainingDB = trainingDB[0]
	}
	return repo
}

// ListQuery describes one ranking page.
type ListQuery struct {
	Type   pb.RankingType
	Period pb.RankingPeriod
	Limit  int32
	Cursor string
}

// HistoryQuery describes rank history lookup for one strategy.
type HistoryQuery struct {
	StrategyID int64
	Type       pb.RankingType
	StartTime  int64
	EndTime    int64
}

// AuthorRank holds the aggregate author rank result.
type AuthorRank struct {
	Rank  int32
	Score float64
}

// TrainingListQuery describes one training ranking page.
type TrainingListQuery struct {
	Type   pb.TrainingRankingType
	Period pb.RankingPeriod
	Limit  int32
	Cursor string
}

// List returns ranked strategies for the selected metric and period.
func (r *Repository) List(ctx context.Context, q ListQuery) ([]*pb.RankingItem, *commonpb.Cursor, error) {
	if r == nil || r.db == nil {
		return []*pb.RankingItem{}, emptyCursor(), nil
	}
	limit := normalizeLimit(q.Limit)
	offset := parseCursor(q.Cursor)
	rows, err := r.queryRankings(ctx, q.Type, q.Period, limit+1, offset)
	if err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > int(limit)
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]*pb.RankingItem, 0, len(rows))
	for i := range rows {
		item := rows[i].toProto()
		item.Rank = int32(offset + i + 1)
		items = append(items, item)
	}
	cursor := &commonpb.Cursor{HasMore: hasMore}
	if hasMore {
		cursor.NextCursor = strconv.Itoa(offset + len(items))
	}
	return items, cursor, nil
}

// ListTraining returns user-level rankings aggregated from completed K-line training results.
func (r *Repository) ListTraining(ctx context.Context, q TrainingListQuery) ([]*pb.TrainingRankingItem, *commonpb.Cursor, error) {
	if r == nil || r.trainingDB == nil {
		return []*pb.TrainingRankingItem{}, emptyCursor(), nil
	}
	limit := normalizeLimit(q.Limit)
	offset := parseCursor(q.Cursor)
	rows, err := r.queryTrainingRankings(ctx, q.Type, q.Period, limit+1, offset)
	if err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > int(limit)
	if hasMore {
		rows = rows[:limit]
	}
	prevRanks, err := r.previousTrainingSnapshotRanks(ctx, q.Type, q.Period)
	if err != nil {
		return nil, nil, err
	}
	items := make([]*pb.TrainingRankingItem, 0, len(rows))
	for i := range rows {
		currentRank := offset + i + 1
		if prevRank, ok := prevRanks[rows[i].UserID]; ok {
			rows[i].RankChange = int64(prevRank - currentRank)
		}
		item := rows[i].toProto()
		item.Rank = int32(currentRank)
		items = append(items, item)
	}
	if err := r.persistTrainingSnapshot(ctx, q.Type, q.Period, rows, offset); err != nil {
		return nil, nil, err
	}
	cursor := &commonpb.Cursor{HasMore: hasMore}
	if hasMore {
		cursor.NextCursor = strconv.Itoa(offset + len(items))
	}
	return items, cursor, nil
}

// StrategyRank returns the all-time rank for one strategy in a selected metric.
func (r *Repository) StrategyRank(ctx context.Context, strategyID int64, typ pb.RankingType) (*pb.GetStrategyRankResponse, error) {
	if strategyID <= 0 {
		return &pb.GetStrategyRankResponse{Type: normalizeType(typ), Period: pb.RankingPeriod_ALL_TIME}, nil
	}
	items, _, err := r.List(ctx, ListQuery{Type: typ, Period: pb.RankingPeriod_ALL_TIME, Limit: 100})
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.GetStrategyId() == strategyID {
			return &pb.GetStrategyRankResponse{
				Rank:       item.GetRank(),
				Score:      item.GetScore(),
				TrustScore: item.GetTrustScore(),
				Type:       normalizeType(typ),
				Period:     pb.RankingPeriod_ALL_TIME,
			}, nil
		}
	}
	return &pb.GetStrategyRankResponse{Type: normalizeType(typ), Period: pb.RankingPeriod_ALL_TIME}, nil
}

// AuthorRank returns the all-time author rank based on average strategy score.
func (r *Repository) AuthorRank(ctx context.Context, authorID int64) (*AuthorRank, error) {
	if r == nil || r.db == nil || authorID <= 0 {
		return &AuthorRank{}, nil
	}
	rows, err := r.queryAuthorRanks(ctx)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		if row.AuthorID == authorID {
			return &AuthorRank{Rank: int32(i + 1), Score: row.Score}, nil
		}
	}
	return &AuthorRank{}, nil
}

// History returns coarse historical ranking points based on report generation time.
func (r *Repository) History(ctx context.Context, q HistoryQuery) ([]*pb.HistoryPoint, error) {
	if r == nil || r.db == nil || q.StrategyID <= 0 {
		return []*pb.HistoryPoint{}, nil
	}
	rows, err := r.queryHistory(ctx, q)
	if err != nil {
		return nil, err
	}
	points := make([]*pb.HistoryPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, &pb.HistoryPoint{SnapshotTime: row.SnapshotTime, Rank: row.Rank, Score: row.Score})
	}
	return points, nil
}

// Snapshots returns available report dates as synthetic ranking snapshots.
func (r *Repository) Snapshots(ctx context.Context, typ pb.RankingType, period pb.RankingPeriod, limit int32, cursor string) ([]*pb.RankingSnapshot, *commonpb.Cursor, error) {
	if r == nil || r.db == nil {
		return []*pb.RankingSnapshot{}, emptyCursor(), nil
	}
	pageLimit := normalizeLimit(limit)
	offset := parseCursor(cursor)
	where, args := periodFilter(period, 1)
	args = append(args, pageLimit+1, offset)
	query := fmt.Sprintf(`
		SELECT EXTRACT(EPOCH FROM date_trunc('day', r.generated_at))::BIGINT AS snapshot_time
		FROM backtest_report r
		JOIN backtest_job j ON j.id = r.job_id
		WHERE j.status = 'COMPLETED' %s
		GROUP BY snapshot_time
		ORDER BY snapshot_time DESC
		LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("query ranking snapshots: %w", err)
	}
	defer rows.Close()
	out := make([]*pb.RankingSnapshot, 0, pageLimit)
	for rows.Next() {
		var snapshotTime int64
		if err := rows.Scan(&snapshotTime); err != nil {
			return nil, nil, fmt.Errorf("scan ranking snapshot: %w", err)
		}
		out = append(out, &pb.RankingSnapshot{
			Id:            snapshotTime,
			RankingType:   normalizeType(typ),
			RankingPeriod: normalizePeriod(period),
			SnapshotTime:  snapshotTime,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	hasMore := len(out) > int(pageLimit)
	if hasMore {
		out = out[:pageLimit]
	}
	page := &commonpb.Cursor{HasMore: hasMore}
	if hasMore {
		page.NextCursor = strconv.Itoa(offset + len(out))
	}
	return out, page, nil
}

// TrainingSnapshots returns available training completion dates as synthetic ranking snapshots.
func (r *Repository) TrainingSnapshots(ctx context.Context, typ pb.TrainingRankingType, period pb.RankingPeriod, limit int32, cursor string) ([]*pb.RankingSnapshot, *commonpb.Cursor, error) {
	if r == nil || r.trainingDB == nil {
		return []*pb.RankingSnapshot{}, emptyCursor(), nil
	}
	if err := r.ensureTrainingSnapshotSchema(ctx); err != nil {
		return nil, nil, err
	}
	// Refresh today's visible snapshot on read so local/dev deployments do not
	// need a scheduler just to expose rank_change and snapshot dates.
	if _, _, err := r.ListTraining(ctx, TrainingListQuery{Type: typ, Period: period, Limit: 100}); err != nil {
		return nil, nil, err
	}
	pageLimit := normalizeLimit(limit)
	offset := parseCursor(cursor)
	args := []any{int32(normalizeTrainingType(typ)), int32(normalizePeriod(period)), pageLimit + 1, offset}
	query := fmt.Sprintf(`
		SELECT EXTRACT(EPOCH FROM snapshot_date)::BIGINT AS snapshot_time
		FROM training_ranking_snapshots
		WHERE ranking_type=$1 AND ranking_period=$2
		GROUP BY snapshot_time
		ORDER BY snapshot_time DESC
		LIMIT $3 OFFSET $4`)
	rows, err := r.trainingDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("query training ranking snapshots: %w", err)
	}
	defer rows.Close()
	out := make([]*pb.RankingSnapshot, 0, pageLimit)
	for rows.Next() {
		var snapshotTime int64
		if err := rows.Scan(&snapshotTime); err != nil {
			return nil, nil, fmt.Errorf("scan training ranking snapshot: %w", err)
		}
		out = append(out, &pb.RankingSnapshot{
			Id:            snapshotTime,
			RankingType:   trainingSnapshotRankingType(typ),
			RankingPeriod: normalizePeriod(period),
			SnapshotTime:  snapshotTime,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	hasMore := len(out) > int(pageLimit)
	if hasMore {
		out = out[:pageLimit]
	}
	page := &commonpb.Cursor{HasMore: hasMore}
	if hasMore {
		page.NextCursor = strconv.Itoa(offset + len(out))
	}
	return out, page, nil
}

type rankingRow struct {
	StrategyID   int64
	StrategyName string
	AuthorID     int64
	TotalReturn  float64
	SharpeRatio  float64
	MaxDrawdown  float64
	WinRate      float64
	TradeCount   int32
	Score        float64
}

type trainingRankingRow struct {
	UserID           int64
	TrainingCount    int64
	WinCount         int64
	WinRate          float64
	TotalProfit      float64
	AvgReturnRate    float64
	MaxDrawdown      float64
	BestSingleProfit float64
	BankruptCount    int64
	Score            float64
	RankChange       int64
}

type authorRow struct {
	AuthorID int64
	Score    float64
}

type historyRow struct {
	SnapshotTime int64
	Rank         int32
	Score        float64
}

func (r rankingRow) toProto() *pb.RankingItem {
	strategyName := r.StrategyName
	if strings.TrimSpace(strategyName) == "" {
		strategyName = fmt.Sprintf("策略 #%d", r.StrategyID)
	}
	authorName := "匿名用户"
	if r.AuthorID > 0 {
		authorName = fmt.Sprintf("用户 #%d", r.AuthorID)
	}
	return &pb.RankingItem{
		StrategyId:   r.StrategyID,
		StrategyName: strategyName,
		AuthorId:     r.AuthorID,
		AuthorName:   authorName,
		Score:        safeFloat(r.Score),
		TrustScore:   trustScore(r.TradeCount),
		TotalReturn:  safeFloat(r.TotalReturn),
		SharpeRatio:  safeFloat(r.SharpeRatio),
		MaxDrawdown:  safeFloat(r.MaxDrawdown),
		WinRate:      safeFloat(r.WinRate),
		RankChange:   0,
	}
}

func (r trainingRankingRow) toProto() *pb.TrainingRankingItem {
	return &pb.TrainingRankingItem{
		UserId:           r.UserID,
		Username:         fmt.Sprintf("用户 #%d", r.UserID),
		Score:            safeFloat(r.Score),
		TrainingCount:    r.TrainingCount,
		WinCount:         r.WinCount,
		WinRate:          safeFloat(r.WinRate),
		TotalProfit:      safeFloat(r.TotalProfit),
		AvgReturnRate:    safeFloat(r.AvgReturnRate),
		MaxDrawdown:      safeFloat(r.MaxDrawdown),
		BestSingleProfit: safeFloat(r.BestSingleProfit),
		BankruptCount:    r.BankruptCount,
		RankChange:       r.RankChange,
	}
}

func (r *Repository) queryRankings(ctx context.Context, typ pb.RankingType, period pb.RankingPeriod, limit int32, offset int) ([]rankingRow, error) {
	where, args := periodFilter(period, 1)
	args = append(args, limit, offset)
	scoreExpr := scoreExpression(typ)
	orderExpr := orderExpression(typ)
	query := fmt.Sprintf(`
		WITH latest AS (
			SELECT DISTINCT ON (j.strategy_id)
			       j.strategy_id AS strategy_id,
			       COALESCE(j.user_id, 0) AS author_id,
			       COALESCE(NULLIF(j.name, ''), '策略 #' || j.strategy_id::TEXT) AS strategy_name,
			       COALESCE(r.total_return::DOUBLE PRECISION, 0) AS total_return,
			       COALESCE(r.sharpe_ratio::DOUBLE PRECISION, 0) AS sharpe_ratio,
			       COALESCE(r.max_drawdown::DOUBLE PRECISION, 0) AS max_drawdown,
			       COALESCE(r.win_rate::DOUBLE PRECISION, 0) AS win_rate,
			       COALESCE(r.trade_count, 0) AS trade_count,
			       %s AS score,
			       r.generated_at,
			       j.id AS job_id
			FROM backtest_report r
			JOIN backtest_job j ON j.id = r.job_id
			WHERE j.status = 'COMPLETED' AND j.strategy_id IS NOT NULL AND j.strategy_id > 0 %s
			ORDER BY j.strategy_id, r.generated_at DESC, j.id DESC
		)
		SELECT strategy_id, strategy_name, author_id,
		       total_return, sharpe_ratio, max_drawdown, win_rate, trade_count, score
		FROM latest
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, scoreExpr, where, orderExpr, len(args)-1, len(args))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query rankings: %w", err)
	}
	defer rows.Close()
	out := make([]rankingRow, 0, limit)
	for rows.Next() {
		var row rankingRow
		if err := rows.Scan(
			&row.StrategyID, &row.StrategyName, &row.AuthorID,
			&row.TotalReturn, &row.SharpeRatio, &row.MaxDrawdown, &row.WinRate, &row.TradeCount, &row.Score,
		); err != nil {
			return nil, fmt.Errorf("scan ranking row: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) queryTrainingRankings(ctx context.Context, typ pb.TrainingRankingType, period pb.RankingPeriod, limit int32, offset int) ([]trainingRankingRow, error) {
	where, args := trainingPeriodFilter(period, 1)
	args = append(args, limit, offset)
	scoreExpr := trainingScoreExpression(typ)
	orderExpr := trainingOrderExpression(typ)
	query := fmt.Sprintf(`
		WITH agg AS (
				SELECT r.user_id,
			       COUNT(*)::BIGINT AS training_count,
			       SUM(CASE WHEN is_win THEN 1 ELSE 0 END)::BIGINT AS win_count,
			       COALESCE(SUM(profit_amount)::DOUBLE PRECISION, 0) AS total_profit,
			       COALESCE(AVG(return_rate)::DOUBLE PRECISION, 0) AS avg_return_rate,
			       COALESCE(MAX(max_drawdown)::DOUBLE PRECISION, 0) AS max_drawdown,
			       COALESCE(MAX(profit_amount)::DOUBLE PRECISION, 0) AS best_single_profit,
			       SUM(CASE WHEN bankrupt_after_completed THEN 1 ELSE 0 END)::BIGINT AS bankrupt_count,
			       CASE WHEN COUNT(*) = 0 THEN 0 ELSE SUM(CASE WHEN is_win THEN 1 ELSE 0 END)::DOUBLE PRECISION / COUNT(*) END AS win_rate
				FROM training_results r
				JOIN training_sessions s ON s.session_id = r.session_id AND s.user_id = r.user_id
				WHERE r.user_id > 0 AND s.blind_mode = true AND r.return_rate BETWEEN -0.95 AND 5 %s
				GROUP BY r.user_id
		), scored AS (
			SELECT *, %s AS score
			FROM agg
		)
		SELECT user_id, training_count, win_count, win_rate, total_profit,
		       avg_return_rate, max_drawdown, best_single_profit, bankrupt_count, score
		FROM scored
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, where, scoreExpr, trainingEligibilityExpression(typ), orderExpr, len(args)-1, len(args))
	rows, err := r.trainingDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query training rankings: %w", err)
	}
	defer rows.Close()
	out := make([]trainingRankingRow, 0, limit)
	for rows.Next() {
		var row trainingRankingRow
		if err := rows.Scan(
			&row.UserID, &row.TrainingCount, &row.WinCount, &row.WinRate, &row.TotalProfit,
			&row.AvgReturnRate, &row.MaxDrawdown, &row.BestSingleProfit, &row.BankruptCount, &row.Score,
		); err != nil {
			return nil, fmt.Errorf("scan training ranking row: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) ensureTrainingSnapshotSchema(ctx context.Context) error {
	_, err := r.trainingDB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS training_ranking_snapshots (
			snapshot_date DATE NOT NULL,
			ranking_type INT NOT NULL,
			ranking_period INT NOT NULL,
			user_id BIGINT NOT NULL,
			rank INT NOT NULL,
			score DOUBLE PRECISION NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (snapshot_date, ranking_type, ranking_period, user_id)
		);
		CREATE INDEX IF NOT EXISTS idx_training_ranking_snapshots_type_period_date
		ON training_ranking_snapshots (ranking_type, ranking_period, snapshot_date DESC);
		CREATE INDEX IF NOT EXISTS idx_training_ranking_snapshots_type_period_rank
		ON training_ranking_snapshots (ranking_type, ranking_period, rank)`)
	if err != nil {
		return fmt.Errorf("ensure training ranking snapshot schema: %w", err)
	}
	return nil
}

func (r *Repository) previousTrainingSnapshotRanks(ctx context.Context, typ pb.TrainingRankingType, period pb.RankingPeriod) (map[int64]int, error) {
	out := map[int64]int{}
	if err := r.ensureTrainingSnapshotSchema(ctx); err != nil {
		return out, err
	}
	rows, err := r.trainingDB.QueryContext(ctx, `
		WITH previous_date AS (
			SELECT MAX(snapshot_date) AS snapshot_date
			FROM training_ranking_snapshots
			WHERE ranking_type=$1 AND ranking_period=$2 AND snapshot_date < CURRENT_DATE
		)
		SELECT s.user_id, s.rank
		FROM training_ranking_snapshots s
		JOIN previous_date p ON p.snapshot_date = s.snapshot_date
		WHERE s.ranking_type=$1 AND s.ranking_period=$2`, int32(normalizeTrainingType(typ)), int32(normalizePeriod(period)))
	if err != nil {
		return out, fmt.Errorf("query previous training ranking snapshot: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var userID int64
		var rank int
		if err := rows.Scan(&userID, &rank); err != nil {
			return out, fmt.Errorf("scan previous training ranking snapshot: %w", err)
		}
		out[userID] = rank
	}
	return out, rows.Err()
}

func (r *Repository) persistTrainingSnapshot(ctx context.Context, typ pb.TrainingRankingType, period pb.RankingPeriod, rows []trainingRankingRow, offset int) error {
	if len(rows) == 0 {
		return nil
	}
	if err := r.ensureTrainingSnapshotSchema(ctx); err != nil {
		return err
	}
	tx, err := r.trainingDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin training ranking snapshot tx: %w", err)
	}
	defer tx.Rollback()
	for i, row := range rows {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO training_ranking_snapshots (snapshot_date, ranking_type, ranking_period, user_id, rank, score)
			VALUES (CURRENT_DATE, $1, $2, $3, $4, $5)
			ON CONFLICT (snapshot_date, ranking_type, ranking_period, user_id)
			DO UPDATE SET rank=EXCLUDED.rank, score=EXCLUDED.score, created_at=now()`,
			int32(normalizeTrainingType(typ)), int32(normalizePeriod(period)), row.UserID, offset+i+1, row.Score)
		if err != nil {
			return fmt.Errorf("upsert training ranking snapshot: %w", err)
		}
	}
	return tx.Commit()
}

func (r *Repository) queryAuthorRanks(ctx context.Context) ([]authorRow, error) {
	query := fmt.Sprintf(`
		WITH latest AS (
			SELECT DISTINCT ON (j.strategy_id)
			       COALESCE(j.user_id, 0) AS author_id,
			       %s AS score,
			       r.generated_at,
			       j.id AS job_id
			FROM backtest_report r
			JOIN backtest_job j ON j.id = r.job_id
			WHERE j.status = 'COMPLETED' AND j.strategy_id IS NOT NULL AND j.strategy_id > 0
			ORDER BY j.strategy_id, r.generated_at DESC, j.id DESC
		)
		SELECT author_id, AVG(score) AS author_score
		FROM latest
		WHERE author_id > 0
		GROUP BY author_id
		ORDER BY author_score DESC, author_id ASC`, scoreExpression(pb.RankingType_OVERALL))
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query author ranks: %w", err)
	}
	defer rows.Close()
	out := make([]authorRow, 0)
	for rows.Next() {
		var row authorRow
		if err := rows.Scan(&row.AuthorID, &row.Score); err != nil {
			return nil, fmt.Errorf("scan author rank: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *Repository) queryHistory(ctx context.Context, q HistoryQuery) ([]historyRow, error) {
	conditions := []string{"j.status = 'COMPLETED'", "j.strategy_id = $1"}
	args := []any{q.StrategyID}
	if q.StartTime > 0 {
		args = append(args, time.Unix(q.StartTime, 0))
		conditions = append(conditions, fmt.Sprintf("r.generated_at >= $%d", len(args)))
	}
	if q.EndTime > 0 {
		args = append(args, time.Unix(q.EndTime, 0))
		conditions = append(conditions, fmt.Sprintf("r.generated_at <= $%d", len(args)))
	}
	query := fmt.Sprintf(`
		WITH target AS (
			SELECT r.generated_at, %s AS score
			FROM backtest_report r
			JOIN backtest_job j ON j.id = r.job_id
			WHERE %s
			ORDER BY r.generated_at DESC, j.id DESC
			LIMIT 30
		), ranked AS (
			SELECT EXTRACT(EPOCH FROM generated_at)::BIGINT AS snapshot_time,
			       ROW_NUMBER() OVER (ORDER BY score DESC, generated_at DESC)::INT AS rank,
			       score
			FROM target
		)
		SELECT snapshot_time, rank, score
		FROM ranked
		ORDER BY snapshot_time ASC`, scoreExpression(q.Type), strings.Join(conditions, " AND "))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query ranking history: %w", err)
	}
	defer rows.Close()
	out := make([]historyRow, 0)
	for rows.Next() {
		var row historyRow
		if err := rows.Scan(&row.SnapshotTime, &row.Rank, &row.Score); err != nil {
			return nil, fmt.Errorf("scan ranking history: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func scoreExpression(typ pb.RankingType) string {
	switch normalizeType(typ) {
	case pb.RankingType_RETURN:
		return "COALESCE(r.total_return::DOUBLE PRECISION, 0) * 100"
	case pb.RankingType_SHARPE:
		return "COALESCE(r.sharpe_ratio::DOUBLE PRECISION, 0) * 20"
	case pb.RankingType_WIN_RATE:
		return "COALESCE(r.win_rate::DOUBLE PRECISION, 0) * 100"
	case pb.RankingType_DRAWDOWN:
		return "(1 - LEAST(GREATEST(COALESCE(r.max_drawdown::DOUBLE PRECISION, 0), 0), 1)) * 100"
	default:
		return `(
			COALESCE(r.total_return::DOUBLE PRECISION, 0) * 60 +
			COALESCE(r.sharpe_ratio::DOUBLE PRECISION, 0) * 15 +
			COALESCE(r.win_rate::DOUBLE PRECISION, 0) * 25 -
			LEAST(GREATEST(COALESCE(r.max_drawdown::DOUBLE PRECISION, 0), 0), 1) * 40
		)`
	}
}

func orderExpression(typ pb.RankingType) string {
	switch normalizeType(typ) {
	case pb.RankingType_DRAWDOWN:
		return "max_drawdown ASC, total_return DESC, strategy_id ASC"
	case pb.RankingType_RETURN:
		return "total_return DESC, sharpe_ratio DESC, strategy_id ASC"
	case pb.RankingType_SHARPE:
		return "sharpe_ratio DESC, total_return DESC, strategy_id ASC"
	case pb.RankingType_WIN_RATE:
		return "win_rate DESC, total_return DESC, strategy_id ASC"
	default:
		return "score DESC, total_return DESC, strategy_id ASC"
	}
}

func trainingScoreExpression(typ pb.TrainingRankingType) string {
	switch normalizeTrainingType(typ) {
	case pb.TrainingRankingType_TRAINING_TOTAL_PROFIT:
		return "total_profit"
	case pb.TrainingRankingType_TRAINING_RETURN_RATE:
		return "avg_return_rate * 100"
	case pb.TrainingRankingType_TRAINING_WIN_RATE:
		return "win_rate * 100"
	case pb.TrainingRankingType_TRAINING_BEST_SINGLE:
		return "best_single_profit"
	case pb.TrainingRankingType_TRAINING_DRAWDOWN:
		return "(1 - LEAST(GREATEST(max_drawdown, 0), 1)) * 100"
	case pb.TrainingRankingType_TRAINING_ACTIVITY:
		return "training_count"
	default:
		return `(total_profit * 0.01 + avg_return_rate * 100 * 0.25 + win_rate * 100 * 0.25 +
			LEAST(training_count, 100) * 0.2 - LEAST(GREATEST(max_drawdown, 0), 1) * 40 + best_single_profit * 0.005)`
	}
}

func trainingOrderExpression(typ pb.TrainingRankingType) string {
	switch normalizeTrainingType(typ) {
	case pb.TrainingRankingType_TRAINING_DRAWDOWN:
		return "max_drawdown ASC, total_profit DESC, user_id ASC"
	case pb.TrainingRankingType_TRAINING_TOTAL_PROFIT:
		return "total_profit DESC, training_count DESC, user_id ASC"
	case pb.TrainingRankingType_TRAINING_RETURN_RATE:
		return "avg_return_rate DESC, training_count DESC, user_id ASC"
	case pb.TrainingRankingType_TRAINING_WIN_RATE:
		return "win_rate DESC, training_count DESC, user_id ASC"
	case pb.TrainingRankingType_TRAINING_BEST_SINGLE:
		return "best_single_profit DESC, total_profit DESC, user_id ASC"
	case pb.TrainingRankingType_TRAINING_ACTIVITY:
		return "training_count DESC, total_profit DESC, user_id ASC"
	default:
		return "score DESC, total_profit DESC, user_id ASC"
	}
}

func trainingEligibilityExpression(typ pb.TrainingRankingType) string {
	_ = typ
	return "training_count >= 3"
}

func periodFilter(period pb.RankingPeriod, firstArg int) (string, []any) {
	duration := periodDuration(normalizePeriod(period))
	if duration <= 0 {
		return "", nil
	}
	cutoff := time.Now().Add(-duration)
	return fmt.Sprintf("AND r.generated_at >= $%d", firstArg), []any{cutoff}
}

func trainingPeriodFilter(period pb.RankingPeriod, firstArg int) (string, []any) {
	duration := periodDuration(normalizePeriod(period))
	if duration <= 0 {
		return "", nil
	}
	cutoff := time.Now().Add(-duration)
	return fmt.Sprintf("AND r.completed_at >= $%d", firstArg), []any{cutoff}
}

func periodDuration(period pb.RankingPeriod) time.Duration {
	switch period {
	case pb.RankingPeriod_DAILY:
		return 24 * time.Hour
	case pb.RankingPeriod_WEEKLY:
		return 7 * 24 * time.Hour
	case pb.RankingPeriod_MONTHLY:
		return 30 * 24 * time.Hour
	case pb.RankingPeriod_QUARTERLY:
		return 90 * 24 * time.Hour
	case pb.RankingPeriod_YEARLY:
		return 365 * 24 * time.Hour
	default:
		return 0
	}
}

func normalizeType(typ pb.RankingType) pb.RankingType {
	switch typ {
	case pb.RankingType_RETURN, pb.RankingType_SHARPE, pb.RankingType_WIN_RATE,
		pb.RankingType_DRAWDOWN, pb.RankingType_STABILITY, pb.RankingType_OVERALL,
		pb.RankingType_POPULARITY, pb.RankingType_AUTHOR:
		return typ
	default:
		return pb.RankingType_RETURN
	}
}

func normalizeTrainingType(typ pb.TrainingRankingType) pb.TrainingRankingType {
	switch typ {
	case pb.TrainingRankingType_TRAINING_TOTAL_PROFIT,
		pb.TrainingRankingType_TRAINING_RETURN_RATE,
		pb.TrainingRankingType_TRAINING_WIN_RATE,
		pb.TrainingRankingType_TRAINING_BEST_SINGLE,
		pb.TrainingRankingType_TRAINING_DRAWDOWN,
		pb.TrainingRankingType_TRAINING_ACTIVITY,
		pb.TrainingRankingType_TRAINING_OVERALL:
		return typ
	default:
		return pb.TrainingRankingType_TRAINING_TOTAL_PROFIT
	}
}

func trainingSnapshotRankingType(typ pb.TrainingRankingType) pb.RankingType {
	switch normalizeTrainingType(typ) {
	case pb.TrainingRankingType_TRAINING_WIN_RATE:
		return pb.RankingType_WIN_RATE
	case pb.TrainingRankingType_TRAINING_DRAWDOWN:
		return pb.RankingType_DRAWDOWN
	case pb.TrainingRankingType_TRAINING_OVERALL:
		return pb.RankingType_OVERALL
	default:
		return pb.RankingType_RETURN
	}
}

func normalizePeriod(period pb.RankingPeriod) pb.RankingPeriod {
	switch period {
	case pb.RankingPeriod_DAILY, pb.RankingPeriod_WEEKLY, pb.RankingPeriod_MONTHLY,
		pb.RankingPeriod_QUARTERLY, pb.RankingPeriod_YEARLY, pb.RankingPeriod_ALL_TIME:
		return period
	default:
		return pb.RankingPeriod_ALL_TIME
	}
}

func normalizeLimit(limit int32) int32 {
	if limit <= 0 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func parseCursor(cursor string) int {
	offset, err := strconv.Atoi(cursor)
	if err != nil || offset < 0 {
		return 0
	}
	return offset
}

func trustScore(tradeCount int32) float64 {
	if tradeCount <= 0 {
		return 0
	}
	score := math.Log1p(float64(tradeCount)) / math.Log1p(100) * 100
	if score > 100 {
		return 100
	}
	return score
}

func safeFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func emptyCursor() *commonpb.Cursor {
	return &commonpb.Cursor{HasMore: false}
}
