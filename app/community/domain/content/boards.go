package content

import (
	"encoding/json"
	"strings"
	"time"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	errs "github.com/agoXQ/QuantLab/app/community/domain/errors"
)

type StockShare struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Date      string `json:"vote_date"`
	Direction string `json:"direction"`
	Reason    string `json:"reason"`
}
type FormulaRef struct {
	Kind       string `json:"kind"`
	Rule       string `json:"rule_type"`
	Profile    string `json:"formula_profile"`
	Revision   string `json:"revision"`
	Expression string `json:"expression,omitempty"`
	Name       string `json:"name,omitempty"`
	Updated    int64  `json:"updated_at,omitempty"`
	ID         int64  `json:"id,omitempty"`
}
type Extra struct {
	V       int         `json:"v"`
	Tags    []string    `json:"tags,omitempty"`
	Stock   *StockShare `json:"stock,omitempty"`
	Formula *FormulaRef `json:"formula,omitempty"`
}

func (e Extra) Encode() string { b, _ := json.Marshal(e); return string(b) }

func Decode(raw string) Extra {
	var e Extra
	if json.Unmarshal([]byte(raw), &e) != nil || e.V != 1 {
		return Extra{}
	}
	return e
}

func (e *Extra) Validate(kind string, created time.Time) error {
	if len(e.Tags) > 3 || (kind != "formula" && (len(e.Tags) > 0 || e.Formula != nil)) {
		return errs.ErrInvalidContent
	}
	seen := map[string]bool{}
	for i, v := range e.Tags {
		v = strings.TrimSpace(v)
		switch v {
		case "趋势", "均线", "量价", "突破", "回调":
		default:
			return errs.ErrInvalidContent
		}
		if seen[v] {
			return errs.ErrInvalidContent
		}
		seen[v] = true
		e.Tags[i] = v
	}
	if e.Stock != nil {
		if kind != StockPredictionType {
			return errs.ErrInvalidContent
		}
		if e.Stock.Date != created.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format(time.DateOnly) {
			return errs.ErrClosed
		}
	}
	return nil
}

func (c *Content) Visible() bool {
	return c != nil && c.Status == common.Status_PUBLISHED && c.Visibility == common.Visibility_PUBLIC
}

type BoardFilter struct {
	Author  int64
	Types   []string
	Exclude bool
	Before  time.Time
	ID      int64
	Limit   int
	IDs     []int64
}

func BoardTypes(board string) ([]string, bool) {
	switch board {
	case "all":
		return nil, true
	case "formula", "training":
		return []string{board}, true
	case "research":
		return []string{"strategy", "backtest", "portfolio"}, true
	case "stock":
		return []string{StockPredictionType}, true
	case "general":
		return []string{StockPredictionType, "strategy", "backtest", "portfolio", "training", "formula"}, true
	}
	return nil, false
}

type State struct {
	ID      int64
	Deleted bool
}
