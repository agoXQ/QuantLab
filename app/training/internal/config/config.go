package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	HttpPort   int              `json:",default=8103"`
	Postgres   PostgresConfig   `json:",optional"`
	MarketData MarketDataConfig `json:",optional"`
	Formula    FormulaConfig    `json:",optional"`
	Strategy   ClientConfig     `json:",optional"`
	Kafka      KafkaConfig      `json:",optional"`
}

type PostgresConfig struct {
	DSN          string `json:",optional"`
	MaxOpenConns int    `json:",default=10"`
	MaxIdleConns int    `json:",default=2"`
	AutoMigrate  bool   `json:",default=true"`
	Required     bool   `json:",default=true"`
}

type MarketDataConfig struct {
	Mode     string `json:",default=sample"`
	DSN      string `json:",optional"`
	Endpoint string `json:",optional"`
}

type FormulaConfig struct {
	Mode          string `json:",default=http"`
	Endpoint      string `json:",optional"`
	HTTPAddr      string `json:",optional"`
	HTTPTimeoutMS int64  `json:",default=60000"`
}

type ClientConfig struct {
	Endpoints []string `json:",optional"`
	Timeout   int64    `json:",default=2000"`
	NonBlock  bool     `json:",default=true"`
}

type KafkaConfig struct {
	Brokers []string `json:",optional"`
}
