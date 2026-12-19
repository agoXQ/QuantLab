package logic

import (
	"encoding/json"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"strings"
	"testing"
)

func TestSafeFailure(t *testing.T) {
	for _, x := range []struct {
		code, stage    string
		retry, preview bool
	}{
		{"INPUT_SNAPSHOT_CHANGED", "PRE_RUN_VERIFICATION", false, true},
		{"MARKET_DATA_READ_FAILED", "POST_RUN_VERIFICATION", true, false},
		{"INPUT_INTEGRITY_FAILED", "LOADING_DATA", false, false},
		{"RESULT_PERSIST_FAILED", "PERSISTING", true, false},
	} {
		t.Run(x.code, func(t *testing.T) {
			job := &j.BacktestJob{Status: "FAILED", Progress: 1, ErrorMessage: "SELECT secret_token"}
			json.Unmarshal([]byte(`{"execution":{"stage":"`+x.stage+`","diagnostic_id":"a1","error_code":"`+x.code+`"}}`), &job.Config)
			b, _ := json.Marshal(jobToProto(job))
			var p map[string]any
			json.Unmarshal(b, &p)
			if strings.Contains(string(b), "secret_token") || p["error_code"] != x.code || p["stage"] != x.stage || p["retryable"] != x.retry || p["requires_new_preview"] != x.preview || p["diagnostic_id"] != "a1" || p["progress"] == 1.0 {
				t.Errorf("unsafe/incomplete: %s", b)
			}
		})
	}
}

func TestSafeDifferences(t *testing.T) {
	for _, field := range []string{"coverage_digest", "secret_path"} {
		job := &j.BacktestJob{Status: "FAILED"}
		raw := `{"execution":{"stage":"PRE_RUN_VERIFICATION","error_code":"INPUT_SNAPSHOT_CHANGED","differences":[{"field":"` + field + `","start":"2025-01-02","end":"2025-01-03","count":1,"expected":"sha256:` + strings.Repeat("a", 64) + `","actual":"sha256:` + strings.Repeat("b", 64) + `"}]}}`
		if e := json.Unmarshal([]byte(raw), &job.Config); e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(jobToProto(job))
		if strings.Contains(string(b), "secret_path") || strings.Contains(string(b), "differences") != (field == "coverage_digest") {
			t.Errorf("projection %s", b)
		}
	}
}
