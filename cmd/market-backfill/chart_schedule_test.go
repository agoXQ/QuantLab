package main

import (
	"os"
	"strings"
	"testing"
)

func TestChartSchedules(t *testing.T) {
	for _, job := range []struct{ name, mode, when string }{
		{"daily", "incremental", "23:15:00"},
		{"history", "backfill", "15:00:00"},
	} {
		base := "../../deploy/quantlab-chart-" + job.name
		svc, _ := os.ReadFile(base + ".service")
		timer, _ := os.ReadFile(base + ".timer")
		if !strings.Contains(string(timer), job.when+" Asia/Shanghai") || !strings.Contains(string(timer), "Persistent=false") {
			t.Errorf("%s lacks dedicated window", job.name)
		}
		for _, required := range []string{"User=quantlab", "--mode " + job.mode, "--datasets cyq_perf,margin_detail,limit_list_d,top_list,adj_factor,sw_daily", "--daily-request-budget", "--timeout", "--request-interval 550ms", "10485760"} {
			if !strings.Contains(string(svc), required) {
				t.Errorf("%s lacks %s", job.name, required)
			}
		}
		if job.name == "history" && !strings.Contains(string(svc), "--max-sessions 10") {
			t.Error("unbounded history")
		}
	}
}

func TestLateFeedRecovery(t *testing.T) {
	svc, _ := os.ReadFile("../../deploy/quantlab-chart-history.service")
	if !strings.Contains(string(svc), "--mode incremental --datasets margin_detail,etf_share_size --repair-days 7 --refresh-days 1") {
		t.Fatal("no next-day recovery for delayed publications")
	}
}
