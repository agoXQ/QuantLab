package formula

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	md "github.com/agoXQ/QuantLab/app/training/infrastructure/marketdata"
)

func TestBoardProfile(t *testing.T) {
	for _, profile := range []string{"quantlab_v1", "tdx_daily_v1"} {
		var req md.ScreenRequest
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"Formula":"CLOSE>1","FormulaProfile":%q}`, profile)), &req); err != nil {
			t.Fatal(err)
		}
		result := profile
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var m map[string]any
			json.NewDecoder(r.Body).Decode(&m)
			if m["formula_profile"] != profile {
				t.Errorf("lost profile: %v", m)
			}
			fmt.Fprintf(w, `{"formula_profile":%q,"items":[]}`, result)
		}))
		c := NewHTTPScreener(s.URL, nil)
		if _, err := c.Screen(t.Context(), req); err != nil {
			t.Error(err)
		}
		result = "stale"
		if _, err := c.Screen(t.Context(), req); err == nil {
			t.Error("accepted profile change")
		}
		s.Close()
	}
}
