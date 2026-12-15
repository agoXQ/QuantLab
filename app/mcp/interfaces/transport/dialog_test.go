package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	sp "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDialogChoice(t *testing.T) {
	for _, tc := range []struct {
		result *mcp.ElicitResult
		err    error
		want   string
	}{
		{nil, context.DeadlineExceeded, "EXPIRED"},
		{nil, context.Canceled, "CANCELLED"},
		{&mcp.ElicitResult{Action: "accept"}, nil, "INVALID_RESPONSE"},
		{&mcp.ElicitResult{Action: "accept", Content: object{"approve": "true"}}, nil, "INVALID_RESPONSE"},
		{&mcp.ElicitResult{Action: "decline", Content: object{"approve": true}}, nil, "DECLINED"},
		{&mcp.ElicitResult{Action: "accept", Content: object{"approve": true}}, nil, "APPROVE"},
	} {
		if got := formOutcome(tc.result, tc.err); got != tc.want {
			t.Errorf("got %s want %s", got, tc.want)
		}
	}
}

func TestDialogSession(t *testing.T) {
	a := Access{Active: true, Owner: 3, Store: &oauth.Store{}, Principal: oauth.Principal{ConfirmationVersion: 1, Owner: 3, Client: "host", Grant: "first"}, Granted: []string{"research:guide", "strategy:write"}, Entitled: []string{"research:guide"}}
	cfg := Config{SaveEnabled: true, DialogEnabled: true, Strategy: sp.NewStrategyServiceClient(nil)}
	var h http.Handler
	post := func(a Access, id, method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "https://ql.example/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if id != "" {
			req.Header.Set("Mcp-Session-Id", id)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), verifiedKey{}, a)))
		return w
	}
	const init = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"test","version":"1"},"protocolVersion":"2025-11-25","capabilities":{"elicitation":{"form":{}}}}}`
	// The feature switch affects new sessions, even for a capable Host.
	off := cfg
	off.DialogEnabled = false
	h = sessions(off, nil)
	disabled := post(a, "", "POST", init)
	if disabled.Code != 200 || strings.HasPrefix(disabled.Header().Get("Mcp-Session-Id"), formPrefix) {
		t.Fatal("rollback still opened interactive session")
	}
	h = sessions(cfg, nil)
	for _, tc := range []struct {
		version int32
		body    string
		dialog  bool
	}{
		{0, init, false}, {1, strings.Replace(init, "form", "url", 1), false}, {1, strings.Replace(init, `"form":{}`, "", 1), true}, {1, init, true},
	} {
		a.Principal.ConfirmationVersion = tc.version
		resp := post(a, "", "POST", tc.body)
		id := resp.Header().Get("Mcp-Session-Id")
		if resp.Code != 200 || strings.HasPrefix(id, formPrefix) != tc.dialog {
			t.Fatalf("init version=%d status=%d dialog=%v", tc.version, resp.Code, tc.dialog)
		}
		if !tc.dialog {
			continue
		}
		wrong := a
		wrong.Principal.Grant = "other"
		if post(wrong, id, "DELETE", "").Code != 403 {
			t.Fatal("other grant could terminate session")
		}
		if post(a, id, "DELETE", "").Code != 204 || post(a, id, "POST", init).Code != 404 {
			t.Fatal("session was not closed")
		}
	}
}

func TestConfirmationSummary(t *testing.T) {
	view := object{"sources": map[string]string{"selection": "user"}, "diff": []object{{"field": "formula_text", "before": "CLOSE > 5", "after": "CLOSE > 6"}}, "digest": "sha256:hash"}
	prompt := confirmationPrompt(8, draft{Title: "test"}, target{Mode: "append", Strategy: "2", Version: "3", Current: "4"}, view)
	for _, part := range []string{"切换", "预期当前版本 4", "选股条件", "原值", "新值", "CLOSE > 5", "CLOSE > 6", "用户提供", "sha256:hash"} {
		if !strings.Contains(prompt.Message, part) {
			t.Errorf("confirmation lacks %q", part)
		}
	}
}
