//go:build integration

package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	_ "github.com/lib/pq"
)

func TestEvidenceProbeWiring(t *testing.T) {
	script, err := os.ReadFile("../../../mcp/test-postgres.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "MCP_PLAN_PROBE") || !strings.Contains(string(script), "TestEvidencePlans") {
		t.Fatal("isolated database runner has no opt-in evidence plan comparison")
	}
}

// Frozen window query from 4ed9c11. Both variants share the production projection.
func windowQuery(projection string) string {
	return `WITH evidence AS (` + projection + `), bounded AS (
 SELECT * FROM evidence WHERE day BETWEEN $2 AND $3 AND ($4='' OR symbol=$4)
 AND (day,k)>($5::date,$6::bigint) AND (day,k)<=($7::date,$8::bigint))
 SELECT day,k,symbol,body,first_value(day) OVER w,first_value(k) OVER w FROM bounded
 WINDOW w AS (ORDER BY day DESC,k DESC)
 ORDER BY day,k LIMIT $9`
}

type planNode struct {
	Kind      string `json:"Node Type"`
	Direction string `json:"Scan Direction"`
	Index     string `json:"Index Name"`
	Rows      int    `json:"Actual Rows"`
	Loops     int    `json:"Actual Loops"`
	Hits      int    `json:"Shared Hit Blocks"`
	Reads     int    `json:"Shared Read Blocks"`
	Temp      int    `json:"Temp Written Blocks"`
	WAL       int64  `json:"WAL Bytes"`
	Sort      string `json:"Sort Method"`
	Plans     []planNode
}

func (n planNode) scanRows(index, direction string) int {
	rows := 0
	if n.Index == index && n.Direction == direction {
		rows = n.Rows * n.Loops
	}
	for _, child := range n.Plans {
		rows += child.scanRows(index, direction)
	}
	return rows
}

func (n planNode) summary() string {
	s := fmt.Sprintf("%s[%d×%d]", n.Kind, n.Rows, n.Loops)
	if n.Index != "" {
		s += ":" + n.Index + "/" + n.Direction
	}
	if n.Sort != "" {
		s += ":" + n.Sort
	}
	for _, p := range n.Plans {
		s += " " + p.summary()
	}
	return s
}

type measuredPlan struct {
	Plan planNode
	MS   float64 `json:"Execution Time"`
}

func explain(t *testing.T, tx *sql.Tx, query string, args ...any) measuredPlan {
	t.Helper()
	var data []byte
	if e := tx.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE, BUFFERS, WAL, TIMING OFF, FORMAT JSON) "+query, args...).Scan(&data); e != nil {
		t.Fatal(e)
	}
	var plans []measuredPlan
	if e := json.Unmarshal(data, &plans); e != nil || len(plans) != 1 {
		t.Fatal("invalid EXPLAIN result", e)
	}
	return plans[0]
}
func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return (s[(len(s)-1)/2] + s[len(s)/2]) / 2
}

