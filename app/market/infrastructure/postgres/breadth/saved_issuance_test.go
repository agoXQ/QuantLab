package breadth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
)

const issuanceDay = "2026-12-11"

// The ledger is a dated offline review, never a permanent exception list.
// Resolve it against the exact archived notes without opening any URLs.
func savedProofs(t *testing.T, day string, raw []domain.Listing) map[string]string {
	t.Helper()
	base := filepath.Dir(filepath.Dir(os.Getenv("BREADTH_SAVED_CASES")))
	notes, e := os.ReadFile(filepath.Join(base, "source-validation.md"))
	check(t, e)
	if fmt.Sprintf("%x", sha256.Sum256(notes)) != "79210b4caa566b079a1517a1900ad6614b9fd9085575dea4d61f8aa3c395fe30" {
		t.Fatal("source review changed")
	}
	lines := strings.Split(string(notes), "\n")
	file, e := os.Open(filepath.Join(base, "issuance-v8.csv"))
	check(t, e)
	defer file.Close()
	records, e := csv.NewReader(file).ReadAll()
	check(t, e)
	if len(records) != 4 || strings.Join(records[0], ",") != "day,code,name,source_ref,observation" {
		t.Fatal("unexpected issuance ledger")
	}
	byCode := map[string]domain.Listing{}
	for _, s := range raw {
		byCode[s.Code] = s
	}
	out := map[string]string{}
	for _, r := range records[1:] {
		if r[0] != issuanceDay {
			t.Fatal("review is only for December 11")
		}
		if r[0] != day {
			continue
		}
		code, name, ref, observation := r[1], r[2], r[3], r[4]
		stock, found := byCode[code]
		if !found || stock.Name != name || stock.From != "" || out[code] != "" {
			t.Fatal("unmatched or repeated issuance record", code)
		}
		source, line, ok := strings.Cut(ref, "#L")
		n, err := strconv.Atoi(line)
		if !ok || source != "source-validation.md" || err != nil || n < 1 || n > len(lines) || !strings.HasPrefix(lines[n-1], "|"+code+"|"+observation+"|") || !strings.Contains(lines[n-1], name) {
			t.Fatal("review reference mismatch", code)
		}
		out[code] = ref
	}
	return out
}

func stageSavedProofs(t *testing.T, tx *sql.Tx, proofs map[string]string) {
	t.Helper()
	for code, ref := range proofs {
		_, e := tx.Exec("insert into breadth.issuance_evidence(day,code,source_ref) values($1,$2,$3)", issuanceDay, code, ref)
		check(t, e)
	}
}

func TestSavedIssuance(t *testing.T) {
	refs, h := savedRosters(t)
	raw := h["20261211"]
	proof := savedProofs(t, issuanceDay, raw)
	got, e := domain.ReconcileWithIssuance(issuanceDay, raw, refs, proof)
	if e != nil || len(got) != 10 {
		t.Fatalf("expected 10 active records, got %d: %v", len(got), e)
	}
	active := map[string]domain.Listing{}
	for _, stock := range got {
		active[stock.Code] = stock
	}
	if len(raw) != 14 || len(active) != 10 || len(proof) != 3 || active["920113.BJ"].From != issuanceDay || active["688496.SH"].Code != "" {
		t.Fatal("incorrect boundaries", active)
	}
	for _, r := range raw {
		row, ok := active[r.Code]
		if r.Code == "688496.SH" || proof[r.Code] != "" {
			continue
		}
		if !ok || row.Name != r.Name {
			t.Fatal("wrong retained code or name", r.Code)
		}
	}
	for _, code := range []string{"301639.SZ", "688815.SH", "920097.BJ"} {
		if proof[code] == "" || active[code].Code != "" {
			t.Fatal("incorrect exclusion", code)
		}
		partial := maps.Clone(proof)
		delete(partial, code)
		if result, err := domain.ReconcileWithIssuance(issuanceDay, raw, refs, partial); !errors.Is(err, domain.ErrEvidence) || result != nil || !strings.Contains(err.Error(), code) {
			t.Fatal("unproven exclusion", code, err)
		}
	}
	if len(savedProofs(t, "2026-09-11", h["20260911"])) != 0 {
		t.Fatal("cross-day evidence")
	}
	first := maps.Clone(proof)
	first["920113.BJ"] = "incorrect"
	if _, err := domain.ReconcileWithIssuance(issuanceDay, raw, refs, first); !errors.Is(err, domain.ErrEvidence) {
		t.Fatal("excluded new listing")
	}
	t.Log("14 saved rows, 3 issuance exclusions, 1 delisting, 10 active including 920113.BJ")
}

func TestSavedIssuanceDB(t *testing.T) {
	refs, h := savedRosters(t)
	raw := h["20261211"]
	proof := savedProofs(t, issuanceDay, raw)
	db := fixture(t)
	ctx := context.Background()
	_, e := db.Exec(dailySchema)
	check(t, e)
	tx, e := db.BeginTx(ctx, nil)
	check(t, e)
	defer tx.Rollback()
	exec := func(q string, args ...any) { t.Helper(); _, err := tx.ExecContext(ctx, q, args...); check(t, err) }
	// Synthetic batch flags exercise the database guard, not actual market coverage.
	exec("insert into market_ingest.batch(source,dataset,trade_date,status,row_count) values('daoshare','daily',$1,'complete',0),('daoshare','suspend_d',$1,'complete',0)", issuanceDay)
	stageSavedProofs(t, tx, proof)
	read := func() (map[string]map[string]string, error) {
		return issuanceEvidence(ctx, tx, "2026-12-10", "2026-12-12")
	}
	p, e := read()
	check(t, e)
	if len(p) != 1 || len(p[issuanceDay]) != 3 || !maps.Equal(p[issuanceDay], proof) {
		t.Fatal("three dated references required", p)
	}
	x, e := domain.ReconcileWithIssuance(issuanceDay, raw, refs, p[issuanceDay])
	check(t, e)
	if len(x) != 10 {
		t.Fatal("wrong subset", len(x))
	}
	reject := func() {
		t.Helper()
		if _, err := read(); !errors.Is(err, domain.ErrEvidence) {
			t.Fatal("contradiction accepted", err)
		}
	}
	for code := range proof {
		exec("savepoint contradiction")
		exec("insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close) values('daoshare','daily',$1,$2,10)", issuanceDay, code)
		reject()
		exec("rollback to contradiction")
		exec("insert into market_ingest.stock_suspension values('daoshare',$1,$2,'S','')", issuanceDay, code)
		reject()
		exec("rollback to contradiction")
		exec("delete from breadth.issuance_evidence where day=$1 and code=$2", issuanceDay, code)
		partial, err := read()
		check(t, err)
		if issuanceHash(partial[issuanceDay]) == issuanceHash(proof) {
			t.Fatal("revocation not detected")
		}
		if _, err = domain.ReconcileWithIssuance(issuanceDay, raw, refs, partial[issuanceDay]); !errors.Is(err, domain.ErrEvidence) {
			t.Fatal("revocation ignored")
		}
		exec("rollback to contradiction")
		exec("release savepoint contradiction")
	}
	exec("update market_ingest.batch set status='failed' where dataset='suspend_d' and trade_date=$1", issuanceDay)
	reject()
	check(t, tx.Rollback())
	var remaining int
	check(t, db.QueryRow("select count(*) from breadth.issuance_evidence where day=$1", issuanceDay).Scan(&remaining))
	if remaining != 0 {
		t.Fatal("fixture leaked")
	}
}
