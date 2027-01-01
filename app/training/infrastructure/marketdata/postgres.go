// Package marketdata adapts the Market Data database for Training sample generation.
package marketdata

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/google/uuid"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

const (
	defaultUniverseLimit = 500
	maxUniverseLimit     = 2000
	replayPreloadLimit   = 320
	dateCandidateLimit   = 500
)

type FormulaResolver interface {
	ResolveFormula(ctx context.Context, userID int64, formulaID string) (string, error)
}

type Screener interface {
	Screen(ctx context.Context, req ScreenRequest) ([]ScreenItem, error)
}

type TrainedSampleChecker interface {
	AlreadyTrained(ctx context.Context, userID int64, symbol string, startDate time.Time) bool
}

type ScreenRequest struct {
	FormulaProfile string
	Formula        string
	AsOfDate       time.Time
	Market         string
	Exchange       string
	Limit          int
	StockCodes     []string
}

type ScreenItem struct {
	StockCode string
	StockName string
	Exchange  string
}

type Provider struct {
	db       *sql.DB
	formula  FormulaResolver
	screener Screener
	trained  TrainedSampleChecker
	clock    func() time.Time
}

func NewProvider(db *sql.DB, formula FormulaResolver, screener Screener, trained TrainedSampleChecker, clock func() time.Time) *Provider {
	if clock == nil {
		clock = time.Now
	}
	return &Provider{db: db, formula: formula, screener: screener, trained: trained, clock: clock}
}

func (p *Provider) Generate(ctx context.Context, req dom.CreateTrainingInput) (*dom.OpportunityBatch, []*dom.Opportunity, error) {
	if p == nil || p.db == nil {
		return nil, nil, fmt.Errorf("marketdata postgres provider is not configured")
	}
	barCount := dom.NormalizeBarCount(req.BarCount)
	mode := req.Mode
	if mode == "" {
		mode = dom.ModeBlindRandom
	}
	market := normalizeMarket(req.Market)
	formula, err := p.resolveFormula(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	if mode == dom.ModeBlindRandom && req.SelectedDate == "" && formula == "" {
		return p.generateBlindRandom(ctx, req, barCount, market)
	}
	selectedDate, err := p.resolveStartDate(ctx, mode, req.SelectedDate, barCount)
	if err != nil {
		return nil, nil, err
	}
	if mode == dom.ModeSpecifiedDate {
		eligible, err := p.hasAnyEligibleSecurity(ctx, selectedDate, barCount)
		if err != nil {
			return nil, nil, err
		}
		if !eligible {
			return nil, nil, domainErr.ErrNoAvailableTrainingSample
		}
	}
	candidates, err := p.loadCandidates(ctx, req, selectedDate, barCount, market, formula)
	if err != nil {
		return nil, nil, err
	}
	if len(candidates) == 0 {
		return nil, nil, domainErr.ErrNoAvailableTrainingSample
	}
	if mode == dom.ModeBlindRandom && formula == "" && len(candidates) > 1 {
		idx := rand.New(rand.NewSource(p.clock().UnixNano())).Intn(len(candidates))
		candidates = candidates[idx : idx+1]
	}
	return p.buildBatch(ctx, req, market, selectedDate, barCount, candidates)
}

func (p *Provider) resolveFormula(ctx context.Context, req dom.CreateTrainingInput) (string, error) {
	formula := strings.TrimSpace(req.FormulaText)
	if formula != "" || strings.TrimSpace(req.FormulaID) == "" || p.formula == nil {
		return formula, nil
	}
	return p.formula.ResolveFormula(ctx, req.UserID, req.FormulaID)
}

func (p *Provider) generateBlindRandom(ctx context.Context, req dom.CreateTrainingInput, barCount int, market string) (*dom.OpportunityBatch, []*dom.Opportunity, error) {
	items, err := p.listRandomUniverse(ctx, market, req.Exchange, req.FilterConfig, maxUniverseLimit)
	if err != nil {
		return nil, nil, err
	}
	seed := p.clock().UnixNano()
	rand.New(rand.NewSource(seed)).Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		selectedDate, err := p.randomEligibleDateForCode(ctx, item.StockCode, barCount)
		if err != nil {
			continue
		}
		if p.alreadyTrained(ctx, req.UserID, item.StockCode, selectedDate) {
			continue
		}
		batch, opportunities, err := p.buildBatch(ctx, req, market, selectedDate, barCount, []ScreenItem{item})
		if err != nil {
			continue
		}
		return batch, opportunities, nil
	}
	return nil, nil, domainErr.ErrNoAvailableTrainingSample
}

