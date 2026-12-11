package config

import "github.com/zeromicro/go-zero/zrpc"

type Config struct {
	zrpc.RpcServerConf
	Postgres struct {
		DSN          string
		MaxOpenConns int  `json:",default=4"`
		MaxIdleConns int  `json:",default=1"`
		AutoMigrate  bool `json:",default=true"`
	}
}
