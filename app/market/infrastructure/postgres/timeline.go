package postgres

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type interval struct{ first, last string }

func (x interval) active(day string) bool { return day >= x.first && (x.last == "" || day < x.last) }

type series struct {
	digest  string
	members map[string]interval
	factors map[string][]float64
	stops   map[string]map[string]bool
	dates   map[string]int
}
type seriesKey struct{}

func timeline(ctx context.Context) *series { v, _ := ctx.Value(seriesKey{}).(*series); return v }
func seriesSHA(ctx context.Context) string {
	if v := timeline(ctx); v != nil {
		if r := retiredScope(ctx); r != "" {
			return v.digest + "/retired/" + r
		}
		return v.digest
	}
	return ""
}

var archive = sync.OnceValues(func() (*series, error) {
	return loadSeries("/srv/quantlab-data/market-history-v1", os.Getenv("QL_HISTORY_SHA"))
})

func FrozenHistory(ctx context.Context, sha string) (context.Context, error) {
	if sha == "" {
		return ctx, nil
	}
	v, e := archive()
	if e != nil {
		return ctx, e
	}
	if v.digest != sha {
		return ctx, fmt.Errorf("history changed")
	}
	return context.WithValue(ctx, seriesKey{}, v), nil
}

// The listed pool includes exchanges outside the vetted SH/SZ interval file.
// Retain them with database boundaries. Never assign missing prices to a retiree.
func HistoricalPool(ctx context.Context, codes []string, start, end string) (context.Context, []string, error) {
	sha := os.Getenv("QL_HISTORY_SHA")
	if sha == "" || start < "2020-01-01" || end > "2025-12-31" || len(codes) < 1000 {
		return ctx, codes, nil
	}
	ctx, err := FrozenHistory(ctx, sha)
	if err != nil {
		return ctx, nil, err
	}
	ctx, err = FrozenRetired(ctx, os.Getenv("QL_RETIRED_SHA"))
	if err != nil {
		return ctx, nil, err
	}
	v := timeline(ctx)
	supp, err := replaydata.Retired(retiredScope(ctx))
	if err != nil {
		return ctx, nil, err
	}
	return ctx, datedPool(v, supp, codes, start, end), nil
}

func datedPool(v *series, supp replaydata.RetiredBook, codes []string, start, end string) []string {
	pool := make([]string, 0, len(codes))
	for _, code := range codes {
		if _, ok := v.members[code]; !ok {
			if x, found := supp[code]; found && strings.HasPrefix(code, "92") && x.First > end {
				continue
			}
			pool = append(pool, code)
		}
	}
	for code, x := range v.members {
		if x.active(start) || (x.first > start && x.first <= end) {
			pool = append(pool, code)
		}
	}
	slices.Sort(pool)
	return slices.Compact(pool)
}
func loadSeries(root, want string) (*series, error) {
	t := &series{members: map[string]interval{}, factors: map[string][]float64{}, dates: map[string]int{}, stops: map[string]map[string]bool{}}
	files, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, f := range files {
		name := f.Name()
		member := name == "bao-membership-202001-202512-v1.gz"
		if !member && !strings.HasSuffix(name, "-adj_factor.json.gz") && !strings.HasSuffix(name, "-suspend_d.json.gz") {
			continue
		}
		b, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			return nil, e
		}
		sum := sha256.Sum256(b)
		h.Write([]byte(name))
		h.Write(sum[:])
		z, e := gzip.NewReader(bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
		if member {
			var m struct {
				Source    string
				Intervals [][3]string
			}
			e = json.NewDecoder(z).Decode(&m)
			z.Close()
			if e != nil || m.Source != "baostock.stock_basic" {
				return nil, fmt.Errorf("invalid intervals")
			}
			for _, row := range m.Intervals {
				if len(row[0]) != 9 {
					return nil, fmt.Errorf("invalid symbol")
				}
				code := row[0][3:]
				if _, ok := t.members[code]; ok || row[1] == "" || row[2] != "" && row[2] <= row[1] {
					return nil, fmt.Errorf("invalid membership")
				}
				t.members[code] = interval{row[1], row[2]}
			}
			continue
		}
		raw, e := io.ReadAll(z)
		z.Close()
		if e != nil {
			return nil, e
		}
		var r struct {
			Source, Dataset, Date string
			Rows                  []struct {
				Symbol string  `json:"ts_code"`
				Day    string  `json:"trade_date"`
				Factor float64 `json:"adj_factor"`
				Status string  `json:"suspend_type"`
				Timing string  `json:"suspend_timing"`
			}
		}
		if json.Unmarshal(raw, &r) != nil || r.Source != "daoshare" || name != r.Date+"-"+r.Dataset+".json.gz" {
			return nil, fmt.Errorf("invalid archive %s", name)
		}
		d, e := time.Parse("20060102", r.Date)
		if e != nil {
			return nil, e
		}
		day := d.Format(time.DateOnly)
		if r.Dataset == "adj_factor" {
			t.dates[day] = len(t.dates) + 1
		}
		for _, y := range r.Rows {
			if y.Day != r.Date || len(y.Symbol) != 9 {
				return nil, fmt.Errorf("invalid row %s", name)
			}
			code := y.Symbol[:6]
			if !(strings.HasSuffix(y.Symbol, ".SH") && code[0] == '6' || strings.HasSuffix(y.Symbol, ".SZ") && (code[0] == '0' || code[0] == '3')) {
				continue
			}
			if r.Dataset == "adj_factor" {
				if t.factors[code] == nil {
					t.factors[code] = make([]float64, 1, 1300)
				}
				a := t.factors[code]
				i := t.dates[day]
				for len(a) <= i {
					a = append(a, 0)
				}
				if a[i] != 0 || y.Factor <= 0 {
					return nil, fmt.Errorf("invalid factor")
				}
				a[i] = y.Factor
				t.factors[code] = a
			} else if y.Status == "S" && y.Timing == "" {
				if t.stops[code] == nil {
					t.stops[code] = map[string]bool{}
				}
				t.stops[code][day] = true
			}
		}
	}
	t.digest = fmt.Sprintf("%x", h.Sum(nil))
	if t.digest != want || len(t.members) == 0 {
		return nil, fmt.Errorf("unverified history")
	}
	return t, nil
}

// Keep raw prices unchanged. Compare like-for-like cumulative factors where present.
func reconcileDay(h *replaydata.History, factor float64, fields string, halt bool) string {
	if factor > 0 {
		h.Factors++
		tail := fields[strings.LastIndex(fields, ",")+1:]
		if raw := strings.TrimSuffix(tail, ")"); raw != "" {
			f, e := strconv.ParseFloat(raw, 64)
			if e != nil || math.IsNaN(f) || math.Abs(f-factor) > 1e-6 {
				return "factor_conflict"
			}
			h.Matched++
		}
	}
	if halt {
		cols := strings.Split(fields, ",")
		if len(cols) != 7 {
			return "halt_conflict"
		}
		v, e := strconv.ParseFloat(cols[4], 64)
		if e != nil || v != 0 {
			return "halt_conflict"
		}
		h.Halts++
	}
	return ""
}
