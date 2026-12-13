package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"testing"
	"time"

	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestPostgres_BackfillCheckpointRestart(t *testing.T) {
	dsn := os.Getenv("MARKET_DRILL_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_DRILL_TEST_DSN to a fresh disposable loopback /tdx_drill_ingest database")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != "/tdx_drill_ingest" {
		t.Fatal("the rehearsal requires a fresh disposable loopback /tdx_drill_ingest database")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	const dataset = "stock_st"
	start := time.Date(2025, 6, 5, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	day1, day2 := start.Format(marketDate), end.Format(marketDate)
	var pinned int64

	for _, interrupted := range []bool{true, false} {
		// Open a new connection pool and reacquire the same loader lock on each
		// invocation. No process-local progress is reused.
		func() {
			db, err := sql.Open("postgres", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			store, err := marketingest.Open(ctx, db, marketingest.DailySource)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()

			var requests []string
			calls, budget := 0, 10
			if interrupted {
				budget = 3 // Calendar, first day, then page 1 of the second day.
			}
			client, err := tushare.NewClient("fixture",
				tushare.WithBeforeRequest(func(ctx context.Context) error {
					calls++
					return store.Reserve(ctx, budget)
				}),
				tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
					var req tushare.Request
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						return nil, err
					}
					var data tushare.ResponseData
					switch req.APIName {
					case "trade_cal":
						data.Fields = []string{"cal_date", "is_open"}
						data.Items = [][]any{{day1, 1}, {day2, 1}}
					case dataset:
						day, _ := req.Params["trade_date"].(string)
						offset, _ := req.Params["offset"].(float64)
						if day != day1 && day != day2 || offset != 0 && offset != 1 {
							t.Fatalf("unexpected date or offset: %+v", req.Params)
						}
						code, page := "000001.SZ", "0"
						if offset == 1 {
							code, page = "600000.SH", "1"
						}
						requests = append(requests, day+"/"+page)
						data.Fields = []string{"ts_code", "trade_date", "name"}
						data.Items = [][]any{{code, day, "ST 样本"}}
						data.HasMore = day == day2 && offset == 0
					default:
						t.Fatalf("unexpected request: %s", req.APIName)
					}
					raw, err := json.Marshal(tushare.Response{Data: data})
					if err != nil {
						return nil, err
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw))}, nil
				})}),
			)
			if err != nil {
				t.Fatal(err)
			}

			err = synchronize(ctx, source{client: client}, store, []string{dataset}, start, end, start, true, 0)
			if interrupted {
				if !errors.Is(err, marketingest.ErrBudget) || calls != 4 || !reflect.DeepEqual(requests, []string{day1 + "/0", day2 + "/0"}) {
					t.Fatalf("expected a budget stop before page 2: requests=%v attempts=%d err=%v", requests, calls, err)
				}
			} else if err != nil || !reflect.DeepEqual(requests, []string{day2 + "/0", day2 + "/1"}) {
				t.Fatalf("restart must skip day one and fetch both pages of day two: requests=%v err=%v", requests, err)
			}

			checkpoints, err := store.CompleteDates(ctx, dataset, start, end)
			if err != nil || !checkpoints[start.Format(time.DateOnly)] || checkpoints[end.Format(time.DateOnly)] == interrupted {
				t.Fatalf("incorrect durable checkpoints: %v err=%v", checkpoints, err)
			}

			asOf := time.Now().Add(time.Minute)
			snapshot, err := marketingest.ResolveSnapshot(ctx, db, marketingest.DailySource, "")
			if err != nil || snapshot == 0 {
				t.Fatalf("missing publication snapshot: %d err=%v", snapshot, err)
			}
			coverage := func(snapshot int64) []marketingest.CoverageDay {
				t.Helper()
				days, err := marketingest.Coverage(ctx, db, marketingest.CoverageQuery{
					Source: marketingest.DailySource, Dataset: dataset, Start: start, End: end,
					AsOf: asOf, Snapshot: snapshot, Limit: 2,
				})
				if err != nil || len(days) != 2 {
					t.Fatalf("bad coverage: %+v err=%v", days, err)
				}
				return days
			}
			current := coverage(snapshot)
			if interrupted {
				pinned = snapshot
				if current[0].State != "published" || current[0].Rows != 1 || current[1].State != "gap" || current[1].Rows != 0 {
					t.Fatalf("partially fetched day became visible: %+v", current)
				}
			} else {
				old := coverage(pinned)
				if snapshot <= pinned || old[1].State != "gap" || current[0].Revision != old[0].Revision ||
					current[1].State != "published" || current[1].Rows != 2 {
					t.Fatalf("restart must preserve the old checkpoint and fixed snapshot: old=%+v current=%+v", old, current)
				}
			}
			t.Logf("interrupted=%t snapshot=%d requests=%v coverage=%+v", interrupted, snapshot, requests, current)
		}()
	}
}
