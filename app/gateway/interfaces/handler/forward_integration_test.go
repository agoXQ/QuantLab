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
	"time"

	st "github.com/agoXQ/QuantLab/app/strategy/pb"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/interfaces/forwardrpc"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
)

type contestUser struct{ user.UserServiceClient }

func (contestUser) GetUser(_ context.Context, in *user.GetUserRequest, _ ...grpc.CallOption) (*user.GetUserResponse, error) {
	return &user.GetUserResponse{User: &user.User{Id: in.UserId, Status: 1}}, nil
}

type versionSource struct{}

func (versionSource) Resolve(context.Context, int64, int64) (*strategysync.StrategySnapshot, error) {
	return &strategysync.StrategySnapshot{AuthorID: 71, StrategyID: 1, VersionID: 2, VersionNo: "V3", Title: "低估值趋势策略", FormulaText: "C>10", FormulaProfile: "tdx_daily_v1"}, nil
}

func TestForwardHTTP(t *testing.T) {
	dsn := os.Getenv("FORWARD_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated PostgreSQL required")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("expected local test DB")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	name := fmt.Sprintf("test_http_%d", time.Now().UnixNano())
	if _, e = db.Exec("create schema " + name); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("drop schema " + name + " cascade")
	query := u.Query()
	query.Set("search_path", name)
	u.RawQuery = query.Encode()
	pool, e := sql.Open("postgres", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	if _, e = pool.Exec(migrations.Forward); e != nil {
		t.Fatal(e)
	}
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_RPC_SECRET", "forward-only-test-012345678901234567890")
	s := &forward.Service{DB: pool, Resolver: versionSource{}, Days: func(_ context.Context, t time.Time) ([]time.Time, error) {
		return []time.Time{t, t.AddDate(0, 0, 1), t.AddDate(0, 0, 2)}, nil
	}}
	s.CalendarRange = func(_ context.Context, from, to time.Time) (map[string]bool, error) {
		days := map[string]bool{}
		for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
			days[d.Format(time.DateOnly)] = true
		}
		return days, nil
	}
	if _, e = pool.Exec("insert into forward_contest_admins values(71,true)"); e != nil {
		t.Fatal(e)
	}
	if e = s.Schedule(context.Background()); e != nil {
		t.Fatal(e)
	}
	l := bufconn.Listen(1 << 20)
	defer l.Close()
	rpc := grpc.NewServer()
	defer rpc.Stop()
	pb.RegisterForwardServiceServer(rpc, &forwardrpc.ForwardServer{Backend: s})
	go rpc.Serve(l)
	conn, e := grpc.NewClient("passthrough:///forward", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }))
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	client := pb.NewForwardServiceClient(conn)
	if _, e = client.List(context.Background(), &pb.ForwardRequest{Operation: "list", Body: []byte("{}")}); e == nil {
		t.Fatal("unsigned request")
	}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		id := int64(71)
		if c.GetHeader("X-Fixture-User") == "72" {
			id = 72
		}
		c.Set("gateway_caller_id", id)
	})
	h := NewHandler(&svc.ServiceContext{User: contestUser{}, Forward: client, Strategy: &livePicker{strategyViewClient{strategy: &st.Strategy{Id: 1, AuthorId: 71, Title: "低估值趋势策略"}}}})
	h.registerForward(r.Group("/api/v1"))
	h.registerStrategies(r.Group("/api/v1"))
	send := func(method, path string, p forward.M, other bool, want int) forward.M {
		t.Helper()
		b, _ := json.Marshal(p)
		req := httptest.NewRequest(method, "/api/v1/forward/"+path, strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "fixture")
		if other {
			req.Header.Set("X-Fixture-User", "72")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
		var v struct {
			Data    forward.M
			Code    int
			Message string
		}
		if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		if want >= 400 {
			return forward.M{"code": v.Code, "message": v.Message}
		}
		return v.Data
	}
	send("GET", "admin/seasons", nil, true, 403)
	send("POST", "admin/seasons", forward.M{}, true, 403)
	send("GET", "admin/seasons/request", nil, true, 403)
	if data := send("GET", "admin/seasons", nil, false, 200); len(data["items"].([]any)) != 2 {
		t.Fatal("missing monthly seasons", data)
	}
	p := forward.M{"strategy_id": "1", "version_id": "2", "capital": "100000", "start_date": time.Now().AddDate(0, 0, 5).Format(time.DateOnly)}
	for _, tc := range []struct {
		field, value string
		code         int
	}{{"capital", "0", 46002}, {"capital", "0.001", 46002}, {"capital", "1000000000000", 46002}, {"start_date", "1999-12-31", 46001}, {"version_id", "77", 46003}} {
		old := p[tc.field]
		p[tc.field] = tc.value
		if got := send("POST", "preview", p, false, 400); got["code"] != tc.code {
			t.Errorf("reason %s: %v", tc.field, got)
		}
		p[tc.field] = old
	}
	for _, v := range []string{"0.01", "999999999999.99"} {
		p["capital"] = v
		send("POST", "preview", p, false, 200)
	}
	p["capital"] = "100000"
	if got := send("POST", "preview", p, true, 404); got["code"] != 46011 {
		t.Fatal(got)
	}
	p["digest"] = send("POST", "preview", p, false, 200)["digest"]
	a := send("POST", "accounts", p, false, 201)
	path := "accounts/" + a["account_id"].(string)
	send("GET", path, nil, true, 404)
	send("GET", path+"/orders", nil, true, 404)
	send("POST", path+"/stop", nil, true, 404)
	if send("GET", path, nil, false, 200)["version_no"] != "V3" {
		t.Fatal(a)
	}
	if v := send("GET", "accounts?group=tracking", nil, false, 200); v["quota"] == nil {
		t.Error("missing usage")
	}
	if os.Getenv("FORWARD_BROWSER_TEST") == "" {
		send("POST", path+"/remove", nil, false, 409)
		send("POST", path+"/stop", nil, false, 200)
		send("POST", path+"/remove", nil, true, 404)
		send("POST", path+"/remove", nil, false, 200)
		send("GET", path, nil, false, 404)
		send("GET", "accounts?group=bad", nil, false, 400)
	}
	if script := os.Getenv("FORWARD_BROWSER_TEST"); script != "" {
		// Existing account + seven more, then two distinct contest entries reach the shared limit.
		for i := range 7 {
			if _, err := s.Call(context.Background(), 71, "create", fmt.Sprintf("seed-%d", i), p); err != nil {
				t.Fatal(err)
			}
		}
		web := httptest.NewServer(r)
		defer web.Close()
		cmd := exec.Command("node", "--test", script)
		cmd.Env = append(os.Environ(), "FORWARD_TEST_URL="+web.URL)
		out, e := cmd.CombinedOutput()
		t.Log(string(out))
		if e != nil {
			t.Fatal(e)
		}
		var ok bool
		if err := pool.QueryRow("select count(*)=2 and count(distinct season_id)=2 and count(*) filter(where withdrawn)=1 from forward_entries").Scan(&ok); err != nil || !ok {
			t.Fatal("expected independent entries including retained withdrawal", err)
		}
		if err := pool.QueryRow("select count(*)=1 from forward_season_audit").Scan(&ok); err != nil || !ok {
			t.Fatal("manual audit", err)
		}
	}
}

func (versionSource) ForwardAvailable(context.Context, int64) (bool, error) { return true, nil }

type livePicker struct{ strategyViewClient }

func (p *livePicker) ListStrategies(_ context.Context, q *st.ListStrategiesRequest, _ ...grpc.CallOption) (*st.ListStrategiesResponse, error) {
	return &st.ListStrategiesResponse{ForwardFiltered: q.ForwardOnly && q.ExcludeArchived && q.AuthorId == 71, Strategies: []*st.Strategy{p.strategy}}, nil
}
func (p *livePicker) ListVersions(_ context.Context, q *st.ListVersionsRequest, _ ...grpc.CallOption) (*st.ListVersionsResponse, error) {
	return &st.ListVersionsResponse{ForwardFiltered: q.ForwardOnly && q.StrategyId == 1, Versions: []*st.StrategyVersion{{Id: 2, StrategyId: 1, VersionNo: "V3", FormulaText: "C>10", FormulaProfile: "tdx_daily_v1"}}}, nil
}
