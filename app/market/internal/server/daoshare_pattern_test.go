package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"net"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/pattern"
	store "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/patternstore"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc"
)

// Use a dedicated empty database only. CREATE SCHEMA refuses existing data.
func daoFixture(t *testing.T) *sql.DB {
	dsn := os.Getenv("PATTERN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable pattern_test database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	var name string
	if err = db.QueryRow("select current_database()").Scan(&name); err != nil || name != "pattern_test" {
		t.Fatal("use an empty pattern_test", err)
	}
	db.SetMaxOpenConns(1)
	execSQL(t, db, `begin;
create schema market_ingest;
create table market_ingest.batch(source text,dataset text,trade_date date,status text,row_count int,primary key(source,dataset,trade_date));
create table market_ingest.daily_revision(id bigint primary key,source text,dataset text,trade_date date,visible_at timestamptz,revision_scope text,withdrawn boolean,row_count int);
create index on market_ingest.daily_revision(source,dataset,trade_date,visible_at desc,id desc);
create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
create index on market_ingest.daily_revision_row(revision_id,object_code);
create table market_ingest.daily_price(source text,dataset text,trade_date date,ts_code text,open numeric,high numeric,low numeric,close numeric,vol numeric,primary key(source,dataset,trade_date,ts_code));
create index on market_ingest.daily_price(source,dataset,ts_code,trade_date desc);
create temp table market_sync_day(dataset text,trade_date date,bar_count int); create temp table market_bar(period text,data_version text,trade_date date); create temp table market_factor_day(trade_date date);
create temp table security(stock_code text primary key,stock_name text,exchange text,listing_date date,delisting_date date,market text,asset_type text);
insert into security select lpad(i::text,6,'0'),'Name','SZSE',null,null,'CN','STOCK' from generate_series(1,53)i;
insert into security values ('688017','Ref','SSE',null,null,'CN','STOCK');
insert into market_ingest.batch select 'daoshare','daily',date '2026-01-01'+i,case when i=80 then 'partial' else 'complete' end,54 from generate_series(0,80)i;
insert into market_ingest.daily_revision select i+1+v,'daoshare',case when v=0 then 'daily' else 'adj_factor' end,date '2026-01-01'+i,now(),'full',false,54 from generate_series(0,79)i cross join (values(0),(100))u(v);
insert into market_ingest.daily_price select 'daoshare','daily',trade_date,stock_code||case exchange when 'SSE' then '.SH' else '.SZ' end,10,12,8,11,10.25 from security cross join market_ingest.batch;
insert into market_ingest.daily_revision_row select id,ts_code,jsonb_build_object('adj_factor',case when trade_date<'2026-02-15' then 1 else 2 end) from market_ingest.daily_price join market_ingest.daily_revision using(trade_date) where id>100;
commit;`)
	t.Cleanup(func() { execSQL(t, db, "drop schema market_ingest cascade") })
	return db
}
func execSQL(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatal(err)
	}
}

type daoResult struct {
	Source, Revision     string
	Reference            window
	Items                []match
	Hits, Valid, Scanned int
	Excluded             map[string]int
}

