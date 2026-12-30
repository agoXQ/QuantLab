package evaluator

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type accountEvaluation struct {
	ctx      context.Context
	port     domain.AccountDataPort
	scope    *domain.AccountScope
	anchor   time.Time
	points   map[string]time.Time
	codes    domain.AccountCodePort
	universe []string
	aliases  map[string]string
	data     map[string]*accountIndex
	fixed    *accountIndex
}

func needsAccountData(root ast.Node) bool {
	needed := false
	walkAST(root, func(node ast.Node) {
		if call, ok := node.(*ast.FunctionCall); ok && function.IsTDXAccount(call.Name) {
			needed = true
		}
	})
	return needed
}

const accountBlockPrefix = "MY."

func isAccountBlock(label string) bool { return strings.HasPrefix(label, accountBlockPrefix) }

func mayUseAccountBlock(call *ast.FunctionCall) bool {
	if (call.Name != "INBLOCK" && call.Name != "BLOCKSETNUM") || len(call.Args) != 1 {
		return false
	}
	literal, ok := call.Args[0].(*ast.StringLiteral)
	return !ok || isAccountBlock(literal.Value)
}

func needsAccountBlocks(root ast.Node) bool {
	needed := false
	walkAST(root, func(node ast.Node) {
		if call, ok := node.(*ast.FunctionCall); ok && mayUseAccountBlock(call) {
			needed = true
		}
	})
	return needed
}

func newAccountEvaluation(ctx context.Context, deps domain.DataPort, req domain.Request, bars map[string][]series.Bar) *accountEvaluation {
	state := accountQuery(ctx, deps, req)
	if source, ok := deps.(interface{ FixedAccountData() *accountdata.Data }); ok {
		if snapshot := source.FixedAccountData(); snapshot != nil {
			build := sync.OnceValue(func() *accountIndex { return indexAccount(snapshot) })
			if cache, _ := replaydata.Attempt(ctx); cache != nil {
				type indexKey struct{ data *accountdata.Data }
				v, _ := cache.LoadOrStore(indexKey{snapshot}, build)
				build = v.(func() *accountIndex)
			}
			state.fixed = build()
			if r := replaydata.Get(ctx); r != nil && r.Extended != nil {
				state.aliases = r.Extended.Aliases
			}
		}
	}
	for _, code := range req.Universe {
		for _, day := range securityDays(tailBars(bars[code], req.LookbackBars)) {
			state.addDay(day)
		}
	}
	return state
}

func accountQuery(ctx context.Context, deps domain.DataPort, req domain.Request) *accountEvaluation {
	port, _ := deps.(domain.AccountDataPort)
	cutoff, ok := domain.DailyCutoff(ctx)
	if !ok {
		cutoff = marketingest.VisibilityCutoff(req.AsOfDate)
	}
	codes, _ := deps.(domain.AccountCodePort)
	return &accountEvaluation{ctx: ctx, scope: domain.AccountScopeFrom(ctx),
		port: port, codes: codes, universe: req.Universe, anchor: cutoff, points: make(map[string]time.Time)}
}

func (a *accountEvaluation) addDay(day time.Time) {
	key := marketDay(day, a.anchor)
	if _, set := a.points[key]; set {
		return
	}
	visible := a.anchor
	if !day.IsZero() {
		y, m, d := day.In(shanghaiTradingZone).Date()
		eod := time.Date(y, m, d+1, 0, 0, 0, 0, shanghaiTradingZone).Add(-time.Microsecond)
		if eod.Before(visible) {
			visible = eod
		}
	}
	a.points[key] = visible
}

