## 实现版本与范围

2026-12-29。第一代隔离分支 codex/unify-market-dashboard-dates-1。后端 8c7ac1aeb763eba97e35b36744eeabbd32b5de4b，前端 0a6b3445eca86abdda095b40e28c0bb430159b60。无推送或生产操作。

## 任务 1.1 · D1 · AC-2.1、AC-2.2、AC-2.3

用独立 PostgreSQL 16 空库 ql_market_dates_test 设置 MARKET_DATES_TEST_DSN。执行 go test -v -count=1 -run '^TestDashboardTradingDates$' ./app/market/infrastructure/postgres/market_ingest。

- Red  原有查询在 13 项中失败 5 项，股票日 28 日覆盖板块 29 日、详情 24 日、不存在的代码、ETF 25 日与筛选空结果。
- Green  仅替换 Dashboard.Sectors、Sector 与 ETFs 的默认选日。复跑通过 13 项，指定日期与空值维持原契约。
- 回归  补全 MARKET_INGEST_TEST_DSN、CHART_MONTH_TEST_DSN、CHART_WINDOW_TEST_DSN 独立库后运行 go test -v -count=1 ./app/market/infrastructure/postgres/market_ingest，通过 18 个顶层测试，无跳过。go vet 同包、gofmt -l 和 git diff --check 正常。容器自动关闭。

## 任务 2.1 · D2 · AC-2.1、AC-2.2、AC-2.3

在前端工作树 npm ci --offline --no-audit --no-fund，使用 node --test --test-reporter=spec scripts/market-overview-date.browser.mjs。

- Red  原 10 项通过，新增 7 项都出现日期断言失败。360/656/1280px 下 7 个看板在收盘日已到达后仍为空。
- Green  将概览查询归入当前看板，各看板传入自身快照并复用 renderPage。显示值以已有 date 为先，不改查询键或普通导航日期。17/17 通过。
- 回归  补充“上一页请求晚于切页完成”的手机用例，VITE_MARKET_BREADTH=true node --test --test-reporter=spec --test-name-pattern="delayed previous|other market views|late fund" scripts/market-overview-date.browser.mjs 通过 4/4。npm run lint、tsc --noEmit、增补后 eslint 脚本和 git diff --check 通过。正式复验将在导出目录完整运行。
