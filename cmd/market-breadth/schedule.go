package main

import (
	"context"
	"database/sql"
	"log"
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
