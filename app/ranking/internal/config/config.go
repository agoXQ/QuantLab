package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	Postgres         PostgresConfig `json:",optional"`
	TrainingPostgres PostgresConfig `json:",optional"`
}

// PostgresConfig points ranking at the backtest database. Rankings are
// read-only projections over completed backtest reports, so the service only
// needs a lightweight database handle and never owns schema migrations.
type PostgresConfig struct {
	DSN          string `json:",optional"`
	MaxOpenConns int    `json:",default=10"`
	MaxIdleConns int    `json:",default=2"`
}
