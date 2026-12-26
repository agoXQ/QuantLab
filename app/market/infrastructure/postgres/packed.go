package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/lib/pq"
)

const packDir = "/srv/quantlab-data/limits-v1"
const recordSize = 14

type historyKey struct{}

func historyDigest(ctx context.Context) string {
	v, _ := ctx.Value(historyKey{}).(string)
	return v
}

// A job with no history digest always uses its original verification path.
func VerifyPacked(ctx context.Context, db *sql.DB, q *pb.CoverageRequest, digest string) (*CoverageDetails, error) {
	if digest == "" {
		return nil, errors.New("missing historical limit digest")
	}
	return CheckOpeningCoverage(context.WithValue(ctx, historyKey{}, digest), db, q)
}

func historyContext(ctx context.Context, q *pb.CoverageRequest, strict bool) (context.Context, error) {
	if strict || q == nil || len(q.Codes) < 1000 || q.DataVersion != "tushare-daily-raw-v1" || q.Start > "2024-12-31" || q.End < "2020-01-01" {
		return ctx, nil
	}
	for _, dep := range q.Required {
		if dep == "adjustment" {
			return ctx, nil
		}
	}
	raw, e := os.ReadFile(packDir + "/sha256")
	if errors.Is(e, os.ErrNotExist) {
		return ctx, nil
	}
	if e != nil {
		return ctx, e
	}
	digest := strings.TrimSpace(string(raw))
	if v, e := hex.DecodeString(digest); e != nil || len(v) != sha256.Size {
		return ctx, errors.New("invalid limit manifest")
	}
	return context.WithValue(ctx, historyKey{}, digest), nil
}

func attachHistory(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, book limitBook, digest string) error {
	raw, err := os.ReadFile(packDir + "/levels.bin")
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		return errors.New("historical limits changed")
	}
	// Existing revisions including withdrawals take precedence.
	replaymetrics.Add(ctx, "supplement_queries", 1)
	rs, err := tx.QueryContext(ctx, `select distinct to_char(trade_date,'YYYY-MM-DD') from market_ingest.daily_revision where source='daoshare' and dataset='stk_limit' and visible_at<=now() and trade_date between $1 and $2`, q.Start, q.End)
	if err != nil {
		return err
	}
	defer rs.Close()
	skip := map[string]bool{}
	for rs.Next() {
		var d string
		if err = rs.Scan(&d); err != nil {
			return err
		}
		skip[d] = true
	}
	if err = rs.Err(); err != nil {
		return err
	}
	var eligible []string
	replaymetrics.Add(ctx, "supplement_queries", 1)
	if err = tx.QueryRowContext(ctx, `select array_agg(stock_code) from security where stock_code=any($1) and asset_type='STOCK' and ((exchange='SSE' and left(stock_code,1)='6') or (exchange='SZSE' and left(stock_code,1) in ('0','3')))`, pq.Array(q.Codes)).Scan(pq.Array(&eligible)); err != nil {
		return err
	}
	allowed := map[string]bool{}
	if retiredScope(ctx) != "" {
		b, err := replaydata.Retired(retiredScope(ctx))
		if err != nil {
			return err
		}
		for code := range b {
			allowed[code] = true
		}
	}
	for _, code := range eligible {
		allowed[code] = true
	}
	return mergePack(raw, book, skip, allowed, q.Start, q.End)
}

func mergePack(raw []byte, book limitBook, skip, allowed map[string]bool, start, end string) error {
	invalid := errors.New("invalid historical limit records")
	prev := ""
	if len(raw) == 0 {
		return invalid
	}
	for len(raw) > 0 {
		if len(raw) < recordSize {
			return invalid
		}
		day := string(raw[:10])
		t, e := time.Parse(time.DateOnly, day)
		n := int(binary.BigEndian.Uint32(raw[10:14]))
		raw = raw[recordSize:]
		if e != nil || day <= prev || n < 1 || n > len(raw)/recordSize {
			return invalid
		}
		prev = day
		data := raw[:n*recordSize]
		raw = raw[n*recordSize:]
		if day < start || day > end {
			continue
		}
		if d := book[day]; d != nil && d.partial {
			d.packed = data
			d.allowed = allowed
			continue
		}
		if skip[day] || book[day] != nil {
			continue
		}
		id, _ := strconv.ParseInt(t.Format("20060102"), 10, 64)
		book[day] = &dailyLimits{packed: data, revision: -id, allowed: allowed}
	}
	return nil
}
func (d *dailyLimits) pair(code string) [2]string {
	if d.warm != nil {
		return d.warm.pair(code)
	}
	if v, ok := d.levels[code]; ok || d.packed == nil {
		return v
	}
	if !d.allowed[code] {
		return [2]string{}
	}
	// The pool scan visits one security at a time, in ascending code
	// order. Each daily book belongs to this scan. Seek again on reverse access.
	off := d.cursor
	if off > 0 && string(d.packed[off-recordSize:off-recordSize+6]) >= code {
		off = recordSize * sort.Search(len(d.packed)/recordSize, func(i int) bool { return string(d.packed[i*recordSize:i*recordSize+6]) >= code })
	}
	for off < len(d.packed) && string(d.packed[off:off+6]) < code {
		off += recordSize
	}
	d.cursor = off
	if off == len(d.packed) || string(d.packed[off:off+6]) != code {
		return [2]string{}
	}
	key := func(b []byte) string {
		v := binary.BigEndian.Uint32(b)
		if v == 0 {
			return ""
		}
		var buf [15]byte
		copy(buf[:], "000000000000.00")
		for i := 14; v != 0; i-- {
			if i != 12 {
				buf[i] += byte(v % 10)
				v /= 10
			}
		}
		return strings.TrimRight(string(buf[:]), "0")
	}
	return [2]string{key(d.packed[off+6:]), key(d.packed[off+10:])}
}
