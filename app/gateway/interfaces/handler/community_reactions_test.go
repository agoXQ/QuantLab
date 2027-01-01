package handler

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	community "github.com/agoXQ/QuantLab/app/community/application/community"
	"github.com/agoXQ/QuantLab/app/community/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/community/testfixture"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func reactionFixture(t *testing.T) (http.Handler, [3]string) {
	t.Helper()
	db := testfixture.ReactionDB(t)
	repo := postgres.NewRepository(db)
	service := community.NewService(community.Dependencies{Contents: repo, Comments: repo, Reactions: repo})
	if _, err := db.Exec(`INSERT INTO community_content(id,content_type,title,author_id,status,visibility)
    SELECT i, 'post','post '||i,7,$1,CASE WHEN i=99 THEN $2::int ELSE $3::int END
    FROM generate_series(1,99) AS i`, common.Status_PUBLISHED, common.Visibility_PRIVATE, common.Visibility_PUBLIC); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("SELECT setval('community_content_id_seq',99)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE community_content SET created_at=now()+interval '1 minute' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := service.FavoriteContent(t.Context(), 2, 1); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterCommunityServiceServer(server, testfixture.NewServer(service))
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	v := token.MustNewJWTIssuer(token.Config{Secret: strings.Repeat("test", 10), AccessTTL: time.Hour})
	var tokens [3]string
	for i := 1; i < 3; i++ {
		pair, err := v.Issue(int64(i))
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = pair.AccessToken
	}
	router := gin.New()
	router.Use(middleware.Auth(v, false))
	NewHandler(&svc.ServiceContext{Community: pb.NewCommunityServiceClient(conn)}).registerCommunity(router.Group("/api/v1"))
	return router, tokens
}

func TestCommunityReactionsHTTP(t *testing.T) {
	r, tokens := reactionFixture(t)
	request := func(user int, method, path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/community/"+path, nil)
		if user != 0 {
			req.Header.Set("Authorization", "Bearer "+tokens[user])
		}
		req.Header.Set("X-User-ID", "2")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	get := func(user int, ids string) []map[string]any {
		t.Helper()
		w := request(user, "GET", "reactions?ids="+ids, 200)
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("cache: %v", w.Header())
		}
		var payload struct {
			Data struct{ Items []map[string]any }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Data.Items) != strings.Count(ids, ",")+1 {
			t.Fatalf("missing items: %s", w.Body)
		}
		return payload.Data.Items
	}
	for _, user := range []int{1, 2} {
		item := get(user, "1")[0]
		if item["content_id"] != float64(1) || item["available"] != true || item["favorite_count"] != float64(1) || item["favorited"] != (user == 2) || item["liked"] != false || item["like_count"] != float64(0) {
			t.Fatalf("wrong user %d state: %v", user, item)
		}
	}
	ids := make([]string, 100)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	full := strings.Join(ids, ",")
	items := get(1, full)
	for i, item := range items {
		if item["content_id"] != float64(i+1) || item["available"] != (i < 98) || (i >= 98 && len(item) != 2) {
			t.Fatalf("unexpected availability: %v", item)
		}
	}
	request(0, "GET", "reactions?ids=1", 401)
	for _, ids := range []string{"", "0", "1,1", "1,01", "-2", "1,", "abc", "1&ids=2", "1&user_id=2", "9007199254740992", full + ",101"} {
		w := request(1, "GET", "reactions?ids="+ids, 400)
		if !strings.Contains(w.Body.String(), "10001") {
			t.Fatalf("invalid parameter response: %s", w.Body)
		}
	}
	request(0, "GET", "feed", 200)
	request(0, "GET", "contents/1", 200)
	request(0, "POST", "contents/1/likes", 401)
	request(1, "POST", "contents/99/likes", 404)
	request(1, "POST", "contents/1/likes", 200)
	if get(1, "1")[0]["liked"] != true || get(2, "1")[0]["liked"] != false {
		t.Fatal("like was not scoped to caller")
	}
	request(1, "DELETE", "contents/1/likes", 204)
	if get(1, "1")[0]["like_count"] != float64(0) {
		t.Fatal("unlike was not committed")
	}
}

func TestCommunityReactionsBrowser(t *testing.T) {
	dir := os.Getenv("COMMUNITY_TEST_FE")
	if dir == "" {
		t.Skip("set COMMUNITY_TEST_FE to the frontend directory with Vite running")
	}
	handler, tokens := reactionFixture(t)
	server := httptest.NewServer(handler)
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "node", "scripts/community-reactions.browser.mjs")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "COMMUNITY_TEST_DSN=", "COMMUNITY_GATEWAY="+server.URL,
		"COMMUNITY_TEST_A="+tokens[1], "COMMUNITY_TEST_B="+tokens[2])
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
