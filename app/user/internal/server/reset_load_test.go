//go:build resetload

package server

import (
	"context"
	"database/sql"
	"fmt"
	mw "github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	u "github.com/agoXQ/QuantLab/app/user/application/user"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/password"
	pg "github.com/agoXQ/QuantLab/app/user/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"net"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSessionLoad(t *testing.T) {
	base := os.Getenv("RESET_LOAD_DSN")
	if base == "" {
		t.Fatal("dedicated database required")
	}
	gin.SetMode(gin.ReleaseMode)
	ctx := context.Background()
	for _, n := range []int{1, 10, 30} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel()
			db, e := sql.Open("postgres", base)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			var name string
			if e = db.QueryRow("select current_database()").Scan(&name); e != nil || name != "reset_load" {
				t.Fatal("invalid db")
			}
			db.SetMaxOpenConns(8)
			db.SetMaxIdleConns(8)
			j := token.MustNewJWTIssuer(token.Config{Secret: strings.Repeat("L", 48)})
			repo := pg.NewUserRepository(db)
			hasher := password.NewBcryptHasher(10)
			user := u.NewService(u.Dependencies{Users: repo, Tokens: j, RefreshVerifier: token.NewRefreshVerifier(j), Hasher: hasher})
			pair, e := j.Issue(42)
			if e != nil {
				t.Fatal(e)
			}
			ln, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			g := grpc.NewServer()
			defer g.Stop()
			pb.RegisterUserServiceServer(g, NewUserServiceServer(&svc.ServiceContext{DB: db, UserSvc: user}))
			go g.Serve(ln)
			conn, e := grpc.NewClient(ln.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
			if e != nil {
				t.Fatal(e)
			}
			defer conn.Close()
			cli := pb.NewUserServiceClient(conn)
			// BEGIN VERSION CHECK
			j.CheckSession = func(id, v int64) (bool, error) {
				c, cancel := context.WithTimeout(ctx, 2*time.Second)
				defer cancel()
				r, e := cli.CheckSession(c, &pb.CheckSessionRequest{UserId: &id, SessionVersion: &v})
				return r.GetValid(), e
			}
			// END VERSION CHECK
			router := gin.New()
			router.Use(mw.Auth(j, false))
			router.GET("/read", func(c *gin.Context) {
				_, err := cli.GetUser(c.Request.Context(), &pb.GetUserRequest{UserId: 42})
				if err != nil {
					c.Status(503)
					return
				}
				c.Status(200)
			})
			seconds := 300
			warm := 60
			rounds := 3
			if os.Getenv("RESET_LOAD_SMOKE") == "1" {
				seconds = 3
				warm = 1
				rounds = 1
			}
			for round := 0; round <= rounds; round++ {
				duration := seconds
				if round == 0 {
					duration = warm
				}
				var samples []int
				bad := 0
				start := time.Now()
				wait := db.Stats().WaitCount
				for i := 0; i < duration*2; i++ {
					var jobs sync.WaitGroup
					lat := make([]int, n)
					for k := 0; k < n; k++ {
						jobs.Add(1)
						go func() {
							defer jobs.Done()
							r := httptest.NewRequest("GET", "/read", nil)
							w := httptest.NewRecorder()
							if (i+k)%4 != 0 {
								r.Header.Set("Authorization", "Bearer "+pair.AccessToken)
							}
							begin := time.Now()
							router.ServeHTTP(w, r)
							lat[k] = int(time.Since(begin).Microseconds())
							if w.Code != 200 {
								lat[k] = -1
							}
						}()
					}
					jobs.Wait()
					for _, v := range lat {
						if v < 0 {
							bad++
						} else {
							samples = append(samples, v)
						}
					}
					if i%20 == 0 {
						if _, e = user.RefreshToken(ctx, u.RefreshTokenRequest{RefreshToken: pair.RefreshToken}); e != nil {
							t.Fatal(e)
						}
					}
					time.Sleep(time.Until(start.Add(time.Duration(i+1) * 500 * time.Millisecond)))
				}
				sort.Ints(samples)
				size := len(samples)
				if size == 0 || bad != 0 {
					t.Fatal("failures", bad)
				}
				fmt.Printf("clients=%d round=%d reads=%d errors=%d rps=%.2f p50_us=%d p95_us=%d p99_us=%d pool_waits=%d\n", n, round, size, bad, float64(size)/time.Since(start).Seconds(), samples[size/2], samples[size*95/100], samples[size*99/100], db.Stats().WaitCount-wait)
			}
		})
	}
}
