// Command correct-suspension previews the single approved observation by default.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	_ "github.com/lib/pq"
	"log"
	"os"
	"time"
)

func main() {
	expected := flag.Int64("apply-revision", 0, "publish only against this reviewed original revision (zero previews)")
	flag.Parse()
	if flag.NArg() != 0 || os.Getenv("MARKET_SYNC_DSN") == "" {
		log.Fatal("MARKET_SYNC_DSN required, no positional arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db, err := sql.Open("postgres", os.Getenv("MARKET_SYNC_DSN"))
	if err != nil {
		log.Fatal("invalid connection")
	}
	defer db.Close()
	s, err := ingest.OpenExisting(ctx, db, ingest.DailySource)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	diff, err := s.Correct688005(ctx, *expected)
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(diff); err != nil {
		log.Fatal(err)
	}
}
