package evaluator

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

type boardPoint struct {
	label, date string
}

type boardMembers struct {
	codes   []string
	aliases map[string]string
	known   bool
}

func (s *crossEvaluation) membership(days []time.Time, labels map[string]bool) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	missing := make(map[string]bool)
	pendingDays := make(map[string]time.Time)
	for _, day := range days {
		date := marketDay(day, s.request.AsOfDate)
		for label := range labels {
			if _, known := s.memberships[boardPoint{label, date}]; !known {
				missing[label] = true
				marketDate, err := time.Parse(time.DateOnly, date)
				if err != nil {
					return err
				}
				pendingDays[date] = marketDate
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	port, ok := s.port.(domain.BlockDataPort)
	if !ok {
		return nil
	}
	if len(missing)*len(pendingDays) > maxCrossSamples {
		return fmt.Errorf("跨证券板块查询超过样本上限")
	}
	query := domain.BlockQuery{Codes: s.request.Universe, AllMembers: true}
	needs := map[string]bool{}
	for label := range missing {
		if systemBlock(label) != nil {
			needs["stock_basic"] = true
		} else {
			for _, dataset := range []string{"tdx_index", "tdx_member", "index_member_all", "index_weight"} {
				needs[dataset] = true
			}
			plain := strings.TrimPrefix(strings.TrimPrefix(label, "GN."), "HY.")
			query.MemberLabels = append(query.MemberLabels, plain)
		}
	}
	query.Datasets = sortedSet(needs)
	for _, day := range pendingDays {
		query.Days = append(query.Days, day)
	}
	byDay, err := port.LoadBlockDays(s.ctx, s.request.AsOfDate, query)
	if err != nil {
		return err
	}
	for date, axis := range pendingDays {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		for label := range missing {
			key := boardPoint{label, date}
			if _, exists := s.memberships[key]; exists {
				continue
			}
			members := completeMembers(byDay[axis], label)
			s.memberSamples += len(members.codes)
			if len(members.codes) > maxCrossMembers || s.memberSamples > maxCrossSamples {
				return fmt.Errorf("跨证券计算的板块成分超过上限")
			}
			s.memberships[key] = members
		}
	}
	return nil
}

func (s *crossEvaluation) accountMembership(days []time.Time, labels map[string]bool) error {
	if len(labels) == 0 {
		return nil
	}
	query := accountQuery(s.ctx, s.port, s.request)
	for _, day := range days {
		date := marketDay(day, query.anchor)
		for label := range labels {
			if _, exists := s.memberships[boardPoint{label, date}]; !exists {
				query.addDay(day)
				break
			}
		}
	}
	if len(query.points) == 0 {
		return nil
	}
	if len(labels)*len(query.points) > maxCrossSamples {
		return fmt.Errorf("跨证券板块查询超过样本上限")
	}
	if err := query.load(); err != nil {
		return err
	}
	for date := range query.points {
		for label := range labels {
			key := boardPoint{label, date}
			if _, exists := s.memberships[key]; exists {
				continue
			}
			members := query.board(date, label)
			s.memberSamples += len(members.codes)
			if len(members.codes) > maxCrossMembers || s.memberSamples > maxCrossSamples {
				return fmt.Errorf("跨证券计算的板块成分超过上限")
			}
			s.memberships[key] = members
		}
	}
	return nil
}

func completeMembers(day *domain.BlockDay, label string) boardMembers {
	if day == nil {
		return boardMembers{}
	}
	var codes []string
	if filter := systemBlock(label); filter != nil {
		if !day.Published["stock_basic"] {
			return boardMembers{}
		}
		for code := range day.Securities {
			if filter(code) {
				codes = append(codes, code)
			}
		}
	} else {
		id := blockByName(day, label)
		block, ok := day.Blocks[id]
		if !ok || !block.Complete {
			return boardMembers{}
		}
		if block.Kind == "sw" {
			for code, entry := range day.Industries {
				for _, industry := range entry.Codes {
					if industry == id {
						codes = append(codes, code)
						break
					}
				}
			}
		} else {
			codes = sortedSet(block.Matching)
		}
		if len(codes) != block.Count {
			return boardMembers{}
		}
	}
	sort.Strings(codes)
	return boardMembers{codes: codes, aliases: day.Aliases, known: true}
}

type statKey struct {
	operator            string
	output              indicatorOutput
	field, mode, weight int
}

type statPoint struct {
	boardPoint
	statKey
}

type statResult struct {
	value   float64
	ranks   map[string]float64
	partial bool
}

func (e *evaluator) crossStatistics(s *crossEvaluation, current string, call *ast.FunctionCall, input value, days []time.Time) ([]float64, bool, error) {
	labels := make(map[string]bool)
	accountLabels := make(map[string]bool)
	for label := range s.labels {
		if !isAccountBlock(label) {
			labels[label] = true
		}
	}
	points := make([]boardPoint, len(days))
	for i, day := range days {
		label := input.stringAt(i)
		points[i] = boardPoint{label.Text, marketDay(day, s.request.AsOfDate)}
		if label.Valid && label.Text != "" {
			if isAccountBlock(label.Text) {
				accountLabels[label.Text] = true
			} else {
				labels[label.Text] = true
			}
		}
	}
	allDays := append(append([]time.Time(nil), s.rootDays...), days...)
	if err := s.accountMembership(allDays, accountLabels); err != nil {
		return nil, false, fmt.Errorf("读取账户历史板块: %w", err)
	}
	if err := s.membership(allDays, labels); err != nil {
		return nil, false, fmt.Errorf("读取横截面历史成分: %w", err)
	}
	key := statKey{operator: call.Name}
	if call.Name == function.HorCalc {
		key.field, key.mode = literalNumber(call.Args[1]), literalNumber(call.Args[2])
		if key.mode == 2 {
			key.weight = literalNumber(call.Args[3])
		}
	} else {
		key.output, key.mode = referenceOutput(call), literalNumber(call.Args[3])
	}
	pending := make(map[boardPoint]bool)
	members := make(map[string]bool)
	for _, point := range points {
		if _, ready := s.statistics[statPoint{point, key}]; ready || pending[point] || !s.memberships[point].known {
			continue
		}
		pending[point] = true
		for _, code := range s.memberships[point].codes {
			members[code] = true
		}
	}
	if len(pending) > 0 {
		if err := e.computeStats(s, call, key, pending, sortedSet(members)); err != nil {
			return nil, false, err
		}
	}
	out := make([]float64, len(points))
	for i, point := range points {
		result, known := s.statistics[statPoint{point, key}]
		if !known {
			out[i] = math.NaN()
			continue
		}
		if isRank(key) {
			code := strings.ToUpper(current)
			if qualified := s.memberships[point].aliases[code]; qualified != "" {
				code = qualified
			}
			out[i] = observedNumber(result.ranks, code)
		} else {
			out[i] = result.value
			if !validCrossValue(out[i]) {
				out[i] = math.NaN()
			}
		}
	}
	return out, s.statistics[statPoint{points[len(points)-1], key}].partial, nil
}

func isRank(key statKey) bool {
	return key.operator == function.InSort || key.operator == function.HorCalc && key.mode == 1
}

func (e *evaluator) computeStats(s *crossEvaluation, call *ast.FunctionCall, key statKey, pending map[boardPoint]bool, members []string) error {
	var measure func(code, date string) (float64, float64)
	if key.operator == function.HorCalc {
		var err error
		points := make([]boardPoint, 0, len(pending))
		for point := range pending {
			points = append(points, point)
		}
		measure, err = s.horizontalMeasures(call, members, points)
		if err != nil {
			return err
		}
	} else {
		if err := e.evaluateIndicator(s, key.output, members); err != nil {
			return err
		}
		measure = func(code, date string) (float64, float64) {
			return observedNumber(s.series[indicatorSample{key.output, code}], date), 1
		}
	}
	for p := range pending {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		board := s.memberships[p]
		if s.statSamples += len(board.codes); s.statSamples > maxCrossSamples {
			return fmt.Errorf("横截面统计超过样本上限")
		}
		values := make([]memberValue, 0, len(board.codes))
		for ordinal, member := range board.codes {
			if ordinal%128 == 0 {
				if err := s.ctx.Err(); err != nil {
					return err
				}
			}
			n, weight := measure(member, p.date)
			if validCrossValue(n) && validCrossValue(weight) && weight > 0 {
				values = append(values, memberValue{member, ordinal + 1, n, weight})
			}
		}
		result := statResult{partial: len(values) < len(board.codes)}
		if isRank(key) {
			result.ranks = rankCross(values, key.operator == function.InSort && key.mode == 1)
		} else {
			result.value = aggregateCross(key, values)
		}
		s.statistics[statPoint{p, key}] = result
	}
	return nil
}

type memberValue struct {
	code    string
	ordinal int
	value   float64
	weight  float64
}

func rankCross(data []memberValue, ascending bool) map[string]float64 {
	sort.Slice(data, func(i, j int) bool {
		if data[i].value == data[j].value {
			return data[i].code < data[j].code
		}
		if ascending {
			return data[i].value < data[j].value
		}
		return data[i].value > data[j].value
	})
	ranks := make(map[string]float64, len(data))
	for rank, member := range data {
		ranks[member.code] = float64(rank + 1)
	}
	return ranks
}

func aggregateCross(key statKey, data []memberValue) float64 {
	if len(data) == 0 {
		return math.NaN()
	}
	var sum, weightSum float64
	maxValue, minValue := data[0], data[0]
	for _, sample := range data {
		sum += sample.value * sample.weight
		weightSum += sample.weight
		if sample.value > maxValue.value {
			maxValue = sample
		}
		if sample.value < minValue.value {
			minValue = sample
		}
	}
	if key.operator == function.HorCalc && key.mode == 2 || key.operator == function.InSum && key.mode == 1 {
		return sum / weightSum
	}
	if key.operator == function.InSum {
		switch key.mode {
		case 2:
			return maxValue.value
		case 3:
			return minValue.value
		case 4:
			return float64(maxValue.ordinal)
		case 5:
			return float64(minValue.ordinal)
		}
	}
	return sum
}

func (s *crossEvaluation) horizontalMeasures(call *ast.FunctionCall, codes []string, boards []boardPoint) (func(string, string) (float64, float64), error) {
	req := domain.BarsRequest{StockCodes: codes, AsOfDate: s.request.AsOfDate, LookbackBars: s.request.LookbackBars,
		DataVersion: s.request.DataVersion, Timeframe: "day"}
	if _, err := s.loadBars(s.ctx, req); err != nil {
		return nil, err
	}
	field, weight := crossFields(call)
	if field != "" || weight != "" {
		if err := s.loadCrossFields(boards); err != nil {
			return nil, err
		}
	}
	return func(code, date string) (float64, float64) {
		bars := s.bars[code]
		i := sort.Search(len(bars), func(i int) bool {
			return marketDay(bars[i].Timestamp, s.request.AsOfDate) >= date
		})
		if i == len(bars) || marketDay(bars[i].Timestamp, s.request.AsOfDate) != date {
			return math.NaN(), 1
		}
		point := domain.CrossFieldPoint{Code: code, Date: date}
		w := 1.0
		if weight != "" {
			w = observedNumber(s.fields[point], weight)
		}
		return horizontalValue(literalNumber(call.Args[1]), bars[i], s.fields[point], field), w
	}, nil
}

func horizontalValue(id int, bar series.Bar, fields map[string]float64, field string) float64 {
	switch id {
	case 100:
		return bar.High
	case 101:
		return bar.Open
	case 102:
		return bar.Low
	case 103:
		return bar.Close
	case 104:
		return bar.Volume / 100
	case 105:
		return observedNumber(fields, field)
	case 106:
		return bar.Amount
	}
	return math.NaN()
}

func (s *crossEvaluation) loadCrossFields(boards []boardPoint) error {
	port, ok := s.port.(domain.CrossFieldsPort)
	if !ok {
		return nil
	}
	var pending []domain.CrossFieldPoint
	seen := make(map[domain.CrossFieldPoint]bool)
	for _, board := range boards {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		for _, code := range s.memberships[board].codes {
			point := domain.CrossFieldPoint{Code: code, Date: board.date}
			if _, loaded := s.fields[point]; !loaded && !seen[point] {
				pending = append(pending, point)
				seen[point] = true
			}
		}
	}
	if len(pending) == 0 {
		return nil
	}
	result, err := port.LoadCrossFields(s.ctx, s.request.AsOfDate, pending, sortedSet(s.wantedFields))
	if err != nil {
		return err
	}
	for _, point := range pending {
		s.fields[point] = result[point]
	}
	return nil
}
