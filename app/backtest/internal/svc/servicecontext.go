// Package svc is the composition root for the Backtest Engine service. It
// wires the application service, the in-memory or Postgres-backed
// repositories, and the Formula / Market Data adapters chosen by config.
package svc

import (
	"context"
	"database/sql"
	"fmt"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"log"
	"regexp"
	"time"

	_ "github.com/lib/pq"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	appStrategySync "github.com/agoXQ/QuantLab/app/backtest/application/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domevent "github.com/agoXQ/QuantLab/app/backtest/domain/event"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	domexplain "github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	domorder "github.com/agoXQ/QuantLab/app/backtest/domain/order"
	domportfolio "github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	domreport "github.com/agoXQ/QuantLab/app/backtest/domain/report"
	domsecurity "github.com/agoXQ/QuantLab/app/backtest/domain/security"
	domsync "github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	domtrade "github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	infraEvent "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	infraMarketData "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	infraMatching "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	infraMemQueue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	infraMemory "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	infraPg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	infraSecurity "github.com/agoXQ/QuantLab/app/backtest/infrastructure/security"
	infraStrategy "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	infraStrategySync "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategysync"
	infraWorker "github.com/agoXQ/QuantLab/app/backtest/infrastructure/worker"
	"github.com/agoXQ/QuantLab/app/backtest/internal/config"
	marketpg "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"

	"github.com/zeromicro/go-zero/core/discov"
	"github.com/zeromicro/go-zero/zrpc"

	domqueue "github.com/agoXQ/QuantLab/app/backtest/domain/queue"

	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	formulaLibrary "github.com/agoXQ/QuantLab/app/formula/domain/library"
	formulaDataport "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	formulaInfraEval "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	formulaInfraFunc "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	formulaInfraInd "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	formulaInfraLexer "github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	formulaLibraryPg "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/postgres"
	formulaInfraOpt "github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
	formulaInfraParser "github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	formulaInfraPlanner "github.com/agoXQ/QuantLab/app/formula/infrastructure/planner"
	formulaInfraVal "github.com/agoXQ/QuantLab/app/formula/infrastructure/validator"
	formulaInfraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

// ServiceContext is the composition root for the Backtest Engine service.
type ServiceContext struct {
	Forward          *forward.Service
	forwardCancel    context.CancelFunc
	forwardDone      chan struct{}
	Config           config.Config
	BacktestSvc      appBacktest.Service
	BenchmarkPrices  appBacktest.BenchmarkPrices
	DashboardMetrics backtestjob.DashboardMetricsRepository
	// MarketProvider is the in-memory market provider. It is non-nil only
	// when the service falls back to the in-memory adapters (CI smoke
	// tests, local exploration without the Market Data database). In
	// production both data paths read from the Market Data Postgres
	// tables and this field stays nil.
	MarketProvider *infraMarketData.InMemory
	// FormulaPort is the in-memory formula data port and is set under the
	// same conditions as MarketProvider above.
	FormulaPort *formulaDataport.InMemory
	Executor    domexec.StrategyExecutor
	DB          *sql.DB
	// MarketDataDB is the *sql.DB connected to the Market Data database
	// when the platform stack is wired; nil when running in-memory.
	MarketDataDB     *sql.DB
	formulaLibraryDB *sql.DB
	IndicatorSource  formulaLibrary.IndicatorSource
	// Queue / Workers carry the async pipeline. They are non-nil when
	// QueueConfig.Enabled is true; the Close hook below drains them
	// during graceful shutdown.
	Queue        domqueue.Queue
	Workers      *infraWorker.Pool
	warmCancel   context.CancelFunc
	warmDone     chan struct{}
	replayCancel context.CancelFunc
	replayDone   chan struct{}
	collectDone  chan struct{}

	// strategySyncCancel stops the Strategy events consumer; nil when
	// the consumer is disabled in config.
	strategySyncCancel context.CancelFunc
	strategySyncDone   chan struct{}
	strategySyncCloser interface{ Close() error }
	strategyClient     zrpc.Client
	// StrategyResolver resolves strategy version → formula for the gRPC
	// CreateBacktest logic layer. It is wired whenever Strategy endpoints
	// are configured, regardless of whether StrategySync is enabled.
	StrategyResolver domsync.Resolver
}

// NewServiceContext wires the dependency graph.
//
// Repository selection: when Postgres.DSN is configured we wire the
// Postgres-backed repositories and (optionally) ensure the schema; when
// the DSN is missing or the connection fails we fall back to the in-memory
// repositories so the binary still boots for CI smoke tests and local
// exploration. The Formula / Market data adapters degrade the same way.
func NewServiceContext(c config.Config) *ServiceContext {
	publisher := buildPublisher(c)
	matching := infraMatching.NewNextOpenEngine(infraMatching.EngineConfig{})

	// Pick the data sources. Backtest end-to-end runs need the same bars
	// on both sides: the engine itself walks the calendar through
	// marketdata.Provider, and the FormulaExecutor reads bars / financials
	// through evaluator.DataPort. buildMarketStack wires both off the same
	// Market Data Postgres database when MarketData.DSN is configured;
	// otherwise we fall back to the in-memory adapters so the binary
	// still boots without the platform DB.
	stack, err := buildMarketStack(c.MarketData)
	if err != nil {
		log.Printf("[backtest] warning: market data stack unavailable: %v; falling back to in-memory", err)
		stack = marketStack{}
	}

	var (
		marketProvider   dommarket.Provider
		securitySource   domsecurity.Source
		formulaDataPort  domainEval.DataPort
		dailySnapshots   domainEval.DailySnapshotSource
		accountSnapshots domainEval.AccountSnapshotSource
		marketVersions   interface {
			LatestDataVersion(context.Context) (string, error)
		}
		inMemMarket  *infraMarketData.InMemory
		inMemFormula *formulaDataport.InMemory
	)
	if stack.provider != nil && stack.dataPort != nil {
		marketProvider = stack.provider
		securitySource = infraSecurity.NewMarketSource(stack.dataPort)
		formulaDataPort = stack.dataPort
		dailySnapshots = stack.dataPort
		accountSnapshots = stack.dataPort
		marketVersions = stack.dataPort
	} else {
		inMemMarket = infraMarketData.NewInMemory()
		inMemFormula = formulaDataport.NewInMemory()
		marketProvider = inMemMarket
		securitySource = domsecurity.StaticSource{Codes: []string{"000001"}}
		formulaDataPort = inMemFormula
	}

	indicatorSource, libraryDB := buildIndicatorSource(c.Formula.LibraryDSN)
	_, evaluatorSvc := buildFormulaStack(stack.dataPort != nil, indicatorSource)
	executor := infraStrategy.NewFormulaExecutor(evaluatorSvc, formulaDataPort)

	jobs, orders, trades, portfolios, reports, explains, db := buildRepositories(c)
	dashboardMetrics, _ := jobs.(backtestjob.DashboardMetricsRepository)

	var (
		queueImpl domqueue.Queue
		pool      *infraWorker.Pool
	)
	if c.Queue.Enabled {
		queueImpl = infraMemQueue.New(c.Queue.Buffer)
	}

	indicatorVersions, _ := indicatorSource.(formulaLibrary.IndicatorVersions)
	svc := appBacktest.NewService(appBacktest.Dependencies{
		VerifyAccount: func(ctx context.Context, j *backtestjob.BacktestJob) error {
			return VerifyAccount(ctx, stack.db, j, false)
		},
		PinDelistings: func(ctx context.Context, j *backtestjob.BacktestJob) error {
			if stack.db == nil {
				return nil
			}
			sessions, e := marketpg.WithDelistings(ctx, stack.db, Coverage(j), nil)
			if e == nil {
				j.Config.Sessions = sessions
			}
			return e
		},
		CreateVerified:    verifiedCreator(stack.db, db, c.MarketData.Adjustment, indicatorSource),
		VerifyCoverage:    VerifyCoverage(stack.db, c.MarketData.Adjustment, db),
		OpenFrozen:        (store.Store{DB: db}).Open,
		IndicatorVersions: indicatorVersions,
		Jobs:              jobs,
		Orders:            orders,
		Trades:            trades,
		Portfolios:        portfolios,
		Reports:           reports,
		Explains:          explains,
		Executor:          executor,
		Matching:          matching,
		MarketData:        marketProvider,
		DailySnapshots:    dailySnapshots,
		AccountSnapshots:  accountSnapshots,
		MarketVersions:    marketVersions,
		Securities:        securitySource,
		Publisher:         publisher,
		Queue:             queueImpl,
		Clock:             time.Now,
	})

	if queueImpl != nil {
		pool = infraWorker.New(queueImpl, runnerAdapter{svc: svc}, infraWorker.Config{
			Workers: c.Queue.Workers,
			LongJob: func(ctx context.Context, id int64) bool {
				j, err := jobs.Get(ctx, id)
				return err == nil && largeReplay(j)
			},
			JobTimeout: time.Duration(c.Queue.JobTimeoutSeconds) * time.Second,
		})
		pool.Start(context.Background())
		log.Printf("[backtest] async pipeline started: workers=%d buffer=%d", c.Queue.Workers, c.Queue.Buffer)
	} else {
		log.Printf("[backtest] async pipeline disabled; only inline ?run=true is available")
	}

	// Recover from an ungraceful shutdown: re-enqueue jobs left in
	// QUEUED, fail jobs left in RUNNING. Run synchronously at boot so
	// we do not race incoming traffic; the budget is bounded by the
	// number of jobs in those states (capped at 500 each).
	reconcileCtx, reconcileCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if r, err := svc.Reconcile(reconcileCtx); err != nil {
		log.Printf("[backtest] warning: reconcile on boot: %v", err)
	} else if r.Requeued > 0 || r.FailedStuck > 0 {
		log.Printf("[backtest] reconcile: requeued=%d failed_stuck=%d inspected=%d",
			r.Requeued, r.FailedStuck, r.Inspected)
	}
	reconcileCancel()

	startStrategySync, syncCancel, syncDone, syncCloser, strategyClient := buildStrategySync(c, svc, marketProvider)

	// Build a strategy resolver for the gRPC CreateBacktest logic even
	// when StrategySync is disabled — the logic layer needs to resolve
	// formula_text from a strategy version id.
	var strategyResolver domsync.Resolver
	if strategyClient != nil {
		strategyResolver = infraStrategySync.NewGRPCResolver(strategyClient)
	} else {
		strategyResolver = buildStandaloneResolver(c)
	}

	sc := &ServiceContext{
		Config:             c,
		BacktestSvc:        svc,
		DashboardMetrics:   dashboardMetrics,
		MarketProvider:     inMemMarket,
		FormulaPort:        inMemFormula,
		Executor:           executor,
		DB:                 db,
		MarketDataDB:       stack.db,
		formulaLibraryDB:   libraryDB,
		IndicatorSource:    indicatorSource,
		Queue:              queueImpl,
		Workers:            pool,
		strategySyncCancel: syncCancel,
		strategySyncDone:   syncDone,
		strategySyncCloser: syncCloser,
		strategyClient:     strategyClient,
		StrategyResolver:   strategyResolver,
	}
	if stack.db != nil {
		sc.BenchmarkPrices = infraMarketData.BenchmarkReader{DB: stack.db}
	}
	sc.startForward(matching, indicatorVersions)
	sc.startWarm()
	if startStrategySync != nil {
		startStrategySync()
	}
	if replay, ok := jobs.(interface {
		NextReplayDelivery(context.Context) (int64, error)
	}); ok && queueImpl != nil {
		ctx, cancel := context.WithCancel(context.Background())
		sc.replayCancel = cancel
		if db != nil {
			sc.collectDone = make(chan struct{})
			go func() {
				defer close(sc.collectDone)
				tick := time.NewTicker(10 * time.Minute)
				defer tick.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-tick.C:
						gc, stop := context.WithTimeout(ctx, 15*time.Second)
						err := (store.Store{DB: db}).Collect(gc)
						stop()
						if err != nil && ctx.Err() == nil {
							log.Print("[backtest] snapshot cleanup deferred")
						}
					}
				}
			}()
		}
		if sc.DB != nil && pool != nil {
			go sc.recordSlots(ctx)
		}
		sc.replayDone = make(chan struct{})
		go func() {
			defer close(sc.replayDone)
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if repo, ok := jobs.(*infraPg.JobRepository); ok {
						id, e := repo.NextDelivery(ctx)
						if e == nil && id > 0 {
							e = queueImpl.Enqueue(ctx, domqueue.Job{ID: id})
						}
						if e != nil && ctx.Err() == nil {
							log.Print("[backtest] durable dispatch delayed")
						}
					}
					id, err := replay.NextReplayDelivery(ctx)
					if err == nil && id != 0 {
						err = queueImpl.Enqueue(ctx, domqueue.Job{ID: id})
					}
					if err != nil && ctx.Err() == nil {
						log.Printf("[backtest] historical replay: %v", err)
					}
				}
			}
		}()
	}
	return sc
}

