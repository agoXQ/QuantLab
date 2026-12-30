package svc

import (
	"database/sql"
	"os"
	"strconv"
	"strings"
	"testing"

	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/lib/pq"
)

// Two necessary checkpoints on the original, unmodified archive. A rejection
// rules out continuous coverage. An admitted point never proves the interval.
func TestHistoricalAdmissionPanel(t *testing.T) {
	dsn := os.Getenv("QL_ARCHIVE_ADMISSION")
	if dsn == "" {
		t.Skip("requires the isolated market archive")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	id, err := ingest.LatestSnapshot(ctx, tx, "daoshare")
	if err != nil || id <= 0 {
		t.Fatal(err, id)
	}
	var codes pq.StringArray
	if err = tx.QueryRow("select array_agg(distinct code order by code) from bars").Scan(&codes); err != nil || len(codes) != 5520 {
		t.Fatal(err, len(codes))
	}
	expr := map[string]string{}
	for _, file := range []string{"phase_two", "phase_three"} {
		raw, e := os.ReadFile("../../testdata/" + file + ".txt")
		if e != nil {
			t.Fatal(e)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			name, rest, _ := strings.Cut(line, " ")
			_, body, _ := strings.Cut(rest, " ")
			expr[name] = body
		}
	}
	names := strings.Fields("ADVANCE ADVANCE_RATIO BLOCKSETNUM DECLINE DYBLOCK FGBKZSCODE FGBLOCK FGBLOCKNUM GNBKZSCODE GNBLOCK GNBLOCKNUM HORCALC HYBLOCK HYZSCODE INBLOCK INDEXA INDEXADV INDEX_CLOSE INDUSTRY_AVG INDUSTRY_RANK INSORT INSUM LEVEL1HYBLOCK LIMIT_UP_COUNT MAINZSHQ MOREHYBLOCK TOTALHQINFO ZSBLOCK ZSBLOCKNUM DIVFACTOR FINANCE GETNAMEOFCODE HYSJL HYSYL MAINBUSINESS NAMEINCLUDE NAMELIKE SPLIT SPLITBARS STKNAME")
	if len(names) != 40 {
		t.Fatal("incorrect scope")
	}
	for _, name := range names {
		if expr[name] == "" {
			t.Fatal(name)
		}
		for _, day := range []string{"2020-01-02", "2025-03-28"} {
			j := phaseJob(expr[name], "2026.06.18.135738", strconv.FormatInt(id, 10), day)
			j.Config.SettlementVersion = "cash_v1"
			j.Universe = codes
			_, why, e := PrepareSnapshot(ctx, tx, j, "none")
			if e != nil {
				t.Fatal(name, day, e)
			}
			if why == "" || j.Config.ReplayData != nil {
				t.Errorf("review archive change: %s %s %s", name, day, why)
			}
			t.Log("preflight", name, day, why)
		}
	}
}
