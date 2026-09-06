// Package config defines the Community Service configuration.
package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	Postgres PostgresConfig `json:",optional"`
}

type PostgresConfig struct {
	DSN          string `json:",optional"`
	MaxOpenConns int    `json:",default=10"`
	MaxIdleConns int    `json:",default=2"`
	AutoMigrate  bool   `json:",default=true"`
}
