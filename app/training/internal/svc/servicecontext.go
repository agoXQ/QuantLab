// Package svc wires the K-Line Training service dependencies.
package svc

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"github.com/zeromicro/go-zero/zrpc"

	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	appTraining "github.com/agoXQ/QuantLab/app/training/application/training"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
	infraFormula "github.com/agoXQ/QuantLab/app/training/infrastructure/formula"
	infraMarketData "github.com/agoXQ/QuantLab/app/training/infrastructure/marketdata"
	infraMemory "github.com/agoXQ/QuantLab/app/training/infrastructure/repository/memory"
	infraPg "github.com/agoXQ/QuantLab/app/training/infrastructure/repository/postgres"
	infraSample "github.com/agoXQ/QuantLab/app/training/infrastructure/sample"
	infraStrategy "github.com/agoXQ/QuantLab/app/training/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/training/internal/config"
)

type ServiceContext struct {
	Config       config.Config
	Service      appTraining.Service
	TrainingDB   *sql.DB
	MarketDataDB *sql.DB
}

func NewServiceContext(c config.Config) *ServiceContext {
	store := infraMemory.NewStore()
	var accounts dom.AccountRepository = infraMemory.NewAccountRepository(store)
	var batches dom.BatchRepository = infraMemory.NewBatchRepository(store)
	var sessions dom.SessionRepository = infraMemory.NewSessionRepository(store)
	sample := infraSample.NewProvider(nil)
	var trainingDB *sql.DB
	var marketDB *sql.DB
	var generator appTraining.OpportunityGenerator = sample
	var bars appTraining.BarProvider = sample
	var formulaResolver infraMarketData.FormulaResolver
	var formulaScreener infraMarketData.Screener
	if strategyClient := buildStrategyClient(c.Strategy); strategyClient != nil {
		formulaResolver = infraStrategy.NewResolver(strategyClient)
	}
	if c.Formula.HTTPAddr != "" {
		formulaScreener = infraFormula.NewHTTPScreenerWithTimeout(c.Formula.HTTPAddr, nil, durationFromMillis(c.Formula.HTTPTimeoutMS, 60*time.Second))
	}
	if c.Postgres.DSN != "" {
		opened, err := openPostgres(c.Postgres.DSN, c.Postgres.MaxOpenConns, c.Postgres.MaxIdleConns)
		if err != nil {
			if c.Postgres.Required {
				log.Fatalf("[training] training postgres unavailable: %v", err)
			}
			log.Printf("[training] warning: training postgres unavailable: %v; using in-memory repositories", err)
		} else {
			trainingDB = opened
			if c.Postgres.AutoMigrate {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				if err := infraPg.EnsureSchema(ctx, trainingDB); err != nil {
					if c.Postgres.Required {
						cancel()
						log.Fatalf("[training] ensure training schema: %v", err)
					}
					log.Printf("[training] warning: ensure training schema: %v", err)
				}
				cancel()
			}
			accounts = infraPg.NewAccountRepository(trainingDB)
			batches = infraPg.NewBatchRepository(trainingDB)
			sessions = infraPg.NewSessionRepository(trainingDB)
			log.Printf("[training] postgres repositories wired")
		}
	}
	marketDataMode := strings.ToLower(strings.TrimSpace(c.MarketData.Mode))
	if marketDataMode == "" {
		marketDataMode = "sample"
	}
	if marketDataMode == "postgres" && c.MarketData.DSN == "" {
		unavailable := infraMarketData.NewUnavailableProvider(fmt.Errorf("postgres DSN is empty"))
		generator = unavailable
		bars = unavailable
		log.Printf("[training] warning: market data postgres DSN is empty; real market data disabled")
	}
	if c.MarketData.DSN != "" {
		opened, err := openPostgres(c.MarketData.DSN, c.Postgres.MaxOpenConns, c.Postgres.MaxIdleConns)
		if err != nil {
			if marketDataMode == "postgres" {
				unavailable := infraMarketData.NewUnavailableProvider(err)
				generator = unavailable
				bars = unavailable
				log.Printf("[training] warning: market data postgres unavailable: %v; real market data disabled", err)
			} else {
				log.Printf("[training] warning: market data postgres unavailable: %v; using sample provider", err)
			}
		} else {
			marketDB = opened
			provider := infraMarketData.NewProvider(marketDB, formulaResolver, formulaScreener, sessions, nil)
			generator = provider
			bars = provider
			log.Printf("[training] market data postgres provider wired")
		}
	}
	svc := appTraining.NewService(appTraining.Dependencies{
		Accounts:  accounts,
		Batches:   batches,
		Sessions:  sessions,
		Generator: generator,
		Bars:      bars,
	})
	return &ServiceContext{Config: c, Service: svc, TrainingDB: trainingDB, MarketDataDB: marketDB}
}

func (sc *ServiceContext) Close() {
	if sc == nil {
		return
	}
	if sc.TrainingDB != nil {
		_ = sc.TrainingDB.Close()
	}
	if sc.MarketDataDB != nil && sc.MarketDataDB != sc.TrainingDB {
		_ = sc.MarketDataDB.Close()
	}
}

func durationFromMillis(ms int64, fallback time.Duration) time.Duration {
	if ms <= 0 {
		return fallback
	}
	return time.Duration(ms) * time.Millisecond
}

func buildStrategyClient(c config.ClientConfig) strategypb.StrategyServiceClient {
	if len(c.Endpoints) == 0 {
		return nil
	}
	cli, err := zrpc.NewClient(zrpc.RpcClientConf{Endpoints: c.Endpoints, Timeout: c.Timeout, NonBlock: c.NonBlock})
	if err != nil {
		log.Printf("[training] warning: strategy client unavailable: %v", err)
		return nil
	}
	return strategypb.NewStrategyServiceClient(cli.Conn())
}

func openPostgres(dsn string, maxOpen, maxIdle int) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if maxOpen > 0 {
		db.SetMaxOpenConns(maxOpen)
	}
	if maxIdle > 0 {
		db.SetMaxIdleConns(maxIdle)
	}
	db.SetConnMaxLifetime(time.Hour)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}
