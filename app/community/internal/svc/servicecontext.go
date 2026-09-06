package svc

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/lib/pq"

	appCommunity "github.com/agoXQ/QuantLab/app/community/application/community"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	domReaction "github.com/agoXQ/QuantLab/app/community/domain/reaction"
	infraMemory "github.com/agoXQ/QuantLab/app/community/infrastructure/repository/memory"
	infraPg "github.com/agoXQ/QuantLab/app/community/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/community/internal/config"
)

type ServiceContext struct {
	Config       config.Config
	CommunitySvc appCommunity.Service
	DB           *sql.DB
}

func NewServiceContext(c config.Config) *ServiceContext {
	contents, comments, reactions, db := buildRepositories(c)
	return &ServiceContext{
		Config: c,
		CommunitySvc: appCommunity.NewService(appCommunity.Dependencies{
			Contents:  contents,
			Comments:  comments,
			Reactions: reactions,
		}),
		DB: db,
	}
}

func (sc *ServiceContext) Close() {
	if sc == nil || sc.DB == nil {
		return
	}
	_ = sc.DB.Close()
}

func buildRepositories(c config.Config) (
	domContent.Repository,
	domComment.Repository,
	domReaction.Repository,
	*sql.DB,
) {
	if c.Postgres.DSN == "" {
		log.Printf("[community] postgres DSN empty, using in-memory repositories")
		repo := infraMemory.NewRepository()
		return repo, repo, repo, nil
	}
	db, err := openPostgres(c.Postgres)
	if err != nil {
		log.Printf("[community] warning: postgres unavailable: %v; falling back to in-memory", err)
		repo := infraMemory.NewRepository()
		return repo, repo, repo, nil
	}
	if c.Postgres.AutoMigrate {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := infraPg.EnsureSchema(ctx, db); err != nil {
			log.Printf("[community] warning: ensure schema: %v", err)
		}
	}
	log.Printf("[community] postgres repository wired")
	repo := infraPg.NewRepository(db)
	return repo, repo, repo, db
}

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
