// Command backtest-exclusions maintains the manual exclusion flag, never prices.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/exclusionseed"
	"github.com/lib/pq"
)

var list = []byte(exclusionseed.TSV())

const digest = exclusionseed.Digest

var symbol = regexp.MustCompile("^[0-9]{6}[.](SH|SZ|BJ)$")
var venues = map[string]string{"SH": "SSE", "SZ": "SZSE", "BJ": "BSE"}

func main() {
	dsn := os.Getenv("QL_EXCLUSION_DSN")
	if dsn == "" || !(len(os.Args) == 2 && os.Args[1] == "init" || len(os.Args) == 3 && (os.Args[1] == "release" || os.Args[1] == "mark")) {
		log.Fatal("set QL_EXCLUSION_DSN and specify init | release CODE.SZ | mark CODE.SZ")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var code string
	if len(os.Args) == 3 {
		code = os.Args[2]
	}
	result, e := run(ctx, db, os.Args[1], code, list)
	if e != nil {
		log.Fatal(e)
	}
	fmt.Println(result)
}

func run(ctx context.Context, db *sql.DB, action, code string, raw []byte) (string, error) {
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "set local lock_timeout='5s'"); e != nil {
		return "", e
	}
	var msg string
	switch action {
	case "init":
		msg, e = initialize(ctx, tx, raw)
	case "release", "mark":
		if !symbol.MatchString(code) {
			return "", errors.New("expected six digits and exchange suffix")
		}
		mark := action == "mark"
		var updated string
		e = tx.QueryRowContext(ctx, `update security set backtest_excluded=$1 where stock_code=$2 and exchange=$3 and market='CN' and asset_type='STOCK' and backtest_excluded<>$1 returning stock_code`, mark, code[:6], venues[code[7:]]).Scan(&updated)
		if errors.Is(e, sql.ErrNoRows) {
			return "", fmt.Errorf("%s: check identity and previous flag", code)
		}
		msg = fmt.Sprintf("%s backtest_excluded %t -> %t", code, !mark, mark)
	default:
		return "", errors.New("unknown operation")
	}
	if e != nil {
		return "", e
	}
	return msg, tx.Commit()
}

func initialize(ctx context.Context, tx *sql.Tx, raw []byte) (string, error) {
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		return "", errors.New("candidate checksum mismatch")
	}
	if _, e := tx.ExecContext(ctx, `create temporary table candidate(stock_code text primary key,exchange text not null) on commit drop`); e != nil {
		return "", e
	}
	var codes, exchanges []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
		cols := strings.Split(line, "\t")
		if len(cols) != 5 || !symbol.MatchString(cols[0]) {
			return "", errors.New("bad seed row")
		}
		expected := "missing_limit"
		if cols[0] == "600145.SH" {
			expected = "opening_out_of_range"
		}
		if cols[4] != expected {
			return "", fmt.Errorf("bad reason for %s", cols[0])
		}
		codes = append(codes, cols[0][:6])
		exchanges = append(exchanges, venues[cols[0][7:]])
	}
	if len(codes) != 260 {
		return "", errors.New("expected 260 securities")
	}
	if _, e := tx.ExecContext(ctx, "insert into candidate select * from unnest($1::text[],$2::text[])", pq.Array(codes), pq.Array(exchanges)); e != nil {
		return "", e
	}
	res, e := tx.ExecContext(ctx, "insert into backtest_exclusion_seed(batch,digest) values('opening-v1',$1) on conflict(batch) do nothing", digest)
	if e != nil {
		return "", e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return "", e
	}
	if n == 0 {
		var got string
		if e = tx.QueryRowContext(ctx, "select digest from backtest_exclusion_seed where batch='opening-v1'").Scan(&got); e != nil {
			return "", e
		}
		if got != digest {
			return "", errors.New("stored batch checksum mismatch")
		}
	}
	var conflicts, pending string
	e = tx.QueryRowContext(ctx, `with checked as materialized (
 select s.stock_code,s.backtest_excluded from security s join candidate c using(stock_code,exchange)
 where s.market='CN' and s.asset_type='STOCK' order by s.stock_code for update of s)
 select coalesce(string_agg(c.stock_code,',' order by c.stock_code) filter(where s.stock_code is null),''),
 coalesce(string_agg(c.stock_code,',' order by c.stock_code) filter(where not s.backtest_excluded),'')
 from candidate c left join checked s using(stock_code)`).Scan(&conflicts, &pending)
	if e != nil {
		return "", e
	}
	if conflicts != "" {
		return "", fmt.Errorf("missing or conflicting identities: %s", conflicts)
	}
	if n == 0 {
		return "already initialized, currently released: " + pending, nil
	}
	result, e := tx.ExecContext(ctx, `update security s set backtest_excluded=true from candidate c where s.stock_code=c.stock_code and not s.backtest_excluded`)
	if e != nil {
		return "", e
	}
	changed, e := result.RowsAffected()
	if e != nil {
		return "", e
	}
	var total int
	if e = tx.QueryRowContext(ctx, "select count(*) from security join candidate using(stock_code,exchange) where backtest_excluded").Scan(&total); e != nil {
		return "", e
	}
	if total != 260 {
		return "", fmt.Errorf("postcondition failed: %d", total)
	}
	return fmt.Sprintf("opening-v1 matched=260 changed=%d", changed), nil
}
