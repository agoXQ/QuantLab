package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestAfterClose(t *testing.T) {
	for _, tc := range []struct{ instant, want string }{
		{"2026-12-11T12:45:00Z", "2026-12-11"},
		{"2026-12-11T16:15:00Z", "2026-12-11"},
		{"2026-12-12T10:59:00Z", "2026-12-11"},
		{"2026-12-12T11:00:00Z", "2026-12-12"},
	} {
		now, _ := time.Parse(time.RFC3339, tc.instant)
		if got := closeDate(now); got != tc.want {
			t.Errorf("unexpected ingestion date %s: %s", tc.instant, got)
		}
	}
}
func TestIndependentTimer(t *testing.T) {
	read := func(file string) string {
		data, e := os.ReadFile("../../deploy/" + file)
		if e != nil {
			t.Fatal(e)
		}
		return string(data)
	}
	if strings.Contains(read("quantlab-market-backfill.service"), "OnSuccess=quantlab-market-breadth.service") || !strings.Contains(read("quantlab-market-breadth.timer"), "20:45:00 Asia/Shanghai") {
		t.Fatal("unexpected scheduling dependency")
	}
	unit := read("quantlab-market-breadth.service")
	if !strings.Contains(unit, "ExecStart=/opt/quantlab/bin/market-breadth -daily -when-ready\n") || !strings.Contains(unit, "ConditionPathExists=/opt/quantlab/market-breadth.env") || strings.Contains(unit, "market-backfill.env") {
		t.Fatal("unexpected worker configuration")
	}
}

func TestIndicesKeepQueue(t *testing.T) {
	for _, name := range []string{"90-breadth-ready.conf", "quantlab-market-backfill.service"} {
		b, err := os.ReadFile("../../deploy/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "--breadth-indices") || strings.Contains(string(b), "OnSuccess=") {
			t.Fatal(name)
		}
		if name == "90-breadth-ready.conf" && !strings.Contains(string(b), "ExecStart=\nExecStart=/usr/bin/flock -F -w 7500 /opt/quantlab/.ingest-queue ") {
			t.Fatal("lost ingestion queue")
		}
	}
}