func (p *Provider) buildBatch(ctx context.Context, req dom.CreateTrainingInput, market string, selectedDate time.Time, barCount int, candidates []ScreenItem) (*dom.OpportunityBatch, []*dom.Opportunity, error) {
	now := p.clock()
	batchID := "tb_" + uuid.NewString()
	batch := &dom.OpportunityBatch{
		BatchID:          batchID,
		UserID:           req.UserID,
		Mode:             req.Mode,
		FormulaID:        req.FormulaID,
		Market:           market,
		Exchange:         strings.ToUpper(strings.TrimSpace(req.Exchange)),
		SelectedDate:     req.SelectedDate,
		AdjustmentType:   req.AdjustmentType,
		BarCount:         barCount,
		FilterConfig:     req.FilterConfig,
		FeeConfig:        req.FeeConfig,
		OrderConfig:      req.OrderConfig,
		MarginConfig:     req.MarginConfig,
		SourceStrategyID: req.SourceStrategyID,
		SourceVersionID:  req.SourceVersionID,
		Status:           "CREATED",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	opportunities := make([]*dom.Opportunity, 0, len(candidates))
	for i, item := range candidates {
		status := dom.OpportunityLocked
		if i == 0 {
			status = dom.OpportunityUnlocked
		}
		endDate, err := p.nthForwardDate(ctx, item.StockCode, selectedDate, barCount)
		if err != nil {
			continue
		}
		preloadDate, err := p.preloadStartDate(ctx, item.StockCode, selectedDate)
		if err != nil {
			continue
		}
		opportunities = append(opportunities, &dom.Opportunity{
			OpportunityID:  "op_" + uuid.NewString(),
			BatchID:        batchID,
			UserID:         req.UserID,
			Symbol:         item.StockCode,
			SecurityName:   item.StockName,
			Exchange:       item.Exchange,
			Market:         market,
			StartTradeDate: formatDate(selectedDate),
			EndTradeDate:   formatDate(endDate),
			PreloadDate:    formatDate(preloadDate),
			BarCount:       barCount,
			SequenceNo:     i + 1,
			BlindMode:      req.Mode == dom.ModeBlindRandom,
			Status:         status,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
	if len(opportunities) == 0 {
		return nil, nil, domainErr.ErrNoAvailableTrainingSample
	}
	return batch, opportunities, nil
}

func (p *Provider) LoadReplayBars(ctx context.Context, opportunity *dom.Opportunity, adjustment string) ([]dom.Bar, error) {
	_ = adjustment
	start, err := parseDate(opportunity.PreloadDate)
	if err != nil {
		start, err = parseDate(opportunity.StartTradeDate)
		if err != nil {
			return nil, err
		}
	}
	end, err := parseDate(opportunity.EndTradeDate)
	if err != nil {
		end, err = parseDate(opportunity.StartTradeDate)
		if err != nil {
			return nil, err
		}
	}
	rows, err := p.db.QueryContext(ctx, `
		SELECT stock_code, trade_date,
		       COALESCE(open_price, 0), COALESCE(high_price, 0), COALESCE(low_price, 0), COALESCE(close_price, 0),
		       COALESCE(volume, 0), COALESCE(amount, 0)
		FROM market_bar
		WHERE stock_code = $1 AND period = 'day' AND trade_date >= $2 AND trade_date <= $3
		ORDER BY trade_date ASC`, strings.ToUpper(opportunity.Symbol), start, end)
	if err != nil {
		return nil, fmt.Errorf("query replay bars: %w", err)
	}
	defer rows.Close()
	bars := make([]dom.Bar, 0, replayPreloadLimit+opportunity.BarCount)
	var prevClose float64
	for rows.Next() {
		var (
			code                           string
			date                           time.Time
			open, high, low, close, amount float64
			volume                         int64
		)
		if err := rows.Scan(&code, &date, &open, &high, &low, &close, &volume, &amount); err != nil {
			return nil, fmt.Errorf("scan replay bar: %w", err)
		}
		pct := 0.0
		if prevClose > 0 {
			pct = (close - prevClose) / prevClose
		}
		limitUp, limitDown := calcLimitPrices(prevClose)
		limitStatus := dom.LimitStatusNone
		if limitUp > 0 && close >= limitUp {
			limitStatus = dom.LimitStatusLimitUp
		} else if limitDown > 0 && close <= limitDown {
			limitStatus = dom.LimitStatusLimitDown
		}
		bars = append(bars, dom.Bar{
			Symbol:      code,
			BarIndex:    len(bars),
			TradeDate:   formatDate(date),
			Open:        open,
			Close:       close,
			High:        high,
			Low:         low,
			Volume:      float64(volume),
			Amount:      amount,
			PctChange:   pct,
			LimitUp:     limitUp,
			LimitDown:   limitDown,
			LimitStatus: limitStatus,
			Tradable:    true,
		})
		prevClose = close
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return bars, nil
}

func (p *Provider) resolveStartDate(ctx context.Context, mode dom.Mode, selected string, barCount int) (time.Time, error) {
	if selected != "" {
		selectedDate, err := parseDate(selected)
		if err != nil {
			return time.Time{}, err
		}
		latestDate, err := p.latestAvailableDate(ctx)
		if err != nil {
			return time.Time{}, err
		}
		if selectedDate.After(latestDate) {
			return time.Time{}, domainErr.ErrNoAvailableTrainingSample
		}
		return selectedDate, nil
	}
	if mode == dom.ModeSpecifiedDate {
		return time.Time{}, fmt.Errorf("selected_date is required for specified date mode")
	}
	var d time.Time
	err := p.db.QueryRowContext(ctx, `
		WITH ranked AS (
			SELECT stock_code, trade_date,
			       ROW_NUMBER() OVER (PARTITION BY stock_code ORDER BY trade_date ASC) AS rn,
			       COUNT(*) OVER (PARTITION BY stock_code) AS cnt
			FROM market_bar
			WHERE period = 'day'
		), eligible_dates AS (
			SELECT DISTINCT trade_date
			FROM ranked
			WHERE rn > $1 AND cnt - rn + 1 >= $2
			ORDER BY trade_date DESC
			LIMIT $3
		)
		SELECT trade_date
		FROM eligible_dates
		ORDER BY random()
		LIMIT 1`, dom.PreloadBarCount, barCount, dateCandidateLimit).Scan(&d)
	if err == sql.ErrNoRows {
		return time.Time{}, domainErr.ErrNoAvailableTrainingSample
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("query candidate date: %w", err)
	}
	return d, nil
}

func (p *Provider) latestAvailableDate(ctx context.Context) (time.Time, error) {
	var d time.Time
	err := p.db.QueryRowContext(ctx, `SELECT MAX(trade_date) FROM market_bar WHERE period = 'day'`).Scan(&d)
	if err != nil || d.IsZero() {
		return time.Time{}, domainErr.ErrNoAvailableTrainingSample
	}
	return d, nil
}

func (p *Provider) loadCandidates(ctx context.Context, req dom.CreateTrainingInput, selectedDate time.Time, barCount int, market string, formula string) ([]ScreenItem, error) {
	if formula != "" {
		if p.screener == nil {
			return nil, fmt.Errorf("formula screener unavailable")
		}
		items, err := p.screener.Screen(ctx, ScreenRequest{Formula: formula, FormulaProfile: req.FormulaProfile, AsOfDate: selectedDate, Market: market, Exchange: req.Exchange, Limit: maxUniverseLimit})
		if err != nil {
			return nil, err
		}
		return p.filterCandidatesByBars(ctx, items, selectedDate, barCount, req), nil
	}
	items, err := p.listUniverse(ctx, market, req.Exchange, selectedDate, barCount, req)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (p *Provider) listUniverse(ctx context.Context, market, exchange string, selectedDate time.Time, barCount int, req dom.CreateTrainingInput) ([]ScreenItem, error) {
	return p.listEligibleUniverse(ctx, market, exchange, selectedDate, barCount, req, defaultUniverseLimit)
}

func (p *Provider) listEligibleUniverse(ctx context.Context, market, exchange string, selectedDate time.Time, barCount int, req dom.CreateTrainingInput, limit int) ([]ScreenItem, error) {
	args := []any{}
	conditions := []string{"COALESCE(s.status, 'LISTED') = 'LISTED'"}
	if exchange = strings.ToUpper(strings.TrimSpace(exchange)); exchange != "" {
		args = append(args, exchange)
		conditions = append(conditions, fmt.Sprintf("s.exchange = $%d", len(args)))
	}
	if market != "" && market != "CN_A" {
		args = append(args, market)
		conditions = append(conditions, fmt.Sprintf("s.market = $%d", len(args)))
	}
	if req.FilterConfig.ExcludeDelisted {
		conditions = append(conditions, "s.delisting_date IS NULL")
	}
	if limit <= 0 || limit > maxUniverseLimit {
		limit = defaultUniverseLimit
	}
	args = append(args, selectedDate, dom.PreloadBarCount, barCount)
	selectedDateArg := len(args) - 2
	preloadArg := len(args) - 1
	barCountArg := len(args)
	args = append(args, limit)
	query := fmt.Sprintf(`
		WITH date_codes AS (
			SELECT DISTINCT stock_code
			FROM market_bar
			WHERE period = 'day' AND trade_date = $%d
		), eligible AS (
			SELECT dc.stock_code
			FROM date_codes dc
			WHERE (SELECT COUNT(*) FROM market_bar b WHERE b.stock_code = dc.stock_code AND b.period = 'day' AND b.trade_date < $%d) >= $%d
			  AND (SELECT COUNT(*) FROM market_bar b WHERE b.stock_code = dc.stock_code AND b.period = 'day' AND b.trade_date >= $%d) >= $%d
		)
		SELECT s.stock_code, s.stock_name, s.exchange
		FROM security s
		JOIN eligible e ON e.stock_code = s.stock_code
		WHERE %s
		ORDER BY random()
		LIMIT $%d`, selectedDateArg, selectedDateArg, preloadArg, selectedDateArg, barCountArg, strings.Join(conditions, " AND "), len(args))
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query security universe: %w", err)
	}
	defer rows.Close()
	out := make([]ScreenItem, 0, limit)
	for rows.Next() {
		var item ScreenItem
		if err := rows.Scan(&item.StockCode, &item.StockName, &item.Exchange); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (p *Provider) listRandomUniverse(ctx context.Context, market, exchange string, filter dom.FilterConfig, limit int) ([]ScreenItem, error) {
	args := []any{}
	conditions := []string{"COALESCE(status, 'LISTED') = 'LISTED'"}
	if exchange = strings.ToUpper(strings.TrimSpace(exchange)); exchange != "" {
		args = append(args, exchange)
		conditions = append(conditions, fmt.Sprintf("exchange = $%d", len(args)))
	}
	if market != "" && market != "CN_A" {
		args = append(args, market)
		conditions = append(conditions, fmt.Sprintf("market = $%d", len(args)))
	}
	if filter.ExcludeDelisted {
		conditions = append(conditions, "delisting_date IS NULL")
	}
	if limit <= 0 || limit > maxUniverseLimit {
		limit = maxUniverseLimit
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT stock_code, stock_name, exchange
		FROM security
		WHERE %s
		ORDER BY random()
		LIMIT $%d`, strings.Join(conditions, " AND "), len(args))
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query random security universe: %w", err)
	}
	defer rows.Close()
	out := make([]ScreenItem, 0, limit)
	for rows.Next() {
		var item ScreenItem
		if err := rows.Scan(&item.StockCode, &item.StockName, &item.Exchange); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (p *Provider) randomEligibleDateForCode(ctx context.Context, code string, barCount int) (time.Time, error) {
	var d time.Time
	err := p.db.QueryRowContext(ctx, `
		WITH ranked AS (
			SELECT trade_date,
			       ROW_NUMBER() OVER (ORDER BY trade_date ASC) AS rn,
			       COUNT(*) OVER () AS cnt
			FROM market_bar
			WHERE stock_code = $1 AND period = 'day'
		), eligible_dates AS (
			SELECT trade_date
			FROM ranked
			WHERE rn > $2 AND cnt - rn + 1 >= $3
		)
		SELECT trade_date
		FROM eligible_dates
		ORDER BY random()
		LIMIT 1`, strings.ToUpper(code), dom.PreloadBarCount, barCount).Scan(&d)
	if err == sql.ErrNoRows {
		return time.Time{}, domainErr.ErrNoAvailableTrainingSample
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("query random eligible date: %w", err)
	}
	return d, nil
}

func (p *Provider) randomEligibleDate(ctx context.Context, barCount int) (time.Time, error) {
	var d time.Time
	err := p.db.QueryRowContext(ctx, `
		WITH trade_dates AS (
			SELECT trade_date,
			       ROW_NUMBER() OVER (ORDER BY trade_date ASC) AS rn,
			       COUNT(*) OVER () AS cnt
			FROM (
				SELECT DISTINCT trade_date
				FROM market_bar
				WHERE period = 'day'
			) d
		), eligible_dates AS (
			SELECT trade_date
			FROM trade_dates
			WHERE rn > $1 AND cnt - rn + 1 >= $2
			ORDER BY trade_date DESC
			LIMIT $3
		)
		SELECT trade_date
		FROM eligible_dates
		ORDER BY random()
		LIMIT 1`, dom.PreloadBarCount, barCount, dateCandidateLimit).Scan(&d)
	if err == sql.ErrNoRows {
		return time.Time{}, domainErr.ErrNoAvailableTrainingSample
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("query random eligible date: %w", err)
	}
	return d, nil
}

func (p *Provider) filterCandidatesByBars(ctx context.Context, items []ScreenItem, selectedDate time.Time, barCount int, req dom.CreateTrainingInput) []ScreenItem {
	eligible, err := p.eligibleCodeSet(ctx, screenItemCodes(items), selectedDate, barCount)
	if err != nil {
		return nil
	}
	out := make([]ScreenItem, 0, len(items))
	for _, item := range items {
		if p.alreadyTrained(ctx, req.UserID, item.StockCode, selectedDate) {
			continue
		}
		if !eligible[strings.ToUpper(item.StockCode)] {
			continue
		}
		out = append(out, item)
	}
	return out
}

func (p *Provider) eligibleCodeSet(ctx context.Context, codes []string, selectedDate time.Time, barCount int) (map[string]bool, error) {
	out := map[string]bool{}
	if len(codes) == 0 {
		return out, nil
	}
	placeholders := make([]string, 0, len(codes))
	args := make([]any, 0, len(codes)+3)
	for _, code := range codes {
		args = append(args, strings.ToUpper(code))
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	args = append(args, selectedDate, dom.PreloadBarCount, barCount)
	selectedDateArg := len(args) - 2
	preloadArg := len(args) - 1
	barCountArg := len(args)
	query := fmt.Sprintf(`
		WITH input_codes AS (
			SELECT UNNEST(ARRAY[%s]::text[]) AS stock_code
		)
		SELECT ic.stock_code
		FROM input_codes ic
		WHERE EXISTS (SELECT 1 FROM market_bar b WHERE b.stock_code = ic.stock_code AND b.period = 'day' AND b.trade_date = $%d)
		  AND (SELECT COUNT(*) FROM market_bar b WHERE b.stock_code = ic.stock_code AND b.period = 'day' AND b.trade_date < $%d) >= $%d
		  AND (SELECT COUNT(*) FROM market_bar b WHERE b.stock_code = ic.stock_code AND b.period = 'day' AND b.trade_date >= $%d) >= $%d`, strings.Join(placeholders, ","), selectedDateArg, selectedDateArg, preloadArg, selectedDateArg, barCountArg)
	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query eligible screen codes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		out[strings.ToUpper(code)] = true
	}
	return out, rows.Err()
}

func screenItemCodes(items []ScreenItem) []string {
	codes := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		code := strings.ToUpper(strings.TrimSpace(item.StockCode))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
	}
	return codes
}

func (p *Provider) hasEnoughBars(ctx context.Context, code string, selectedDate time.Time, barCount int) bool {
	var before, after int
	_ = p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM market_bar WHERE stock_code = $1 AND period = 'day' AND trade_date < $2`, strings.ToUpper(code), selectedDate).Scan(&before)
	_ = p.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM market_bar WHERE stock_code = $1 AND period = 'day' AND trade_date >= $2`, strings.ToUpper(code), selectedDate).Scan(&after)
	return before >= dom.PreloadBarCount && after >= barCount
}

func (p *Provider) preloadStartDate(ctx context.Context, code string, start time.Time) (time.Time, error) {
	row := p.db.QueryRowContext(ctx, `
		SELECT trade_date
		FROM (
			SELECT trade_date
			FROM market_bar
			WHERE stock_code = $1 AND period = 'day' AND trade_date < $2
			ORDER BY trade_date DESC
			LIMIT $3
		) t
		ORDER BY trade_date ASC
		LIMIT 1`, strings.ToUpper(code), start, replayPreloadLimit)
	var d time.Time
	if err := row.Scan(&d); err != nil {
		return time.Time{}, err
	}
	return d, nil
}

func (p *Provider) alreadyTrained(ctx context.Context, userID int64, code string, selectedDate time.Time) bool {
	if p.trained == nil {
		return false
	}
	return p.trained.AlreadyTrained(ctx, userID, strings.ToUpper(code), selectedDate)
}

func (p *Provider) hasAnyEligibleSecurity(ctx context.Context, selectedDate time.Time, barCount int) (bool, error) {
	var exists bool
	err := p.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT dc.stock_code
			FROM (
				SELECT DISTINCT stock_code
				FROM market_bar
				WHERE period = 'day' AND trade_date = $1
			) dc
			WHERE (SELECT COUNT(*) FROM market_bar b WHERE b.stock_code = dc.stock_code AND b.period = 'day' AND b.trade_date < $1) >= $2
			  AND (SELECT COUNT(*) FROM market_bar b WHERE b.stock_code = dc.stock_code AND b.period = 'day' AND b.trade_date >= $1) >= $3
			LIMIT 1
		)`, selectedDate, dom.PreloadBarCount, barCount).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (p *Provider) nthForwardDate(ctx context.Context, code string, start time.Time, n int) (time.Time, error) {
	row := p.db.QueryRowContext(ctx, `SELECT trade_date FROM market_bar WHERE stock_code = $1 AND period = 'day' AND trade_date >= $2 ORDER BY trade_date ASC OFFSET $3 LIMIT 1`, strings.ToUpper(code), start, n-1)
	var d time.Time
	if err := row.Scan(&d); err != nil {
		return time.Time{}, err
	}
	return d, nil
}

func (p *Provider) nthBackwardDate(ctx context.Context, code string, start time.Time, n int) (time.Time, error) {
	row := p.db.QueryRowContext(ctx, `SELECT trade_date FROM market_bar WHERE stock_code = $1 AND period = 'day' AND trade_date < $2 ORDER BY trade_date DESC OFFSET $3 LIMIT 1`, strings.ToUpper(code), start, n-1)
	var d time.Time
	if err := row.Scan(&d); err != nil {
		return time.Time{}, err
	}
	return d, nil
}

func normalizeMarket(raw string) string {
	market := strings.ToUpper(strings.TrimSpace(raw))
	if market == "" || market == "CN" {
		return "CN_A"
	}
	return market
}

func parseDate(raw string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", "20060102"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date: %s", raw)
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func calcLimitPrices(prevClose float64) (float64, float64) {
	if prevClose <= 0 {
		return 0, 0
	}
	return round2(prevClose * 1.1), round2(prevClose * 0.9)
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
