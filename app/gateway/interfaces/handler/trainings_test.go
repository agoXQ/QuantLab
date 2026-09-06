package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	gatewaysvc "github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
)

func TestRequireTrainingRejectsAnonymousBeforeServiceLookup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{svc: &gatewaysvc.ServiceContext{}}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)

	if h.requireTraining(ctx) {
		t.Fatal("anonymous request should not pass training guard")
	}
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestRequireTrainingReportsMissingServiceForLoggedInUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{svc: &gatewaysvc.ServiceContext{}}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("gateway_caller_id", int64(42))

	if h.requireTraining(ctx) {
		t.Fatal("missing training service should not pass training guard")
	}
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d body=%s", recorder.Code, recorder.Body.String())
	}
}
