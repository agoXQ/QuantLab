package main

import (
	"os"
	"strings"
	"testing"
)

func TestChartSchedules(t *testing.T) {
	for _, job := range []struct{ name, mode, when string }{
		{"daily", "incremental", "23:15:00"},
		{"history", "backfill", "00:10:00"},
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
		if job.name == "history" && !strings.Contains(string(svc), "--max-sessions 120") {
			t.Error("unbounded history")
		}
	}
}

func TestLateFeedRecovery(t *testing.T) {
	svc, _ := os.ReadFile("../../deploy/quantlab-chart-repair.service")
	if !strings.Contains(string(svc), "--mode incremental --datasets margin_detail,etf_share_size --repair-days 7 --refresh-days 1") {
		t.Fatal("no next-day recovery for delayed publications")
	}
}

func TestHistoryBudgetAndInstall(t *testing.T) {
	for _, kind := range []string{"market", "chart"} {
		b, _ := os.ReadFile("../../deploy/quantlab-" + kind + "-history.service")
		for _, flag := range []string{"--daily-request-budget 6500", "--history-window " + kind, "--max-sessions 120", "10485760"} {
			if !strings.Contains(string(b), flag) {
				t.Errorf("%s missing %s", kind, flag)
			}
		}
	}
	timer, _ := os.ReadFile("../../deploy/quantlab-chart-repair.timer")
	if !strings.Contains(string(timer), "15:00:00 Asia/Shanghai") {
		t.Error("missing 15:00 repair")
	}
	b, _ := os.ReadFile("../../deploy/production/update-market.sh")
	if !strings.Contains(string(b), "quantlab-chart-repair.timer") {
		t.Error("missing repair installation")
	}
}

func TestFullInstallAndIncrementalReserve(t *testing.T) {
	full, _ := os.ReadFile("../../deploy/production/install.sh")
	for _, job := range []string{"chart-history", "chart-daily", "chart-repair"} {
		if !strings.Contains(string(full), job) {
			t.Errorf("missing full install %s", job)
		}
	}
	b, _ := os.ReadFile("../../deploy/quantlab-chart-daily.service")
	if !strings.Contains(string(b), "--daily-request-budget 7800") || !strings.Contains(string(b), "--repair-days 10 --refresh-days 3") {
		t.Fatal("incremental policy changed")
	}
}
