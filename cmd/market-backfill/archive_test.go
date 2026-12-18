package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestArchiveDay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.gz")
	day := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)
	rows := []map[string]any{{"trade_date": "20200102", "ts_code": "600000.SH", "suspend_type": "S"}}
	if err := saveBlock(path, "suspend_d", day, rows); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("missing archive")
	}
	if saveBlock(path, "suspend_d", day, rows) == nil {
		t.Fatal("replaced")
	}
	if saveBlock(path+"2", "suspend_d", day.AddDate(0, 0, 1), rows) == nil {
		t.Fatal("future leaked")
	}
	if saveBlock(path+"3", "suspend_d", day, append(rows, rows...)) == nil {
		t.Fatal("duplicate")
	}
}
