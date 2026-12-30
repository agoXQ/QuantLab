package marketingest

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/lib/pq"
)

// The ingest writer lock serializes queue workers. Published report periods are
// independent checkpoints, so a stopped symbol can safely resume.
func (s *Store) ReportQueue(ctx context.Context, start, end time.Time, lane string, limit int) ([]string, error) {
	_, err := s.db.ExecContext(ctx, `create table if not exists market_ingest.report_queue(lane text,symbol text,last_attempt timestamptz,failed boolean not null default false,primary key(lane,symbol))`)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `with symbols as (
 select distinct o.object_code symbol from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id
 where r.dataset='stock_basic' and r.source=$1 and not r.withdrawn and o.object_code ~ '^[0-9]{6}[.](SZ|SH|BJ)$'
 and coalesce(nullif(replace(o.payload->>'list_date','-',''),''),'00000000')<=to_char($3::date,'YYYYMMDD')
 and coalesce(nullif(replace(o.payload->>'delist_date','-',''),''),'99999999')>=to_char($2::date,'YYYYMMDD'))
 select symbol from symbols left join (select * from market_ingest.report_queue where lane=$4) q using(symbol) order by last_attempt nulls first,symbol limit $5`, s.source, start, end, lane, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var c string
		if e := rows.Scan(&c); e != nil {
			return nil, e
		}
		codes = append(codes, c)
	}
	return codes, rows.Err()
}
func (s *Store) ReportAttempt(ctx context.Context, lane, code string, failed bool) error {
	_, err := s.db.ExecContext(ctx, `insert into market_ingest.report_queue values($1,$2,clock_timestamp(),$3) on conflict(lane,symbol) do update set last_attempt=excluded.last_attempt,failed=excluded.failed`, lane, code, failed)
	return err
}

// A successful batch can predate expansion of the maintained index list.
func (s *Store) MissingIndexCodes(ctx context.Context, dataset string, start, end time.Time, codes []string) (map[string]bool, error) {
	rows, e := s.lock.QueryContext(ctx, `with latest as (select distinct on(trade_date) id,trade_date,withdrawn from market_ingest.daily_revision where source=$1 and dataset=$2 and trade_date between $3 and $4 order by trade_date,visible_at desc,id desc)
 select trade_date::text from latest left join market_ingest.daily_revision_row o on o.revision_id=latest.id and object_code=any($5) and not withdrawn and (payload->>'close')::numeric>0 and (payload->>'amount')::numeric>=0 group by trade_date having count(distinct object_code)<>cardinality($5::text[])`, s.source, dataset, start, end, pq.Array(codes))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if e = rows.Scan(&d); e != nil {
			return nil, e
		}
		out[d] = true
	}
	return out, rows.Err()
}

// The same writer session owns the catalogue and the member publication.
func (s *Store) VerifyBoardCounts(ctx context.Context, d time.Time, raw []map[string]any) error {
	counts := map[string]int{}
	seen := map[[2]string]bool{}
	for _, row := range raw {
		code, _ := row["ts_code"].(string)
		member, _ := row["con_code"].(string)
		key := [2]string{code, member}
		if code == "" || member == "" || seen[key] {
			return errors.New("tdx_member invalid or duplicate key")
		}
		seen[key] = true
		counts[code]++
	}
	rows, e := s.lock.QueryContext(ctx, `select object_code,(payload->>'idx_count')::int from market_ingest.daily_revision_row o join (select id,withdrawn from market_ingest.daily_revision where source=$1 and dataset='tdx_index' and trade_date=$2 order by visible_at desc,id desc limit 1) c on c.id=o.revision_id and not c.withdrawn`, s.source, d.Format(time.DateOnly))
	if e != nil {
		return e
	}
	defer rows.Close()
	total := 0
	for rows.Next() {
		var code string
		var expected int
		if e = rows.Scan(&code, &expected); e != nil {
			return e
		}
		if counts[code] != expected {
			return errors.New("tdx_member count mismatch")
		}
		delete(counts, code)
		total++
	}
	if e := rows.Err(); e != nil {
		return e
	}
	// tdx_member also contains index and unclassified codes outside tdx_index.
	// Retain them as raw observations only. DecodeBlockDay joins the published
	// catalogue and never invents a board or substitutes an index from this feed.
	if len(counts) > 0 {
		extra := 0
		for _, n := range counts {
			extra += n
		}
		log.Printf("dataset=tdx_member date=%s catalogue=%d unmatched_codes=%d unmatched_rows=%d", d.Format(time.DateOnly), total, len(counts), extra)
	}
	if total == 0 {
		return errors.New("tdx_index catalogue incomplete")
	}
	return nil
}
