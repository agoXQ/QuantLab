package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"time"
)

type cacheToken struct {
	key        string
	generation int64
}

// Only previews may reuse a proof. Source changes append one xid per transaction,
// visible in exactly the same snapshot as the corresponding rows.
func loadPreview(ctx context.Context, tx *sql.Tx, q *pb.CoverageRequest, strict bool) (cacheToken, *CoverageDetails) {
	var k cacheToken
	var installed bool
	if _, e := tx.ExecContext(ctx, "SAVEPOINT read_proof"); e != nil {
		return k, nil
	}
	defer tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT read_proof")
	if e := tx.QueryRowContext(ctx, "select to_regclass('research_years.proofs') is not null and not pg_is_in_recovery()").Scan(&installed); e != nil || !installed {
		return k, nil
	}
	var scope string
	var gen int64
	err := tx.QueryRowContext(ctx, `select json_build_array(current_user,current_schemas(true),current_setting('TimeZone'),current_setting('DateStyle'))::text,
 (select count(*) from research_years.changes)
 where not exists(select from market_ingest.daily_revision where source='daoshare' and dataset in ('trade_cal','stk_limit','suspend_d','stock_basic') and visible_at>now())
 and (select count(*) from pg_trigger where tgname='research_refresh' and tgenabled in ('O','A')
 and tgfoid='research_years.changed()'::regprocedure and tgrelid in ('security'::regclass,'market_bar'::regclass,'trading_calendar'::regclass,
 'market_ingest.daily_revision'::regclass,'market_ingest.daily_revision_row'::regclass,'bao_history_v1.observation'::regclass,'bao_history_v1.listings'::regclass,'bao_history_v1.hs300_pair'::regclass))=8`).Scan(&scope, &gen)
	if err != nil {
		return k, nil
	}
	if digest := historyDigest(ctx); digest != "" {
		scope += "/" + digest
	}
	if sha := seriesSHA(ctx); sha != "" {
		scope += "/timeline-v1/" + sha
	}
	k = cacheToken{fmt.Sprintf("%x", sha256.Sum256([]byte(previewKey("proof-venues/"+scope+sessionScope(ctx), q, strict)))), gen}
	var raw []byte
	if e := tx.QueryRowContext(ctx, "select body from research_years.proofs where k=$1 and generation=$2 and saved>now()-interval '24 hours'", k.key, gen).Scan(&raw); e != nil {
		return k, nil
	}
	var d cachedProof
	if json.Unmarshal(raw, &d) != nil || d.Result == nil || d.Result.Fingerprint == "" {
		return k, nil
	}
	return k, &CoverageDetails{CoverageResult: d.Result, SessionsProof: d.Proof, MissingCodes: d.Missing, TradableCodes: d.Tradable, Examples: d.Examples}
}
func (k cacheToken) save(ctx context.Context, db *sql.DB, d *CoverageDetails) {
	if k.key == "" || d.Fingerprint == "" {
		return
	}
	raw, e := json.Marshal(cachedProof{d.CoverageResult, d.SessionsProof, d.MissingCodes, d.TradableCodes, d.Examples})
	if e != nil || len(raw) > 4<<20 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	// Best effort only; bound space even for a large number of distinct pools.
	_, _ = db.ExecContext(ctx, `with prune as (delete from research_years.proofs where k in (select k from research_years.proofs order by saved desc offset 11) and k<>$1)
 insert into research_years.proofs(k,generation,body) values($1,$2,$3)
 on conflict(k) do update set generation=excluded.generation,body=excluded.body,saved=clock_timestamp()
 where research_years.proofs.generation<=excluded.generation`, k.key, k.generation, raw)
}
