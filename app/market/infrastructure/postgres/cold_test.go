package postgres

import (
	"encoding/binary"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/lib/pq"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestColdPacking(t *testing.T) {
	if strings.Contains(packedCoverage, "concat(") {
		t.Fatal("per-row variadic conversions")
	}
}

func TestColdWide(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO security SELECT s,lpad(s::text,6,'0'),'2010-01-01',NULL FROM generate_series(1,1200) s;
 INSERT INTO trading_calendar SELECT '2020-01-01'::date+d,true FROM generate_series(0,241)d;
 INSERT INTO market_bar SELECT stock_code,trade_date,'day',10,12,8,10,1000,10000,NULL,'v' FROM security CROSS JOIN trading_calendar ORDER BY trade_date,stock_code;
 ANALYZE market_bar;`)
	var pool []string
	for i := 1; i <= 1200; i++ {
		pool = append(pool, fmt.Sprintf("%06d", i))
	}
	q := &pb.CoverageRequest{Codes: pool, Start: "2020-01-01", End: "2020-08-29", DataVersion: "v"}
	const prior = `coalesce(string_agg(concat(b.trade_date,'|',
 CASE WHEN (b.open_price>0) IS NOT TRUE THEN 'open'
 WHEN (b.close_price>0) IS NOT TRUE THEN 'close'
 WHEN (b.low_price>0) IS NOT TRUE THEN 'low'
 WHEN (b.high_price>=b.low_price) IS NOT TRUE THEN 'high'
 WHEN (b.volume>=0) IS NOT TRUE THEN 'volume'
 WHEN $5 AND (b.adj_factor>0) IS NOT TRUE THEN 'adj_factor'
 WHEN $6 AND b.amount IS NULL THEN 'amount' ELSE '' END,'|',
 CASE WHEN b.volume=0 THEN '1' ELSE '0' END,
 CASE WHEN b.amount IS NULL THEN '1' ELSE '0' END,
 b.open_price,',',b.high_price,',',b.low_price,',',b.close_price,',',b.volume,',',b.amount,',',b.adj_factor,')'),';'),'')`

	for _, which := range []bool{true, false, false, true} {
		sql := coverageByRange
		if which {
			sql = strings.Replace(sql, packedCoverage, prior, 1)
		}
		start := time.Now()
		var n int64
		err := db.QueryRow("select sum(length(data)) from ("+strings.Replace(sql, "coalesce(bars.data,'')", "coalesce(bars.data,'') as data", 1)+") x", pq.Array(pool), q.Start, q.End, q.DataVersion, false, false).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("prior=%t bytes=%d elapsed=%s", which, n, time.Since(start))
	}
	a, e := CheckResearchCoverageWithDetails(t.Context(), db, q)
	if e != nil || !a.Ready {
		t.Fatal(e, a)
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	b := &CoverageDetails{CoverageResult: &pb.CoverageResult{}}
	if e = scanLongCoverage(t.Context(), tx, q, b); e != nil || a.Fingerprint != b.Fingerprint {
		t.Fatal(e, a.Fingerprint, b.Fingerprint)
	}
}

func TestPackedCursor(t *testing.T) {
	d := &dailyLimits{packed: make([]byte, 3*recordSize), allowed: map[string]bool{}}
	for i, c := range []string{"000001", "000003", "600000"} {
		p := d.packed[i*recordSize:]
		copy(p, c)
		binary.BigEndian.PutUint32(p[6:], 1051)
		binary.BigEndian.PutUint32(p[10:], 917)
		d.allowed[c] = true
	}
	for _, c := range []string{"600000", "000001", "000002", "000003", "600000", "000003"} {
		if d.pair(c) != d.referencePair(c) {
			t.Fatal(c)
		}
	}
}
func BenchmarkLimits(b *testing.B) {
	d := &dailyLimits{packed: make([]byte, 5000*recordSize), allowed: map[string]bool{}}
	codes := make([]string, 5000)
	for i := range codes {
		c := fmt.Sprintf("%06d", i)
		codes[i] = c
		p := d.packed[i*recordSize:]
		copy(p, c)
		binary.BigEndian.PutUint32(p[6:], 1051)
		binary.BigEndian.PutUint32(p[10:], 917)
		d.allowed[c] = true
	}
	b.Run("original", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			d.referencePair(codes[i%5000])
		}
	})
	b.Run("cursor", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			d.pair(codes[i%5000])
		}
	})
}

func (d *dailyLimits) referencePair(code string) [2]string {
	if d.packed == nil {
		return d.levels[code]
	}
	if !d.allowed[code] {
		return [2]string{}
	}
	i := sort.Search(len(d.packed)/recordSize, func(i int) bool { return string(d.packed[i*recordSize:i*recordSize+6]) >= code })
	off := i * recordSize
	if off == len(d.packed) || string(d.packed[off:off+6]) != code {
		return [2]string{}
	}
	key := func(b []byte) string {
		v := binary.BigEndian.Uint32(b)
		return priceKey(strconv.Itoa(int(v/100)) + "." + strconv.Itoa(int(v%100 + 100))[1:])
	}
	return [2]string{key(d.packed[off+6:]), key(d.packed[off+10:])}
}
