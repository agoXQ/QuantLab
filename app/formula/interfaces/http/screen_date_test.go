package http

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/gin-gonic/gin"
)

type calendarFixture struct{ *dataport.InMemory }

func (calendarFixture) ScreenTradingDate(_ context.Context, day string, latest bool) (string, error) {
	if latest || day == "2025-01-03" {
		return "2025-01-03", nil
	}
	if day == "2025-01-04" {
		return "", nil
	}
	return "", errors.New("missing")
}

type recordedScreen struct{ date string }

func (s *recordedScreen) Screen(_ context.Context, r formula.ScreenRequest) (*formula.ScreenResult, error) {
	s.date = r.AsOfDate.Format("2006-01-02")
	return &formula.ScreenResult{}, nil
}

func TestScreenTradingDate(t *testing.T) {
	for _, tc := range []struct {
		body   string
		status int
		date   string
	}{
		{`{"formula":"C>0"}`, 200, "2025-01-03"},
		{`{"formula":"C>0","as_of_date":""}`, 200, "2025-01-03"},
		{`{"formula":"C>0","as_of_date":"2025-01-04"}`, 400, ""},
		{`{"formula":"C>0","as_of_date":"2025-01-03"}`, 200, "2025-01-03"},
		{`{"formula":"C>0","as_of_date":"2025-01-03T17:00:00Z"}`, 400, ""},
		{`{"formula":"C>0","as_of_date":"2025-01-06"}`, 503, ""},
		{`{"formula":"C>0","as_of_date":"2999-01-01"}`, 400, ""},
		{`{"formula":"C>0","as_of_date":"bad"}`, 400, ""},
	} {
		s := new(recordedScreen)
		h := &Handler{screener: s, dataPort: calendarFixture{dataport.NewInMemory()}}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/screen", strings.NewReader(tc.body))
		h.Screen(c)
		if w.Code != tc.status || s.date != tc.date {
			t.Errorf("%s got %d executed=%q want %d %q", tc.body, w.Code, s.date, tc.status, tc.date)
		}
	}
}
