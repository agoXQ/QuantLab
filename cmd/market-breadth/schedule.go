package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/breadth"
)

func closeDate(now time.Time) string {
	now = now.In(time.FixedZone("Asia/Shanghai", 8*3600))
	if now.Hour() < 19 {
		now = now.AddDate(0, 0, -1)
	}
	return now.Format(time.DateOnly)
}

func runDaily(ctx context.Context, db *sql.DB, target, day string) error {
	var open bool
	if err := breadth.SessionOpen(ctx, db, day, &open); err != nil {
		return err
	}
	if !open {
		log.Print("closed session ", day)
		return nil
	}
	version, err := breadth.Daily(ctx, db, target, day)
	if err == nil {
		log.Print("breadth ready ", day, " ", version)
	}
	return err
}

// A pending marker is advisory only. Losing it causes an extra audit.
func scheduled(ctx context.Context, db *sql.DB, target, day string, now time.Time) error {
	var open bool
	if err := breadth.SessionOpen(ctx, db, day, &open); err != nil {
		return err
	}
	if !open {
		log.Print("skip closed ", day)
		return nil
	}
	done, missing, key, err := breadth.Readiness(ctx, db, day)
	if err != nil {
		return err
	}
	if done {
		log.Print("skip published ", day)
		return nil
	}
	local := now.In(time.FixedZone("Asia/Shanghai", 8*3600))
	final := local.Hour() == 18 && local.Minute() >= 45
	dir := os.Getenv("CACHE_DIRECTORY")
	path := filepath.Join(dir, "pending")
	marker := day + " " + key
	if missing != "" {
		err = fmt.Errorf("%w day=%s dataset=%s", breadth.ErrPending, day, missing)
	} else {
		if !final && dir != "" {
			info, e := os.Stat(path)
			if e == nil && now.Sub(info.ModTime()) >= 0 && now.Sub(info.ModTime()) < time.Hour {
				b, e := os.ReadFile(path)
				if e == nil && string(b) == marker {
					log.Print("state=pending unchanged ", day)
					return nil
				}
			}
		}
		err = runDaily(ctx, db, target, day)
		if errors.Is(err, breadth.ErrPending) && dir != "" {
			if e := os.WriteFile(path, []byte(marker), 0600); e != nil {
				log.Print("pending cache: ", e)
			}
		}
	}
	if errors.Is(err, breadth.ErrPending) && !final {
		log.Print("state=pending ", err)
		return nil
	}
	return err
}
