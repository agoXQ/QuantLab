package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestFormulaCallerUsesAuthenticatedIdentity(t *testing.T) {
	for _, tc := range []struct {
		caller int64
		want   string
	}{{0, ""}, {23, "23"}} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		ctx.Request = httptest.NewRequest(http.MethodPost, "/evaluate", nil)
		ctx.Request.Header.Set("X-User-Id", "777")
		if tc.caller > 0 {
			ctx.Set("gateway_caller_id", tc.caller)
		}
		setFormulaCaller(ctx)
		if got := ctx.Request.Header.Get("X-User-Id"); got != tc.want {
			t.Errorf("caller %d forwarded identity %q, want %q", tc.caller, got, tc.want)
		}
	}
}