func (a *accountEvaluation) load() error {
	if a.data != nil {
		return nil
	}
	if a.scope == nil || a.scope.Owner <= 0 {
		return accountdata.ErrAccess
	}
	if a.port == nil {
		return fmt.Errorf("账户公式数据源未配置")
	}
	keys := make([]string, 0, len(a.points))
	for key := range a.points {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	cutoffs := make([]time.Time, len(keys))
	for i, key := range keys {
		cutoffs[i] = a.points[key]
	}
	values, revision, err := a.port.LoadAccountData(a.ctx, a.scope.Owner, a.scope.Revision, cutoffs)
	if err != nil {
		return err
	}
	if len(values) != len(keys) {
		return fmt.Errorf("账户公式快照日期数量不符")
	}
	if a.codes != nil {
		a.aliases, err = a.codes.ResolveAccountCodes(a.ctx, a.universe)
		if err != nil {
			return err
		}
	}
	a.scope.Revision = &revision
	a.data = make(map[string]*accountIndex, len(keys))
	indexes := make(map[*accountdata.Data]*accountIndex)
	for i, key := range keys {
		snapshot := values[i]
		if snapshot == nil {
			continue
		}
		index := indexes[snapshot]
		if index == nil {
			index = indexAccount(snapshot)
			indexes[snapshot] = index
		}
		a.data[key] = index
	}
	return nil
}

func indexAccount(snapshot *accountdata.Data) *accountIndex {
	return &accountIndex{markers: snapshot.Markers, portfolios: indexAccountGroups(snapshot.Portfolios), blocks: indexAccountGroups(snapshot.Blocks), members: snapshot.Blocks}
}

type accountIndex struct {
	markers            map[string]string
	members            map[string][]string
	portfolios, blocks map[string][]string
}

func indexAccountGroups(groups map[string][]string) map[string][]string {
	byCode := make(map[string][]string)
	for name, codes := range groups {
		for _, code := range codes {
			byCode[code] = append(byCode[code], name)
		}
	}
	for _, names := range byCode {
		sort.Strings(names)
	}
	return byCode
}

func (a *accountEvaluation) board(date, label string) boardMembers {
	if index := a.data[date]; index != nil {
		members, ok := index.members[strings.TrimPrefix(label, accountBlockPrefix)]
		codes := append([]string(nil), members...)
		sort.Strings(codes)
		return boardMembers{codes: codes, aliases: a.aliases, known: ok}
	}
	return boardMembers{}
}

func (a *accountEvaluation) code(raw string) string {
	code := strings.ToUpper(raw)
	if full := a.aliases[code]; full != "" {
		return full
	}
	return code
}

func (e *evaluator) evalAccount(c *stockContext, call *ast.FunctionCall) (value, error) {
	if c.account.fixed == nil {
		if err := c.account.load(); err != nil {
			return value{}, err
		}
	}
	days := securityDays(c.bars)
	last := len(days) - 1
	code := c.account.code(c.stockCode)
	number := call.Name == "ZHBLOCKNUM" || call.Name == "ZDBLOCKNUM"
	values := make([]series.StringValue, len(days))
	numbers := make([]float64, len(days))
	for i, day := range days {
		if err := c.account.ctx.Err(); err != nil {
			return value{}, err
		}
		data := c.account.fixed
		if data == nil {
			data = c.account.data[marketDay(day, c.account.anchor)]
		}
		if data == nil || !strings.Contains(code, ".") {
			numbers[i] = math.NaN()
			continue
		}
		if call.Name == "TOKENWORD" {
			values[i] = series.StringValue{Text: data.markers[code], Valid: true}
			continue
		}
		groups := data.blocks
		if call.Name == "ZHBLOCK" || call.Name == "ZHBLOCKNUM" {
			groups = data.portfolios
		}
		names := groups[code]
		if number {
			numbers[i] = float64(len(names))
		} else {
			values[i] = series.StringValue{Text: strings.Join(names, ","), Valid: true}
		}
	}
	if number {
		if math.IsNaN(numbers[last]) {
			c.historyWarnings++
		}
		if len(c.bars) == 0 {
			return numberValue(numbers[last]), nil
		}
		out, err := series.NewSeries(days, numbers)
		return seriesValue(out), err
	}
	if !values[last].Valid {
		c.historyWarnings++
	}
	if len(c.bars) == 0 {
		return stringValue(values[last]), nil
	}
	return stringSeriesValue(days, values)
}
