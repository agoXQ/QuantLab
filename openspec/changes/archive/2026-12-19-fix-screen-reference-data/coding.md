# 2026-12-19 Formula
## 1.1
本地独立 PostgreSQL 16，FORMULA_PUBLICATION_TEST_DSN 指向临时库。go test ./app/formula/infrastructure/dataport -run TestScreenReferencePublication -count=1 首次失败 missing published reference reader。按数据集最新可见修订和对象代码批量加载，区分停牌、缺口、迟发。go test ./app/formula/infrastructure/dataport -count=1 通过。
## 1.2
go test ./app/formula/tests -run TestScreenReferenceHTTP -count=1 首次两式 HTTP 400 REFERENCE_UNVERIFIED，读取 0 次。Screen 请求标记、固定日线快照、去重引用并复用对齐逻辑。编辑中途一次构建缺 Screen 字段，补齐后原命令通过。普通选股不查引用。
## 回归
go test -count=1 ./app/formula/... ./app/backtest/... 和 go vet ./app/formula/... ./app/backtest/... 均退出 0，日志 /private/tmp/ql-ref-1219-reg.log。候选 b909f36a2542bd31f9a03a007e9df044999d4e69。
