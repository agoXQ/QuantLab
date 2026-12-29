package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	marketfixture "github.com/agoXQ/QuantLab/app/market/testdata"
)

// TestSidebarDirectoryIntegration exercises HTTP, gRPC and the PostgreSQL
// repository. For browser tests set SIDEBAR_SERVE=1 and use the printed origin.
func TestSidebarDirectoryIntegration(t *testing.T) {
	router := gin.New()
	h := NewHandler(&svc.ServiceContext{Market: marketfixture.SidebarClient(t)})
	h.registerMarkets(router.Group("/api/v1"))
	server := httptest.NewServer(router)
	defer server.Close()
	for _, tc := range []struct {
		params, exchange, first string
		total, page, count      int
		status                  string
		position                int32
	}{
		{"page=1&page_size=1", "", "600232", 62, 1, 1, "", 0},
		{"page=1&page_size=1&exchange=SZSE", "SZSE", "002493", 21, 1, 1, "", 0},
		{"page=1&page_size=1&exchange=BSE", "BSE", "920001", 19, 1, 1, "", 0},
		{"page=1&page_size=1&exchange=SSE&keyword=60046", "SSE", "", 0, 1, 0, "", 0},
		{"anchor_code=600232&page_size=9&exchange=SZSE", "SZSE", "002493", 21, 1, 9, "missing", 0},
		{"anchor_code=002007&step=1&page_size=9&keyword=002&exchange=SZSE", "SZSE", "002008", 20, 2, 9, "found", 10},
		{"anchor_code=002018&step=1&page_size=9&keyword=002&exchange=SZSE", "SZSE", "002017", 20, 3, 2, "boundary", 20},
	} {
		res, err := http.Get(server.URL + "/api/v1/markets/securities?" + tc.params)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Code int
			Data struct {
				Applied     string `json:"applied_exchange"`
				Total, Page int
				Items       []*pb.Security
				Location    *pb.SecurityLocation
			}
		}
		err = json.NewDecoder(res.Body).Decode(&body)
		res.Body.Close()
		d := body.Data
		if err != nil || res.StatusCode != 200 || body.Code != 0 ||
			d.Applied != tc.exchange || d.Total != tc.total || d.Page != tc.page ||
			d.Items == nil || len(d.Items) != tc.count || (tc.count > 0 && d.Items[0].StockCode != tc.first) ||
			d.Location.GetStatus() != tc.status || d.Location.GetPosition() != tc.position {
			t.Fatalf("%s: got HTTP %d %+v, err %v", tc.params, res.StatusCode, body, err)
		}
	}
	if os.Getenv("SIDEBAR_SERVE") == "1" {
		ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt)
		defer stop()
		t.Logf("SIDEBAR_ORIGIN=%s", server.URL)
		<-ctx.Done()
	}
}