// Close drains the worker pool and closes the queue. Safe to call once;
// subsequent invocations are no-ops because the underlying queue and
// pool guard against double-close.
func (sc *ServiceContext) Close() {
	if sc == nil {
		return
	}
	if sc.forwardCancel != nil {
		sc.forwardCancel()
		<-sc.forwardDone
	}
	if sc.warmCancel != nil {
		sc.warmCancel()
		<-sc.warmDone
	}
	if sc.replayCancel != nil {
		sc.replayCancel()
		<-sc.replayDone
		if sc.collectDone != nil {
			<-sc.collectDone
		}
	}
	if sc.strategySyncCancel != nil {
		sc.strategySyncCancel()
	}
	if sc.strategySyncDone != nil {
		<-sc.strategySyncDone
	}
	if sc.strategySyncCloser != nil {
		_ = sc.strategySyncCloser.Close()
	}
	if sc.Workers != nil {
		sc.Workers.Stop()
	}
	if sc.Queue != nil {
		_ = sc.Queue.Close()
	}
	if sc.DB != nil {
		_ = sc.DB.Close()
	}
	if sc.MarketDataDB != nil {
		_ = sc.MarketDataDB.Close()
	}
	if sc.formulaLibraryDB != nil {
		_ = sc.formulaLibraryDB.Close()
	}
}

