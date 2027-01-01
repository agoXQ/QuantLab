package svc

import (
	"bytes"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
)

type windowFixture struct {
	t   *testing.T
	db  *sql.DB
	s   *forward.Service
	now time.Time
	id  map[string]any
}

func (f *windowFixture) exec(q string) {
	f.t.Helper()
	if _, err := f.db.Exec(q); err != nil {
		f.t.Fatal(err)
	}
}
func (f *windowFixture) assert(q string) {
	f.t.Helper()
	var ok bool
	if err := f.db.QueryRow(q).Scan(&ok); err != nil || !ok {
		f.t.Fatalf("failed %s: %v", q, err)
	}
}
func (f *windowFixture) settle() {
	f.t.Helper()
	if err := f.s.Step(f.t.Context()); err != nil {
		var b sql.NullString
		f.db.QueryRow("select blocked from forward_accounts order by id limit 1").Scan(&b)
		f.t.Fatalf("expected settlement: %v (%s)", err, b.String)
	}
}
func windowAccount(t *testing.T, rule string, run func(*windowFixture)) {
	t.Helper()
	withExchange(t, rule, false, func(db *sql.DB, s *forward.Service) {
		f := &windowFixture{t: t, db: db, s: s, now: time.Date(2026, 12, 31, 10, 0, 0, 0, time.FixedZone("CN", 28800))}
		f.exec(`insert into market_ingest.session select 'daoshare',d::date,extract(isodow from d)<6 from generate_series(date '2027-01-01',date '2027-01-12',interval '1 day')d`)
		s.Now = func() time.Time { return f.now }
		p := map[string]any{"strategy_id": "1", "version_id": "2", "capital": "100000", "start_date": "2026-12-31"}
		v, err := s.Call(t.Context(), 7, "preview", "", p)
		if err != nil {
			t.Fatal("preview", err)
		}
		p["digest"] = v["digest"]
		f.id, err = s.Call(t.Context(), 7, "create", "window", p)
		if err != nil {
			t.Fatal("create", err)
		}
		f.now = f.now.Add(6 * time.Hour)
		run(f)
	}, false)
}

const ipoRows = `insert into security values('301698',null,'STOCK',null,null),('920316','','STOCK',null,null);
insert into market_ingest.daily_price select source,trade_date,dataset,c,open,high,low,close,pre_close,vol,amount from market_ingest.daily_price cross join unnest(array['301698.SZ','920316.BJ']) c where trade_date='2026-12-31' and ts_code='600001.SH';`
const ipoCatalog = `insert into market_ingest.daily_revision values(31513,'daoshare','stock_basic','2026-12-31','2026-12-31 20:50+08',false,'full');
insert into market_ingest.daily_revision_row select 31513,c,jsonb_build_object('exchange',v,'list_date','2026-12-31','list_status','L') from (values ('301698.SZ','SZSE'),('920316.BJ','BSE')) x(c,v);`
const gapRows = `insert into security values ('600002','SSE','STOCK',null,'2026-01-01'),('600003','SSE','STOCK',null,'2026-01-01');
insert into market_ingest.daily_price select source,trade_date,dataset,c,open,high,low,close,pre_close,vol,amount from market_ingest.daily_price cross join unnest(array['600002.SH','600003.SH']) c where ts_code='600001.SH' and trade_date >= '2026-12-25' and
 (c='600002.SH' and trade_date not in ('2026-12-29','2026-12-30') or c='600003.SH' and trade_date<'2026-12-31');`

func TestFiniteIPO(t *testing.T) {
	windowAccount(t, "C>MA(C,5)", func(f *windowFixture) {
		f.exec(ipoRows + ipoCatalog)
		f.settle()
		f.assert("select count(*)=2 from security where stock_code in ('301698','920316') and listing_date is null")
	})
}
func TestFiniteMissing(t *testing.T) {
	windowAccount(t, "MA(C,5)>1", func(f *windowFixture) {
		f.exec(gapRows)
		f.settle()
		f.assert("select count(*)=1 and min(payload->>'code')='600001' from forward_orders")
	})
}
func TestFiniteProtected(t *testing.T) {
	windowAccount(t, "MA(C,5)>1", func(f *windowFixture) {
		f.exec(gapRows + `update forward_accounts set checkpoint=jsonb_build_object('Port',jsonb_build_object('Cash',99000,'Positions',jsonb_build_object('600003',jsonb_build_object('quantity',100,'stock_code','600003'))))`)
		if err := f.s.Step(t.Context()); err == nil {
			t.Fatal("settled missing holding")
		}
		f.assert("select revision=0 and blocked is not null and blocked not like '%600002%' and not exists(select from forward_daily) from forward_accounts")
	})
}
func TestFiniteBatch(t *testing.T) {
	windowAccount(t, "FILTER(MA(C,3)>1,2) AND RANK(C)=1", func(f *windowFixture) {
		f.exec("delete from market_bar where stock_code='600130' and trade_date='2026-12-30'")
		f.settle()
		f.assert("select count(*)=1 and min(payload->>'code')='600001' from forward_orders")
	})
}
func TestFiniteLog(t *testing.T) {
	windowAccount(t, "MA(C,5)>1", func(f *windowFixture) {
		f.exec(gapRows)
		var out bytes.Buffer
		old := log.Writer()
		log.SetOutput(&out)
		defer log.SetOutput(old)
		err := f.s.Step(t.Context())
		t.Logf("logBytes=%d", out.Len())
		for _, part := range []string{"forward_window_check", "600002.SH", "600003.SH", "2026-12-29", "2026-12-30", "2026-12-31"} {
			if !strings.Contains(out.String(), part) {
				t.Errorf("missing diagnostic %s in %s", part, out.String())
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		m, e := f.s.Call(t.Context(), 7, "detail", "", f.id)
		if e != nil || m["blocked_reason"] != nil || m["stale"] != false || strings.Contains(fmt.Sprint(m), "600002") {
			t.Fatal(m, e)
		}
	})
}
func TestFiniteRetry(t *testing.T) {
	windowAccount(t, "MA(C,5)>1", func(f *windowFixture) {
		f.exec(ipoRows)
		if f.s.Step(t.Context()) == nil {
			t.Fatal("unverified IPO advanced")
		}
		f.exec(ipoCatalog + "update forward_accounts set lease_until=null")
		f.settle()
		f.s.Step(t.Context())
		f.assert("select revision=1 and blocked is null and (select count(*) from forward_daily)=1 from forward_accounts")
	})
}
func TestFiniteShared(t *testing.T) {
	windowAccount(t, "FILTER(MA(C,3)>1,2) AND RANK(C)=1", func(f *windowFixture) {
		f.exec("delete from market_bar where stock_code in ('600064','600065','600130') and trade_date='2026-12-30'")
		f.settle()
		f.assert("select count(*)=1 and min(payload->>'code')='600001' from forward_orders")
	})
}
