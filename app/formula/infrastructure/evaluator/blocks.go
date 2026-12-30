package evaluator

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

type blockData struct {
	ctx   context.Context
	port  domain.BlockDataPort
	asOf  time.Time
	query domain.BlockQuery
	days  map[time.Time]*domain.BlockDay
}

func planBlockQuery(root ast.Node) (query domain.BlockQuery) {
	seen := make(map[string]bool)
	walkAST(root, func(n ast.Node) {
		call, ok := n.(*ast.FunctionCall)
		if !ok {
			return
		}
		def, ok := function.TDXBlock(call.Name)
		if !ok {
			return
		}
		if mayUseAccountBlock(call) {
			if _, literal := call.Args[0].(*ast.StringLiteral); literal {
				return
			}
		}
		for _, dataset := range def.DataDependencies {
			if !seen[dataset] {
				query.Datasets = append(query.Datasets, dataset)
				seen[dataset] = true
			}
		}
		if call.Name == "TOTALHQINFO" && len(call.Args) == 1 {
			switch literalNumber(call.Args[0]) {
			case 3, 4:
				query.Limits = true
			case 5:
				query.Previous = true
			}
		}
		switch call.Name {
		case "ADVANCE", "DECLINE", "INDEXADV":
			query.Widths = true
		}
	})
	return query
}

func newBlockData(ctx context.Context, port domain.BlockDataPort, req domain.Request, query domain.BlockQuery, bars map[string][]series.Bar) *blockData {
	days := make(map[time.Time]bool)
	for _, code := range req.Universe {
		for _, day := range securityDays(tailBars(bars[code], req.LookbackBars)) {
			days[day] = true
		}
	}
	for d := range days {
		query.Days = append(query.Days, d)
	}
	query.Codes = req.Universe
	return &blockData{ctx: ctx, port: port, asOf: req.AsOfDate, query: query}
}

func (d *blockData) load() error {
	if d == nil || d.port == nil {
		return nil
	}
	days, err := d.port.LoadBlockDays(d.ctx, d.asOf, d.query)
	if err == nil {
		d.days, d.port = days, nil
	}
	return err
}

func literalNumber(node ast.Node) int {
	if value, ok := node.(*ast.NumberLiteral); ok {
		return int(value.Value)
	}
	return 0
}

func (e *evaluator) evalBlock(c *stockContext, call *ast.FunctionCall, def function.FunctionDefinition) (value, error) {
	var argument value
	if call.Name == "INBLOCK" || call.Name == "BLOCKSETNUM" {
		var err error
		argument, err = e.evalNode(c, call.Args[0])
		if err != nil {
			return value{}, err
		}
	}
	days := securityDays(c.bars)
	text := make([]series.StringValue, len(days))
	nums := make([]float64, len(days))
	for i, date := range days {
		args := blockArguments{}
		if argument.kind == valueKindString {
			args.name = argument.stringAt(i).Text
			if isAccountBlock(args.name) {
				if err := c.account.load(); err != nil {
					return value{}, err
				}
				board := c.account.board(marketDay(date, c.account.anchor), args.name)
				nums[i] = math.NaN()
				if board.known {
					if call.Name == "BLOCKSETNUM" {
						nums[i] = float64(len(board.codes))
					} else if code := c.account.code(c.stockCode); strings.Contains(code, ".") {
						nums[i] = boolNumberBlock(slices.Contains(board.codes, code))
					}
				}
				continue
			}
		}
		if err := c.blocks.load(); err != nil {
			return value{}, fmt.Errorf("读取历史板块数据: %w", err)
		}
		switch call.Name {
		case "MAINZSHQ":
			args.first, args.second = literalNumber(call.Args[0]), literalNumber(call.Args[1])
		case "TOTALHQINFO", "GNBKZSCODE", "FGBKZSCODE":
			args.first = literalNumber(call.Args[0])
		}
		if c.blocks != nil {
			text[i], nums[i] = blockSample(c.blocks.days[date], strings.ToUpper(c.stockCode), call.Name, args)
		} else {
			nums[i] = math.NaN()
		}
	}
	last := len(days) - 1
	if def.ReturnType == function.TypeStringSeries {
		if !text[last].Valid {
			c.historyWarnings++
		}
		if len(c.bars) == 0 {
			return stringValue(text[last]), nil
		}
		return stringSeriesValue(days, text)
	}
	if math.IsNaN(nums[last]) {
		c.historyWarnings++
	}
	if len(c.bars) == 0 {
		return numberValue(nums[last]), nil
	}
	out, err := series.NewSeries(days, nums)
	return seriesValue(out), err
}

type blockArguments struct {
	first, second int
	name          string
}

var mainIndexes = [...]string{"", "000001.SH", "399001.SZ", "399006.SZ", "000688.SH", "899050.BJ"}