// runnerAdapter bridges the application Service to the Pool's Runner
// port without forcing the application package to depend on
// infrastructure/worker. The infrastructure layer takes the import; the
// application keeps the same surface area.
type runnerAdapter struct {
	svc appBacktest.Service
}

func (r runnerAdapter) RunQueued(ctx context.Context, jobID int64) error {
	return r.svc.RunQueued(ctx, jobID)
}

// buildRepositories returns the repository set and the underlying *sql.DB
// (nil when running in-memory). The function never panics: any Postgres
// failure logs a warning and falls back to in-memory so a temporary DB
// outage does not take the whole service down during local development.
func buildRepositories(c config.Config) (
	backtestjob.Repository,
	domorder.Repository,
	domtrade.Repository,
	domportfolio.Repository,
	domreport.Repository,
	domexplain.Repository,
	*sql.DB,
) {
	if c.Postgres.DSN == "" {
		log.Printf("[backtest] postgres DSN empty, using in-memory repositories")
		return infraMemory.NewJobRepository(),
			infraMemory.NewOrderRepository(),
			infraMemory.NewTradeRepository(),
			infraMemory.NewPortfolioRepository(),
			infraMemory.NewReportRepository(),
			infraMemory.NewExplainRepository(),
			nil
	}

	db, err := openPostgres(c.Postgres)
	if err != nil {
		log.Printf("[backtest] warning: postgres unavailable: %v; falling back to in-memory", err)
		return infraMemory.NewJobRepository(),
			infraMemory.NewOrderRepository(),
			infraMemory.NewTradeRepository(),
			infraMemory.NewPortfolioRepository(),
			infraMemory.NewReportRepository(),
			infraMemory.NewExplainRepository(),
			nil
	}
	if c.Postgres.AutoMigrate {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := infraPg.EnsureSchema(ctx, db); err != nil {
			log.Printf("[backtest] warning: ensure schema: %v", err)
		}
	}
	log.Printf("[backtest] postgres repositories wired")
	return infraPg.NewJobRepository(db),
		infraPg.NewOrderRepository(db),
		infraPg.NewTradeRepository(db),
		infraPg.NewPortfolioRepository(db),
		infraPg.NewReportRepository(db),
		infraPg.NewExplainRepository(db),
		db
}

