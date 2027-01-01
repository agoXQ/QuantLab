package handler

import (
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/community/application/community"
	"github.com/agoXQ/QuantLab/app/community/infrastructure/repository/postgres"
	co "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/community/testfixture"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	market "github.com/agoXQ/QuantLab/app/market/testfixture"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func boardGateway(t *testing.T) (http.Handler, []string) {
	dsn := os.Getenv("BOARDS_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated boards_test database")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Path != "/boards_test" || u.Hostname() != "127.0.0.1" {
		t.Fatal("requires dedicated empty loopback boards_test")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE SCHEMA market_research;CREATE SCHEMA market_ingest;
 CREATE TABLE public.security(stock_code text PRIMARY KEY,stock_name text,asset_type text);
 CREATE TABLE market_ingest.security_reference(source text,dataset text,ts_code text,name text,list_status text,list_date date);
 CREATE TABLE market_research.stock_prediction_vote(stock_code text,vote_date date,user_id bigint,direction text,PRIMARY KEY(stock_code,vote_date,user_id));
 INSERT INTO public.security VALUES('300525','博思软件','STOCK'),('002065','东华软件','STOCK');
 INSERT INTO market_research.stock_prediction_vote VALUES('300525',(now() at time zone 'Asia/Shanghai')::date-1,1,'down')`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, e := db.Exec("DROP TABLE public.security,market_ingest.security_reference,market_research.stock_prediction_vote;DROP SCHEMA market_research,market_ingest"); e != nil {
			t.Error(e)
		}
	})
	repo := postgres.NewRepository(testfixture.ReactionDB(t))
	service := app.NewService(app.Dependencies{Contents: repo, Comments: repo, Reactions: repo})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	co.RegisterCommunityServiceServer(server, testfixture.NewServer(service))
	pb.RegisterMarketDashboardServiceServer(server, market.Dashboard(db))
	go server.Serve(l)
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient(l.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	issuer := token.MustNewJWTIssuer(token.Config{Secret: strings.Repeat("test", 10), AccessTTL: time.Hour})
	tokens := []string{""}
	for i := 1; i <= 3; i++ {
		p, err := issuer.Issue(int64(i))
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, p.AccessToken)
	}
	r := gin.New()
	r.Use(middleware.Auth(issuer, false))
	h := NewHandler(&svc.ServiceContext{Community: co.NewCommunityServiceClient(conn), MarketDashboard: pb.NewMarketDashboardServiceClient(conn)})
	g := r.Group("/api/v1")
	h.registerCommunity(g)
	h.registerStockPredictions(g.Group("/markets"))
	return r, tokens
}

func TestBoardShared(t *testing.T) {
	r, tokens := boardGateway(t)
	call := func(user int, method, path, body string, want int) string {
		q := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if user != 0 {
			q.Header.Set("Authorization", "Bearer "+tokens[user])
		}
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != want {
			t.Errorf("%s want %d got %d %s", path, want, w.Code, w.Body)
		}
		return w.Body.String()
	}
	quote := "markets/quotes/300525/prediction/"
	day := time.Now().In(shanghai).Format(time.DateOnly)
	body := func(dir string) string { return fmt.Sprintf(`{"direction":"%s","vote_date":"%s"}`, dir, day) }
	must := func(raw string, parts ...string) {
		t.Helper()
		for _, s := range parts {
			if !strings.Contains(raw, s) {
				t.Fatalf("missing %s: %s", s, raw)
			}
		}
	}
	must(call(1, "GET", quote+"daily-poll", "", 200), `"up_tenths":null`, `"mine":null`)
	for i, v := range []string{"up", "down"} {
		call(i+1, "POST", quote+"daily-poll", body(v), 200)
		call(i+1, "POST", quote+"share", fmt.Sprintf(`{"vote_date":"%s","reason":"两行\n理由"}`, day), 201)
	}
	batch := "community/prediction-polls?ids=1,2"
	s := call(0, "GET", batch, "", 200)
	if strings.Count(s, `"up_tenths":500`) != 2 || strings.Contains(s, `"up":`) || strings.Contains(s, "total") {
		t.Fatal(s)
	}
	if dir := os.Getenv("BOARDS_TEST_FE"); dir != "" {
		srv := httptest.NewServer(r)
		defer srv.Close()
		cmd := exec.CommandContext(t.Context(), "node", "scripts/boards.integration.mjs")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "COMMUNITY_GATEWAY="+srv.URL, "COMMUNITY_TEST_C="+tokens[3])
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
	}
	must(call(3, "POST", "community/contents/1/vote", body("up"), 200), `"up_tenths":667`)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); call(3, "POST", "community/contents/2/vote", body("down"), 200) }()
	}
	wg.Wait()
	must(call(3, "GET", quote+"daily-poll", "", 200), `"mine":"up"`, `"down_tenths":333`)
	must(call(3, "GET", strings.Replace(quote, "300525", "002065", 1)+"daily-poll", "", 200), `"up_tenths":null`)
	must(call(3, "POST", "community/contents/1/vote", strings.Replace(body("up"), day, "2001-01-01", 1), 409), "POLL_CLOSED")
	call(3, "POST", "community/contents/1/comments", `{"body":"讨论"}`, 201)
	for i := 0; i < 2; i++ {
		call(1, "DELETE", "community/contents/1", "", 204)
	}
	call(2, "GET", "community/contents/1/deletion-state", "", 404)
	must(call(1, "GET", "community/contents/1/deletion-state", "", 200), `"deleted":true`)
	call(3, "GET", "community/contents/1/comments", "", 404)
	call(3, "POST", "community/contents/1/comments", `{"body":"新讨论"}`, 404)
	must(call(1, "GET", quote+"daily-poll", "", 200), `"share_state":"removed"`, `"up_tenths":667`)
	must(call(1, "POST", quote+"share", body("up"), 409), "SHARE_REMOVED")
	must(call(3, "GET", batch, "", 200), `"available":false`, `"up_tenths":667`)
}