func mainIndex(code string) string {
	for _, index := range mainIndexes[1:] {
		if code == index {
			return index
		}
	}
	symbol, market, _ := strings.Cut(code, ".")
	switch market {
	case "SH":
		if strings.HasPrefix(symbol, "688") || strings.HasPrefix(symbol, "689") {
			return mainIndexes[4]
		}
		return mainIndexes[1]
	case "SZ":
		if strings.HasPrefix(symbol, "30") {
			return mainIndexes[3]
		}
		return mainIndexes[2]
	case "BJ":
		return mainIndexes[5]
	}
	return ""
}

func observedNumber(fields map[string]float64, key string) float64 {
	if n, ok := fields[key]; ok {
		return n
	}
	return math.NaN()
}

// ReplayQuote resolves the requested symbol using the evaluator's own market mapping.
func ReplayQuote(code string, call *ast.FunctionCall) (string, string) {
	if call.Name == "INDEXA" {
		return amountIndex(code), "amount"
	}
	if call.Name != "MAINZSHQ" || len(call.Args) != 2 || literalNumber(call.Args[1]) != 0 {
		return "", ""
	}
	n := literalNumber(call.Args[0])
	if n == 0 {
		return mainIndex(code), "close"
	}
	if n < 0 || n >= len(mainIndexes) {
		return "", ""
	}
	return mainIndexes[n], "close"
}

func amountIndex(code string) string {
	switch index := mainIndex(code); index {
	case "399001.SZ":
		return "399107.SZ"
	case "399006.SZ":
		return "399102.SZ"
	default:
		return index
	}
}

func blockSample(day *domain.BlockDay, code, name string, args blockArguments) (series.StringValue, float64) {
	unknown := math.NaN()
	if day == nil {
		return series.StringValue{}, unknown
	}
	if canonical, ok := day.Aliases[code]; ok {
		code = canonical
	}
	switch name {
	case "MAINZSHQ":
		index := mainIndexes[args.first]
		if args.first == 0 {
			index = mainIndex(code)
		}
		field := [...]string{"close", "pre_close", "open", "high", "low"}[args.second]
		return series.StringValue{}, observedNumber(day.Quotes[index], field)
	case "TOTALHQINFO":
		field := [...]string{"", "up", "down", "upper", "lower", "", "amount"}[args.first]
		if args.first == 5 && day.PreviousUp != nil {
			return series.StringValue{}, *day.PreviousUp
		}
		return series.StringValue{}, observedNumber(day.Total, field)
	case "INDEXA":
		index := amountIndex(code)
		return series.StringValue{}, observedNumber(day.Quotes[index], "amount") * 1000
	case "INDEXADV", "ADVANCE", "DECLINE":
		index := code
		if name == "INDEXADV" {
			index = mainIndex(code)
		}
		if strings.HasSuffix(index, ".TDX") {
			field := "up_num"
			if name == "DECLINE" {
				field = "down_num"
			}
			return series.StringValue{}, observedNumber(day.Quotes[index], field)
		}
		field := "up"
		if name == "DECLINE" {
			field = "down"
		}
		return series.StringValue{}, observedNumber(day.Width[index], field)
	case "LEVEL1HYBLOCK", "MOREHYBLOCK":
		industry, ok := day.Industries[code]
		level := 0
		if name == "MOREHYBLOCK" {
			level = 2
		}
		return series.StringValue{Text: industry.Names[level], Valid: ok && industry.Names[level] != ""}, unknown
	case "INBLOCK", "BLOCKSETNUM":
		return series.StringValue{}, namedBlockSample(day, code, name, args.name)
	case "HYSYL", "HYSJL":
		index := code
		if day.Quotes[index] == nil {
			if matches, _ := matchingBlocks(day, code, "行业板块"); len(matches) == 1 {
				index = matches[0]
			}
		}
		field := "pe"
		if name == "HYSJL" {
			field = "pb"
		}
		return series.StringValue{}, observedNumber(day.Quotes[index], field)
	default:
		return stockBlockSample(day, code, name, args.first)
	}
}

