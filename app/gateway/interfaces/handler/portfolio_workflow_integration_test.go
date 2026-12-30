//go:build integration

package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	pf "github.com/agoXQ/QuantLab/app/portfolio/pb"
	plans "github.com/agoXQ/QuantLab/app/portfolio/testsupport"
	pg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	st "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/app/strategy/testsupport"
	"github.com/agoXQ/QuantLab/app/user/interfaces/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// QL_RESEARCH_TEST_DSN must point to an isolated local database. Optionally
// set QL_PORTFOLIO_FE and QUANTLAB_BROWSER_URL to exercise the built-in picker.
func TestPortfolioWorkflow(t *testing.T) {
	raw := os.Getenv("QL_RESEARCH_TEST_DSN")
	if raw == "" {
		t.Skip("isolated database required")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(raw)
	must(err)
	if u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" {
		t.Fatal("expected loopback PostgreSQL URL")
	}
	admin, err := sql.Open("postgres", raw)
	must(err)
	defer admin.Close()
	schema := "portfolio_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	must(err)
	defer admin.Exec("DROP SCHEMA " + schema + " CASCADE")
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	must(err)
	defer db.Close()
	must(pg.EnsureSchema(t.Context(), db))
	sqlFile, err := os.ReadFile("../../../portfolio/internal/svc/schema.sql")
	must(err)
	_, err = db.Exec(string(sqlFile))
	must(err)
	// Private A (ID 1), own public B (ID 102), C on page two (ID 2).
	_, err = db.Exec(`INSERT INTO strategy(id,author_id,title,status,visibility,current_version_id)
 SELECT i,CASE WHEN i IN (1,102) THEN 71 ELSE 72 END,
 CASE i WHEN 1 THEN '私有A' WHEN 102 THEN '公开B' WHEN 2 THEN '公开C' ELSE '策略'||i END,
 CASE WHEN i=1 THEN 'DRAFT' ELSE 'PUBLISHED' END,
 CASE WHEN i=1 THEN 'PRIVATE' ELSE 'PUBLIC' END,i+100 FROM generate_series(1,102) i;
 INSERT INTO strategy_version(id,strategy_id,version_no,formula_text)
 SELECT id+100,id,CASE id WHEN 2 THEN '2' ELSE '1' END,'CLOSE>1' FROM strategy;
 INSERT INTO strategy_version(id,strategy_id,version_no,formula_text) VALUES(301,1,'2','CLOSE>2');`)
	must(err)
	l := bufconn.Listen(1 << 20)
	g := grpc.NewServer(grpc.UnaryInterceptor(middleware.GRPCAuth(nil)))
	st.RegisterStrategyServiceServer(g, testsupport.Strategies(db))
	pf.RegisterPortfolioServiceServer(g, plans.Portfolios(db, pg.NewStrategyRepository(db).Available))
	go g.Serve(l)
	defer g.Stop()
	conn, err := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }))
	must(err)
	defer conn.Close()
	h := NewHandler(&svc.ServiceContext{Strategy: st.NewStrategyServiceClient(conn), Portfolio: pf.NewPortfolioServiceClient(conn)})
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(71)) })
	h.registerPortfolios(r.Group("/api/v1"))
	call := func(method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: got %d, want %d: %.300s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	call("GET", "research/assets?scope=mine&kind=strategy&cursor=", "", 400)
	page := call("GET", "research/assets?scope=square&kind=strategy&limit=100&cursor=100", "", 200)
	if !strings.Contains(page, "公开C") {
		t.Fatal(page)
	}
	if root := os.Getenv("QL_PORTFOLIO_FE"); root != "" {
		s := httptest.NewServer(r)
		defer s.Close()
		cmd := exec.CommandContext(t.Context(), "node", "scripts/portfolio-gateway.browser.mjs")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "QL_PICKER_GATEWAY="+s.URL)
		b, err := cmd.CombinedOutput()
		t.Log(string(b))
		must(err)
	}
	const prefix = `{"name":"均衡组合","request_id":"save-1","rebalance":"monthly","drawdown_units":100000,"members":`
	const plan = prefix + `[{"strategy_id":1,"version_id":101,"weight_units":500000},{"strategy_id":2,"version_id":102,"weight_units":500000}]}`
	save := func(body string, code int) string { return call("POST", "portfolios/versions", body, code) }
	for _, invalid := range []string{
		"[]",
		`[{"strategy_id":1,"version_id":101,"weight_units":1000000}]`,
		`[{"strategy_id":1,"version_id":101,"weight_units":500000},{"strategy_id":1,"version_id":301,"weight_units":500000}]`,
	} {
		save(prefix+invalid+"}", 400)
	}
	for _, weight := range []string{"-1", "0", "490000", "510000"} {
		save(strings.Replace(plan, "500000", weight, 1), 400)
	}
	_, err = db.Exec("UPDATE strategy SET visibility='PRIVATE' WHERE id=2")
	must(err)
	msg := save(plan, 400)
	if !strings.Contains(msg, "第 2 个成员") || !strings.Contains(msg, "重新选择") {
		t.Errorf("missing member position in %s", msg)
	}
	_, err = db.Exec("UPDATE strategy SET visibility='PUBLIC' WHERE id=2")
	must(err)
	var n int
	must(db.QueryRow("SELECT count(*) FROM portfolio_version").Scan(&n))
	if n != 0 {
		t.Fatal("invalid plan saved")
	}
	var out struct{ Data pf.VersionPlan }
	must(json.Unmarshal([]byte(save(plan, 200)), &out))
	save(plan, 200)
	save(strings.Replace(plan, "均衡组合", "其他组合", 1), 409)
	v := out.Data.PortfolioId
	var private bool
	must(db.QueryRow("SELECT owner_id=71 AND status=$1 AND visibility=$2 AND current_version=0 AND draft_version=1 FROM portfolio WHERE id=$3", common.Status_DRAFT, common.Visibility_PRIVATE, v).Scan(&private))
	if !private {
		t.Fatal("expected one private draft, no published version")
	}
	must(db.QueryRow("SELECT count(*) FROM portfolio_version WHERE portfolio_id=$1", v).Scan(&n))
	if n != 1 || out.Data.Version != 1 {
		t.Fatal("duplicate save")
	}
	var read struct{ Data pf.VersionPlan }
	must(json.Unmarshal([]byte(call("GET", fmt.Sprintf("portfolios/%d/versions/1", v), "", 200)), &read))
	x := &read.Data
	if x.Name != "均衡组合" || x.DrawdownUnits != 100000 || x.Rebalance != "monthly" || len(x.Members) != 2 ||
		x.Members[0].StrategyId != 1 || x.Members[0].VersionId != 101 || x.Members[0].WeightUnits != 500000 ||
		x.Members[1].StrategyId != 2 || x.Members[1].VersionId != 102 || x.Members[1].WeightUnits != 500000 {
		t.Fatal(x)
	}

	// The same check runs before publishing. A private member cannot be exposed in a public plan.
	_, err = db.Exec("UPDATE portfolio SET visibility=$1 WHERE id=$2", common.Visibility_PUBLIC, v)
	must(err)
	msg = call("POST", fmt.Sprintf("portfolios/%d/publish?version=1", v), "", 400)
	if !strings.Contains(msg, "第 1 个成员") {
		t.Fatal(msg)
	}
	var published int
	must(db.QueryRow("SELECT current_version FROM portfolio WHERE id=$1", v).Scan(&published))
	if published != 0 {
		t.Fatalf("rejected publication changed current version to %d", published)
	}
}
