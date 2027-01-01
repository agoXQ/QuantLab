package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/agoXQ/QuantLab/app/market/pb"
)

type warmKey struct{}

// WarmCoverage restricts speculative work. Interactive checks never inherit this flag.
func WarmCoverage(ctx context.Context, db *sql.DB, q *pb.CoverageRequest) (*CoverageDetails, error) {
	return PreviewCoverage(context.WithValue(ctx, warmKey{}, true), db, q, false)
}

var errWarmBudget = errors.New("background limit book budget exceeded")

const warmLimitBytes = 128 << 20

type warmIndex struct {
	codes     map[string]int
	remaining int
}

func newWarmIndex(codes []string) *warmIndex {
	w := &warmIndex{codes: make(map[string]int, len(codes)), remaining: warmLimitBytes}
	for _, c := range codes {
		if _, ok := w.codes[c]; !ok {
			w.codes[c] = len(w.codes)
		}
	}
	return w
}

type warmDay struct {
	index *warmIndex
	pairs [][2]uint64
}

func (w *warmIndex) day() (*warmDay, error) {
	n := len(w.codes)
	if n > w.remaining/16 {
		return nil, errWarmBudget
	}
	w.remaining -= n * 16
	return &warmDay{w, make([][2]uint64, n)}, nil
}

// Zero means absent. One represents an invalid price. Encode the exact
// decimal coefficient and scale, or decline warming without rounding.
func compactPrice(raw string) (uint64, error) {
	key := priceKey(raw)
	if key == "" {
		return 1, nil
	}
	whole, fraction, _ := strings.Cut(key, ".")
	if len(fraction) > 31 {
		return 0, errWarmBudget
	}
	v, err := strconv.ParseUint(whole+fraction, 10, 60)
	if err != nil {
		return 0, errWarmBudget
	}
	// Large coefficients use the upper half and three scale bits.
	if v >= 1<<58 {
		if len(fraction) > 7 {
			return 0, errWarmBudget
		}
		return 1<<63 | v<<3 | uint64(len(fraction)), nil
	}
	return v<<5 | uint64(len(fraction)), nil
}
func expandPrice(v uint64) string {
	if v < 2 {
		return ""
	}
	scale, coefficient := int(v&31), v>>5
	if v >= 1<<63 {
		scale, coefficient = int(v&7), (v&^(uint64(1)<<63))>>3
	}
	s := strconv.FormatUint(coefficient, 10)
	digits := strings.Repeat("0", 12+scale-len(s)) + s
	return digits[:12] + "." + digits[12:]
}
func (w *warmDay) put(code, raw string) error {
	i, ok := w.index.codes[code]
	if !ok {
		return errWarmBudget
	}
	if w.pairs[i][0] != 0 {
		w.pairs[i] = [2]uint64{1, 1}
		return nil
	}
	hi, lo, _ := strings.Cut(raw, "|")
	// A present upper with an absent lower cannot be produced by
	// compactPrice. Reserve this pair for the exact BSE marker.
	if bseMarker(hi, lo) {
		w.pairs[i] = [2]uint64{1, 0}
		return nil
	}
	h, e := compactPrice(hi)
	if e != nil {
		return e
	}
	l, e := compactPrice(lo)
	if e != nil {
		return e
	}
	w.pairs[i] = [2]uint64{h, l}
	return nil
}
func (w *warmDay) pair(code string) [2]string {
	i, ok := w.index.codes[code]
	if !ok {
		return [2]string{}
	}
	p := w.pairs[i]
	if p == [2]uint64{1, 0} {
		return [2]string{noDailyLimit, noDailyLimit}
	}
	return [2]string{expandPrice(p[0]), expandPrice(p[1])}
}