func stockBlockSample(day *domain.BlockDay, code, name string, ordinal int) (series.StringValue, float64) {
	unknown := math.NaN()
	var kind string
	switch name {
	case "HYBLOCK", "HYZSCODE":
		kind = "行业板块"
	case "DYBLOCK":
		kind = "地区板块"
	case "GNBLOCK", "GNBLOCKNUM", "GNBKZSCODE":
		kind = "概念板块"
	case "FGBLOCK", "FGBLOCKNUM", "FGBKZSCODE":
		kind = "风格板块"
	case "ZSBLOCK", "ZSBLOCKNUM":
		kind = "index"
	}
	if !strings.Contains(code, ".") {
		return series.StringValue{}, unknown
	}
	matches, complete := matchingBlocks(day, code, kind)
	if !complete {
		return series.StringValue{}, unknown
	}
	switch name {
	case "GNBLOCKNUM", "FGBLOCKNUM", "ZSBLOCKNUM":
		return series.StringValue{}, float64(len(matches))
	case "HYBLOCK", "DYBLOCK", "HYZSCODE":
		if len(matches) != 1 {
			return series.StringValue{}, unknown
		}
		if name == "HYZSCODE" {
			ordinal = 1
		}
	}
	if ordinal > 0 {
		if ordinal > len(matches) {
			return series.StringValue{}, unknown
		}
		symbol, _, _ := strings.Cut(matches[ordinal-1], ".")
		return series.StringValue{Text: symbol, Valid: true}, unknown
	}
	names := make([]string, len(matches))
	for i, match := range matches {
		names[i] = day.Blocks[match].Name
	}
	return series.StringValue{Text: strings.Join(names, ","), Valid: true}, unknown
}

func matchingBlocks(day *domain.BlockDay, code, kind string) ([]string, bool) {
	var matches []string
	known := false
	complete := true
	for id, block := range day.Blocks {
		blockKind := block.Kind
		if blockKind == "地域板块" {
			blockKind = "地区板块"
		}
		if blockKind != kind {
			continue
		}
		known = true
		complete = complete && block.Complete
		if block.Complete && block.Matching[code] {
			matches = append(matches, id)
		}
	}
	sort.Strings(matches)
	return matches, known && complete
}

func namedBlockSample(day *domain.BlockDay, code, name, label string) float64 {
	unknown := math.NaN()
	if label == "" {
		return unknown
	}
	if filter := systemBlock(label); filter != nil {
		if !day.Published["stock_basic"] {
			return unknown
		}
		if name == "INBLOCK" {
			if !strings.Contains(code, ".") {
				return unknown
			}
			return boolNumberBlock(day.Securities[code] && filter(code))
		}
		count := 0
		for member := range day.Securities {
			if filter(member) {
				count++
			}
		}
		return float64(count)
	}
	found := blockByName(day, label)
	block, ok := day.Blocks[found]
	if !ok || !block.Complete {
		return unknown
	}
	if name == "BLOCKSETNUM" {
		return float64(block.Count)
	}
	if !strings.Contains(code, ".") {
		return unknown
	}
	if block.Kind == "sw" {
		hierarchy, ok := day.Industries[code]
		if !ok {
			return unknown
		}
		for _, industry := range hierarchy.Codes {
			if industry == found {
				return 1
			}
		}
		return 0
	}
	return boolNumberBlock(block.Matching[code])
}

func boolNumberBlock(match bool) float64 {
	if match {
		return 1
	}
	return 0
}

func systemBlock(label string) func(string) bool {
	switch strings.ReplaceAll(label, "Ａ", "A") {
	case "上证A股":
		return func(code string) bool { return strings.HasSuffix(code, ".SH") }
	case "深证A股":
		return func(code string) bool { return strings.HasSuffix(code, ".SZ") }
	case "沪深A股":
		return func(code string) bool { return strings.HasSuffix(code, ".SH") || strings.HasSuffix(code, ".SZ") }
	case "全部A股", "沪深京A股":
		return func(code string) bool {
			return strings.HasSuffix(code, ".SH") || strings.HasSuffix(code, ".SZ") || strings.HasSuffix(code, ".BJ")
		}
	case "创业板":
		return func(code string) bool { return strings.HasPrefix(code, "30") && strings.HasSuffix(code, ".SZ") }
	case "科创板":
		return func(code string) bool {
			return (strings.HasPrefix(code, "688") || strings.HasPrefix(code, "689")) && strings.HasSuffix(code, ".SH")
		}
	}
	return nil
}

// BindSector resolves only an unambiguous source-specific identity at inception.
func BindSector(day *domain.BlockDay, label string) string {
	if day == nil || !day.Published["dc_index"] {
		return ""
	}
	id := blockByName(day, label)
	if !strings.HasSuffix(id, ".DC") {
		return ""
	}
	return id
}

func blockByName(day *domain.BlockDay, label string) string {
	id, bound := day.BoundLabels[label]
	var kind string
	switch {
	case strings.HasPrefix(label, "GN."):
		label, kind = label[3:], "概念板块"
	case strings.HasPrefix(label, "HY."):
		label, kind = label[3:], "行业板块"
	}
	if bound {
		if b, ok := day.Blocks[id]; ok && kind != "" && b.Kind == kind {
			return id
		}
		return ""
	}
	var found string
	for id, block := range day.Blocks {
		if (id == label || block.Name == label) && (kind == "" || kind == block.Kind) {
			if found != "" {
				return ""
			}
			found = id
		}
	}
	return found
}
