package main

import (
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

type block struct {
	Dataset   string
	Date      string
	Source    string
	Collected time.Time
	Rows      []map[string]any
}

func saveBlock(path, api string, day time.Time, rows []map[string]any) error {
	if api != "suspend_d" && len(rows) < 3000 {
		return errors.New("short session")
	}
	seen := map[string]bool{}
	stamp := day.Format(marketDate)
	for _, r := range rows {
		key, e := dailyKey(r, api, stamp, stamp)
		if e != nil || key == "" || seen[key] {
			return errors.New("invalid archive row")
		}
		seen[key] = true
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".part-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	z := gzip.NewWriter(f)
	if e = json.NewEncoder(z).Encode(block{api, stamp, "daoshare", time.Now().UTC(), rows}); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Link(f.Name(), path)
}

// Stage only missing days. Never activate source data without reconciliation.
func archiveDays(ctx context.Context, db *sql.DB, s source, dir string, start, end time.Time, apis []string) error {
	abs, e := filepath.EvalSymlinks(dir)
	if e != nil || abs != dir || !filepath.IsAbs(dir) {
		return errors.New("unsafe archive directory")
	}
	type task struct {
		day time.Time
		api string
	}
	var tasks []task
	for _, api := range apis {
		rs, e := db.QueryContext(ctx, `select c.trade_date from public.trading_calendar c where c.is_open and c.trade_date between $1 and $2 and not exists(select from market_ingest.daily_revision r where r.source='daoshare' and r.dataset=$3 and r.trade_date=c.trade_date) order by c.trade_date`, start, end, api)
		if e != nil {
			return e
		}
		for rs.Next() {
			var day time.Time
			if e := rs.Scan(&day); e != nil {
				rs.Close()
				return e
			}
			tasks = append(tasks, task{day, api})
		}
		if e = rs.Err(); e != nil {
			return e
		}
		rs.Close()
	}
	n := 0
	for _, t := range tasks {
		path := filepath.Join(dir, t.day.Format(marketDate)+"-"+t.api+".json.gz")
		if info, e := os.Lstat(path); e == nil {
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return errors.New("archive conflict")
			}
			continue
		} else if !os.IsNotExist(e) {
			return e
		}
		rows, e := s.onDay(ctx, t.api, t.day)
		if e != nil {
			return fmt.Errorf("%s %s failed: %w", t.api, t.day.Format(marketDate), e)
		}
		if e = saveBlock(path, t.api, t.day, rows); e != nil {
			return e
		}
		n++
		if n%20 == 0 || n == 1 {
			log.Printf("stored %d last=%s", n, filepath.Base(path))
		}
	}
	log.Printf("stored %d checked %d", n, len(tasks))
	return nil
}