// openPostgres opens the connection, applies pool sizing, and pings.
func openPostgres(cfg config.PostgresConfig) (*sql.DB, error) {
	db, err := sql.Open("postgres", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if cfg.MaxOpenConns > 0 {
		db.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		db.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	db.SetConnMaxLifetime(time.Hour)

	pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return db, nil
}

// buildPublisher returns a Kafka-backed publisher when Brokers is set,
// otherwise the no-op publisher so MVP runs locally.
func buildPublisher(c config.Config) domevent.Publisher {
	if len(c.Kafka.Brokers) == 0 {
		return infraEvent.Noop{}
	}
	return infraEvent.NewKafkaPublisher(c.Kafka.Brokers)
}

// buildFormulaStack wires a minimal in-process Formula stack: lexer, parser,
// validator, optimizer, planner, and the AST evaluator. We deliberately
// skip the cache / event / log decorators here; backtest replays compile
// the same formula many times so any meaningful caching belongs at the
// EvaluatorService layer or higher, which the MVP can defer.
func buildFormulaStackWithDailyFields(dailyFields bool) (appFormula.Service, appFormula.EvaluatorService) {
	return buildFormulaStack(dailyFields, nil)
}

func buildIndicatorSource(dsn string) (formulaLibrary.IndicatorSource, *sql.DB) {
	if dsn == "" {
		return nil, nil
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Print("[backtest] invalid formula library database configuration")
		return nil, nil
	}
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	return formulaLibraryPg.NewRepository(db), db
}

func buildFormulaStack(dailyFields bool, source formulaLibrary.IndicatorSource) (appFormula.Service, appFormula.EvaluatorService) {
	funcReg := formulaInfraFunc.NewRegistry()
	varReg := formulaInfraVar.NewRegistry()
	formulaSvc := appFormula.NewService(
		formulaInfraLexer.NewLexer(),
		formulaInfraParser.NewParser(funcReg, varReg),
		formulaInfraVal.NewValidator(funcReg, varReg),
		formulaInfraOpt.NewOptimizer(),
		formulaInfraPlanner.NewPlanner(),
		funcReg,
	)
	if dailyFields {
		formulaSvc = appFormula.WithDailyFieldsCapabilities(formulaSvc)
	} else {
		formulaSvc = appFormula.WithOHLCVCapabilities(formulaSvc)
	}
	evaluator := formulaInfraEval.New(formulaInfraInd.NewLibrary(), varReg)
	evalSvc := appFormula.NewEvaluatorServiceWithIndicators(formulaSvc, evaluator, source)
	return formulaSvc, evalSvc
}

// buildStrategySync wires the Strategy events consumer + baseline
// handler. The function is forgiving: any configuration error is logged
// and the consumer is left disabled so a misconfigured Kafka broker
// list does not take the backtest service down. The returned start
// closure is invoked once the ServiceContext is built so the consumer
// only runs after the application service is ready.
func buildStrategySync(
	c config.Config,
	svc appBacktest.Service,
	marketProvider dommarket.Provider,
) (start func(), cancel context.CancelFunc, done chan struct{}, closer interface{ Close() error }, client zrpc.Client) {
	if !c.StrategySync.Enabled {
		return nil, nil, nil, nil, nil
	}
	if len(c.StrategySync.Brokers) == 0 {
		log.Printf("[backtest] strategy sync enabled but no Kafka brokers; skipping")
		return nil, nil, nil, nil, nil
	}
	clientConf, err := buildStrategyClientConf(c.StrategySync.Strategy)
	if err != nil {
		log.Printf("[backtest] strategy sync: invalid strategy client config: %v", err)
		return nil, nil, nil, nil, nil
	}
	cli, err := zrpc.NewClient(clientConf)
	if err != nil {
		log.Printf("[backtest] strategy sync: dial strategy service: %v", err)
		return nil, nil, nil, nil, nil
	}
	resolver := infraStrategySync.NewGRPCResolver(cli)

	baseline := c.StrategySync.Baseline
	handler := appStrategySync.NewBaselineHandler(appStrategySync.Config{
		Universe:       baseline.Universe,
		Lookback:       time.Duration(baseline.LookbackDays) * 24 * time.Hour,
		InitialCapital: baseline.InitialCapital,
		Benchmark:      baseline.Benchmark,
		AutoSubmit:     baseline.AutoSubmit,
		Tag:            baseline.Tag,
	}, resolver, svc, marketProvider, time.Now)

	consumer, err := infraStrategySync.NewConsumer(infraStrategySync.Config{
		Brokers: c.StrategySync.Brokers,
		Topic:   c.StrategySync.Topic,
		GroupID: c.StrategySync.GroupID,
	}, handler)
	if err != nil {
		log.Printf("[backtest] strategy sync: build consumer: %v", err)
		return nil, nil, nil, nil, cli
	}

	ctx, cancelFn := context.WithCancel(context.Background())
	doneCh := make(chan struct{})
	startFn := func() {
		go func() {
			defer close(doneCh)
			log.Printf("[backtest] strategy sync started topic=%s group=%s", c.StrategySync.Topic, c.StrategySync.GroupID)
			if err := consumer.Run(ctx); err != nil {
				log.Printf("[backtest] strategy sync stopped: %v", err)
			}
		}()
	}
	return startFn, cancelFn, doneCh, consumer, cli
}

// buildStrategyClientConf maps the slimmed-down config struct into the
// full zrpc.RpcClientConf. Direct endpoints take precedence; falling
// back to Etcd-discovered targets means MVP deployments running both
// services on a single host need only Endpoints set.
func buildStrategyClientConf(cfg config.StrategyClientConfig) (zrpc.RpcClientConf, error) {
	out := zrpc.RpcClientConf{
		Endpoints: cfg.Endpoints,
		Timeout:   cfg.Timeout,
		NonBlock:  cfg.NonBlock,
	}
	if len(cfg.Etcd.Hosts) > 0 {
		out.Etcd = discov.EtcdConf{Hosts: cfg.Etcd.Hosts, Key: cfg.Etcd.Key}
	}
	if len(out.Endpoints) == 0 && len(out.Etcd.Hosts) == 0 {
		return zrpc.RpcClientConf{}, fmt.Errorf("either Endpoints or Etcd.Hosts must be set")
	}
	return out, nil
}

// buildStandaloneResolver wires a gRPC strategy resolver when
// StrategySync is disabled but Strategy endpoints are still configured.
// This lets the gRPC CreateBacktest logic resolve formula_text without
// the full strategy-sync consumer pipeline.
func buildStandaloneResolver(c config.Config) domsync.Resolver {
	if len(c.StrategySync.Strategy.Endpoints) == 0 {
		return nil
	}
	clientConf, err := buildStrategyClientConf(c.StrategySync.Strategy)
	if err != nil {
		log.Printf("[backtest] standalone resolver: invalid strategy client config: %v", err)
		return nil
	}
	cli, err := zrpc.NewClient(clientConf)
	if err != nil {
		log.Printf("[backtest] standalone resolver: dial strategy service: %v", err)
		return nil
	}
	return infraStrategySync.NewGRPCResolver(cli)
}

// The production stack runs one systemd instance per host. A heartbeat
// failure must not block the dispatcher or consume the worker leases.
func (sc *ServiceContext) recordSlots(ctx context.Context) {
	instance := sc.Config.Queue.Instance
	if instance == "" {
		instance = "backtest"
	}
	if !regexp.MustCompile("^[a-z][a-z0-9_-]{0,31}$").MatchString(instance) {
		log.Print("[backtest] invalid instance label")
		return
	}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		configured, active := sc.Workers.Slots()
		sample, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := sc.DB.ExecContext(sample, `INSERT INTO backtest_worker_health VALUES ($3,$1,$2,clock_timestamp())
 ON CONFLICT(instance) DO UPDATE SET configured=excluded.configured,active=excluded.active,seen=excluded.seen`, configured, active, instance)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Print("[backtest] slot telemetry unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