func TestEvidencePlans(t *testing.T) {
	if os.Getenv("MCP_PLAN_PROBE") != "1" || os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("run MCP_PLAN_PROBE=1 sh app/mcp/test-postgres.sh")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	initial, e := os.ReadFile("../../migrations/0001_init.sql")
	if e != nil {
		t.Fatal(e)
	}
	// Both query plans read the current order projection. Keep the control arm
	// free of evidence indexes while giving both arms the same settlement column.
	cash, e := os.ReadFile("../../migrations/0007_cash.sql")
	if e != nil {
		t.Fatal(e)
	}
	var writes [2][2][]float64
	var wal [2][2][]float64
	// Alternate trial order. Each arm gets new relations and identical row IDs.
	for round := 0; round < 6; round++ {
		for arm := 0; arm < 2; arm++ {
			idx := (round + arm) % 2
			func() {
				tx, e := db.BeginTx(t.Context(), nil)
				if e != nil {
					t.Fatal(e)
				}
				defer tx.Rollback()
				exec := func(q string) {
					t.Helper()
					if _, err := tx.ExecContext(t.Context(), q); err != nil {
						t.Fatal(err)
					}
				}
				exec("CREATE SCHEMA evidence_probe; SET LOCAL search_path=evidence_probe")
				exec(string(initial))
				exec(string(cash))
				if idx == 1 {
					exec(migrations.Schema())
				}
				exec(`INSERT INTO backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status)
    VALUES (913,'CLOSE > 1','{000001}',100000,'2024-04-01','2024-04-12','COMPLETED')`)
				for k, q := range []string{
					`INSERT INTO backtest_order(job_id,stock_code,side,quantity,status,submitted_at)
      SELECT 1,'900002','BUY',100,'FILLED','2024-04-03 01:00Z' FROM generate_series(1,100000)`,
					`INSERT INTO backtest_trade(job_id,order_id,stock_code,side,quantity,price,trade_time)
      SELECT 1,i,'900002','BUY',100,10,'2024-04-03 01:00Z' FROM generate_series(1,100000) i`,
				} {
					m := explain(t, tx, q)
					writes[idx][k] = append(writes[idx][k], m.MS)
					wal[idx][k] = append(wal[idx][k], float64(m.Plan.WAL))
				}
				if round != 0 {
					return
				}
				exec("ANALYZE backtest_order; ANALYZE backtest_trade")
				for _, kind := range []string{"orders", "trades"} {
					t.Run(kind, func(t *testing.T) {
						comparePlans(t, tx, kind, idx)
					})
				}
				if idx == 1 {
					var a, b int64
					if e = tx.QueryRow("SELECT pg_relation_size('idx_order_evidence'),pg_relation_size('idx_trade_evidence')").Scan(&a, &b); e != nil {
						t.Fatal(e)
					}
					t.Logf("extra index bytes orders=%d trades=%d", a, b)
				}
			}()
		}
	}
	for k, name := range []string{"orders", "trades"} {
		a, b := median(writes[0][k]), median(writes[1][k])
		t.Logf("%s WAL median bytes %.0f -> %.0f", name, median(wal[0][k]), median(wal[1][k]))
		t.Logf("%s write medians ms %.3f -> %.3f (%+.1f%%), raw %v vs %v", name, a, b, 100*(b/a-1), writes[0][k], writes[1][k])
	}
}

func comparePlans(t *testing.T, tx *sql.Tx, kind string, idx int) {
	sqls := []string{windowQuery(projections[kind]), evidenceQuery(projections[kind])}
	args := []any{1, "2024-04-01", "2024-04-12", "", "0001-01-01", 0, "9999-12-31", int64(1<<63 - 1), 21}
	// Compare the entire payload including watermark, then repeat with a deep cursor.
	for _, after := range []int{0, 99980} {
		in := slices.Clone(args)
		if after > 0 {
			in[4], in[5] = "2024-04-03", after
		}
		var first string
		for i, q := range sqls {
			var data string
			if err := tx.QueryRow("SELECT jsonb_agg(to_jsonb(x))::text FROM ("+q+") x(d,k,s,b,ld,lk)", in...).Scan(&data); err != nil {
				t.Fatal(err)
			}
			if i == 1 && data != first {
				t.Fatal("different pages or watermark", kind, idx, after)
			}
			first = data
		}
	}
	var times [2][]float64
	var plans [2]planNode
	for run := 0; run < 6; run++ {
		for arm := range sqls {
			i := (arm + run) % 2
			m := explain(t, tx, sqls[i], args...)
			if idx == 1 && i == 1 {
				index := "idx_" + strings.TrimSuffix(kind, "s") + "_evidence"
				if m.Plan.scanRows(index, "Forward") != 21 || m.Plan.scanRows(index, "Backward") != 1 || m.Plan.Temp != 0 {
					t.Fatalf("expected bounded scans on %s, got %s", index, m.Plan.summary())
				}
			}
			if m.Plan.Rows != 21 {
				t.Fatal("wrong page size", m.Plan.Rows)
			}
			if run > 0 {
				times[i] = append(times[i], m.MS)
			}
			plans[i] = m.Plan
		}
	}
	for i, p := range plans {
		t.Logf("%s index=%d rewrite=%d median=%.3fms buffers=%d temp=%d %s", kind, idx, i, median(times[i]), p.Hits+p.Reads, p.Temp, p.summary())
	}
}
