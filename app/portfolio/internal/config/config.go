package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	StrategyPort int `json:",default=8084"`
	zrpc.RpcServerConf
	Postgres struct {
		DSN          string
		MaxOpenConns int  `json:",default=4"`
		MaxIdleConns int  `json:",default=1"`
		AutoMigrate  bool `json:",default=true"`
	}
}