func previewDao(t *testing.T, s *PatternServer, p *pb.PatternPreview) daoResult {
	t.Helper()
	r, e := s.Preview(context.Background(), p)
	if e != nil {
		t.Fatal(e)
	}
	var v daoResult
	if e = json.Unmarshal(r.Json, &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestDaoPreview(t *testing.T) {
	db := daoFixture(t)
	s := NewPatternServer(db)
	p := &pb.PatternPreview{StockCode: "688017"}
	v := previewDao(t, s, p)
	b := v.Reference.Bars
	if v.Source != "daoshare" || len(b) != 80 || b[79].Date != "2026-03-21" {
		t.Fatal(v.Source, len(b))
	}
	if b[0] != (pattern.Bar{Date: "2026-01-01", Open: 5, High: 6, Low: 4, Close: 5.5, Volume: 1025}) {
		t.Fatal(b[0])
	}
	p.End = "2026-02-14"
	if previewDao(t, s, p).Reference.Bars[0].Close != 11 {
		t.Fatal("future factor")
	}
	p.End = ""
	execSQL(t, db, "update market_ingest.batch set row_count=53 where trade_date='2026-03-21'")
	if _, err := s.Preview(context.Background(), p); err == nil {
		t.Fatal("incomplete accepted")
	}
	execSQL(t, db, "update market_ingest.batch set row_count=54;update market_ingest.daily_revision set withdrawn=true where id=180")
	if _, err := s.Preview(context.Background(), p); err == nil {
		t.Fatal("withdrawn accepted")
	}
}
func TestDaoScreen(t *testing.T) {
	db := daoFixture(t)
	s := NewPatternServer(db)
	p := &pb.PatternPreview{StockCode: "688017"}
	execSQL(t, db, `update market_ingest.daily_price set vol=0 where ts_code='000001.SZ' and trade_date='2026-03-21' or ts_code='000002.SZ' and trade_date='2026-03-01';
 delete from market_ingest.daily_revision_row where object_code='000003.SZ' and revision_id=179`)
	v := previewDao(t, s, p)
	b := v.Reference.Bars
	q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: b[50].Date, End: b[79].Date, Weights: pattern.Default, Universe: "all"}
	run := func() daoResult {
		t.Helper()
		r, e := s.Screen(context.Background(), q)
		if e != nil {
			t.Fatal(e)
		}
		var data daoResult
		if e = json.Unmarshal(r.Json, &data); e != nil {
			t.Fatal(e)
		}
		return data
	}
	a := run()
	if a.Valid != 51 || a.Excluded["factor"] != 1 || a.Excluded["suspended"] != 1 || a.Hits != 51 || len(a.Items) != 50 {
		t.Fatal(a.Valid, a.Excluded, a.Hits)
	}
	q.Universe = "watchlist"
	q.GuestCodes = []string{"000002", "000002", "688017"}
	if w := run(); w.Valid != 1 || w.Items[0].Code != "000002" || len(w.Items[0].Bars) != 30 {
		t.Fatal(w.Valid)
	}
	execSQL(t, db, `insert into market_ingest.daily_revision values(201,'daoshare','adj_factor','2026-03-21',now(),'partial',false,1);
 insert into market_ingest.daily_revision_row values(201,'688017.SH','{"adj_factor":4}')`)
	if _, err := s.Screen(context.Background(), q); err == nil {
		t.Fatal("stale reference")
	}
	if previewDao(t, s, p).Reference.Bars[0].Close != 2.75 {
		t.Fatal("correction ignored")
	}
}

func TestDaoPerformance(t *testing.T) {
	dsn := os.Getenv("PATTERN_PERF_DSN")
	if dsn == "" {
		t.Skip("isolated 160 day snapshot required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := NewPatternServer(db)
	p := &pb.PatternPreview{StockCode: "688017"}
	start := time.Now()
	v := previewDao(t, s, p)
	b := v.Reference.Bars
	t.Log("preview", time.Since(start), len(b))
	for _, n := range []int{30, 30, 60} {
		q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: b[len(b)-n].Date, End: b[len(b)-1].Date, Weights: pattern.Default, Universe: "all", MinScore: 85}
		start = time.Now()
		r, err := s.Screen(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		var a daoResult
		if e = json.Unmarshal(r.Json, &a); e != nil {
			t.Fatal(e)
		}
		t.Log("screen", n, time.Since(start), a.Scanned, a.Valid, a.Excluded, a.Hits)
		if a.Scanned < 5000 || a.Valid < 5000 {
			t.Fatal("coverage")
		}
		if n == 30 && time.Since(start) > 3*time.Second {
			t.Error("over 3s")
		}
	}
}

func TestDaoSameDayChange(t *testing.T) {
	db := daoFixture(t)
	s := NewPatternServer(db)
	p := &pb.PatternPreview{StockCode: "688017"}
	v := previewDao(t, s, p)
	q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: "2026-02-20", End: "2026-03-21", Weights: pattern.Default, Universe: "all"}
	run := func() daoResult {
		r, err := s.Screen(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		var data daoResult
		if err = json.Unmarshal(r.Json, &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	if run().Valid != 53 {
		t.Fatal("expected all")
	}
	execSQL(t, db, `insert into market_ingest.daily_revision values(300,'daoshare','adj_factor','2026-03-21',now(),'partial',true,1);
 insert into market_ingest.daily_revision_row values(300,'000010.SZ','{}')`)
	q.Revision = previewDao(t, s, p).Revision
	if run().Valid != 52 {
		t.Fatal("withdrawn candidate still cached")
	}
	execSQL(t, db, `insert into market_ingest.daily_revision values(301,'daoshare','daily','2026-03-21',now(),'partial',true,1);
 insert into market_ingest.daily_revision_row values(301,'000020.SZ','{}')`)
	if _, e := s.Preview(context.Background(), p); e == nil {
		t.Fatal("daily projection contradicts withdrawal")
	}
}

// TestPatternRPCFixture serves only a loopback, disposable benchmark instance.
func TestPatternRPCFixture(t *testing.T) {
	dsn := os.Getenv("PATTERN_RPC_FIXTURE_DSN")
	if dsn == "" {
		t.Skip("manual browser fixture")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	l, e := net.Listen("tcp", "127.0.0.1:56550")
	if e != nil {
		t.Fatal(e)
	}
	rpc := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, r any, info *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
		timeout := 2 * time.Second
		if info.FullMethod == "/market.PatternService/Screen" {
			timeout = 5 * time.Second
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return h(ctx, r)
	}))
	pb.RegisterPatternServiceServer(rpc, NewPatternServer(db))
	time.AfterFunc(12*time.Minute, rpc.Stop)
	if err := rpc.Serve(l); err != nil {
		t.Fatal(err)
	}
}

// Independent per-symbol SQL oracle for the full-image performance snapshot.
// PostgreSQL computes the four adjusted prices with decimal arithmetic.
func TestDaoPriceOracle(t *testing.T) {
	dsn := os.Getenv("PATTERN_PERF_DSN")
	if dsn == "" {
		t.Skip("requires full-image performance snapshot")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	snap := store.Snapshot{Tx: tx, FactorSource: "daoshare"}
	if e = snap.Ready(ctx); e != nil {
		t.Fatal(e)
	}
	stocks, e := snap.Read(ctx, snap.Date, 49, nil, "688017")
	if e != nil {
		t.Fatal(e)
	}
	byCode := map[string][]pattern.Bar{}
	for _, c := range stocks {
		bars := c.History()
		if len(bars) != 49 {
			continue
		}
		out, e := adjusted(ctx, bars)
		if e != nil {
			t.Fatal(e)
		}
		byCode[c.Code] = out
	}
	rows, e := tx.QueryContext(ctx, `
 WITH heads AS MATERIALIZED (SELECT DISTINCT ON(trade_date) trade_date,id FROM market_ingest.daily_revision
 WHERE source='daoshare' AND dataset='adj_factor' ORDER BY trade_date,visible_at DESC,id DESC),
 history AS (
 SELECT x.ts_code,p.trade_date,p.open,p.high,p.low,p.close,p.vol,(o.payload->>'adj_factor')::numeric f
 FROM market_ingest.daily_price x CROSS JOIN LATERAL
 (SELECT * FROM market_ingest.daily_price b WHERE b.ts_code=x.ts_code AND source='daoshare' AND dataset='daily' AND b.trade_date<=$1 AND b.vol>0 ORDER BY b.trade_date DESC LIMIT 49)p
 JOIN heads h ON h.trade_date=p.trade_date JOIN market_ingest.daily_revision_row o ON o.revision_id=h.id AND o.object_code=x.ts_code
 WHERE x.trade_date=$1 AND x.vol>0 AND x.source='daoshare' AND x.dataset='daily' AND x.ts_code<>'688017.SH'),
 windows AS (SELECT *,first_value(f) over(partition by ts_code order by trade_date desc) anchor,count(*) over(partition by ts_code) n FROM history)
 SELECT left(ts_code,6),trade_date::text,open*f/anchor,high*f/anchor,low*f/anchor,close*f/anchor,round(vol*100)
 FROM windows WHERE n=49 ORDER BY ts_code,trade_date`, snap.Date)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	total := 0
	counts := map[string]int{}
	for rows.Next() {
		var code string
		var b pattern.Bar
		if e = rows.Scan(&code, &b.Date, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume); e != nil {
			t.Fatal(e)
		}
		i := counts[code]
		if len(byCode[code]) <= i {
			t.Fatal("missing", code)
		}
		a := byCode[code][i]
		if a.Date != b.Date || a.Volume != b.Volume || max(math.Abs(a.Open-b.Open), math.Abs(a.High-b.High), math.Abs(a.Low-b.Low), math.Abs(a.Close-b.Close)) > 0.01 {
			t.Fatal(code, a, b)
		}
		counts[code]++
		total++
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	if total != len(byCode)*49 || len(counts) < 5000 {
		t.Fatal(total, len(byCode))
	}
	t.Log("oracle symbols", len(counts), "bars", total)
}

func TestDaoWindowBoundaries(t *testing.T) {
	db := daoFixture(t)
	s := NewPatternServer(db)
	p := &pb.PatternPreview{StockCode: "688017"}
	v := previewDao(t, s, p)
	bars := v.Reference.Bars
	for _, n := range []int{9, 10, 60, 61} {
		q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: bars[len(bars)-n].Date, End: bars[len(bars)-1].Date, Weights: pattern.Default, Universe: "all"}
		_, err := s.Screen(context.Background(), q)
		if (err == nil) != (n == 10 || n == 60) {
			t.Fatal(n, err)
		}
	}
	q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: bars[0].Date, End: bars[29].Date, Weights: pattern.Default, Universe: "all"}
	if _, err := s.Screen(context.Background(), q); err == nil {
		t.Fatal("no MA warmup")
	}
	q.Weights = pattern.Weights{"shape": 1}
	if _, err := s.Screen(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	execSQL(t, db, "delete from market_ingest.daily_revision_row where object_code='688017.SH' and revision_id=179")
	if _, err := s.Preview(context.Background(), p); err == nil {
		t.Fatal("stitched across factor gap")
	}
}
func TestDaoParallel(t *testing.T) {
	dsn := os.Getenv("PATTERN_PERF_DSN")
	if dsn == "" {
		t.Skip("requires isolated snapshot")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := NewPatternServer(db)
	p := &pb.PatternPreview{StockCode: "688017"}
	v := previewDao(t, s, p)
	b := v.Reference.Bars
	q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: b[60].Date, End: b[119].Date, Weights: pattern.Default, Universe: "all", MinScore: 85}
	start := time.Now()
	type response struct {
		data *pb.PatternResult
		err  error
	}
	ch := make(chan response, 2)
	for i := 0; i < 2; i++ {
		go func() { r, err := s.Screen(context.Background(), q); ch <- response{r, err} }()
	}
	a, c := <-ch, <-ch
	if a.err != nil || c.err != nil || !bytes.Equal(a.data.Json, c.data.Json) {
		t.Fatal("concurrent mismatch", a.err, c.err)
	}
	t.Log("two simultaneous 60-bar requests", time.Since(start))
}
