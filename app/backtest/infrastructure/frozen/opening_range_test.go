package frozen

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// The same MVCC view is used to compare the full historical query against
// the staged path. The first bucket is warm-up only, one bucket crosses the
// start and a single date has both a withdrawal and a future correction.
func TestClippedOpeningEvidence(t *testing.T) {
	db, tx := testView(t)
	execFixture(t, tx, `CREATE SCHEMA market_ingest;
 CREATE TABLE market_ingest.daily_revision(id bigint, trade_date date, source text,dataset text,visible_at timestamptz,withdrawn bool);
 CREATE TABLE market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 INSERT INTO security VALUES(1,'000001',null,null,'SZSE');
 INSERT INTO trading_calendar SELECT '2025-01-01'::date+i,true FROM generate_series(0,64)i;
 INSERT INTO daily_source SELECT '000001',trade_date,'day',10.000001,11,8,10,3,null,1,'tushare-daily-raw-v1' FROM trading_calendar ORDER BY trade_date DESC;
 INSERT INTO market_ingest.daily_revision SELECT trade_date-date '2024-12-31',trade_date,'daoshare','stk_limit',now()-interval '3 days',false FROM trading_calendar;
 INSERT INTO market_ingest.daily_revision_row SELECT id,'000001.SZ',jsonb_build_object('ts_code','000001.SZ','trade_date',to_char(trade_date,'YYYYMMDD'),'up_limit',10.000001,'down_limit',9)
 FROM market_ingest.daily_revision;
 INSERT INTO market_ingest.daily_revision_row SELECT * FROM market_ingest.daily_revision_row WHERE revision_id=62;
 INSERT INTO market_ingest.daily_revision VALUES(999,'2025-03-04','daoshare','stk_limit',now()-interval '1 hour',true),
 (1000,'2025-03-05','daoshare','stk_limit',now()+interval '2 days',true);`)
	for _, warm := range []int{29, 30, 31, 32, 60, 62} {
		t.Run(fmt.Sprint(warm), func(t *testing.T) {
			start := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, warm)
			q := &mp.CoverageRequest{Codes: []string{"000001"}, Start: start.Format(time.DateOnly), End: "2025-03-06", Warmup: int32(warm), DataVersion: "tushare-daily-raw-v1"}
			old, err := Prepare(replaymetrics.Without(t.Context(), "opening"), db, tx, q, true)
			if err != nil {
				t.Fatal(err)
			}
			defer old.Close()
			ctx, c := replaymetrics.Observe(t.Context())
			p, err := Prepare(ctx, db, tx, q, true)
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			o := p.Coverage.SessionsProof.Opening
			if !reflect.DeepEqual(old.Coverage, p.Coverage) || o == nil || o.Revisions["2025-03-04"] != 0 || o.Revisions["2025-03-05"] != 64 || o.Unknown != min(2, 63-warm) {
				t.Fatalf("evidence changed %+v", o)
			}
			m := c.Snapshot()
			if m["opening_rows"] != int64(65-warm) || m["opening_days"] != int64(65-warm) || m["opening_skipped"] != int64(warm/31) || m["opening_queries"] != int64(3-warm/31) {
				t.Fatalf("sent full range or warmup: %v", m)
			}
		})
	}
}
