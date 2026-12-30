# 复验记录与命令

## 来源与隔离

- 原始用例预期见 [expectations.md](expectations.md)。生产应用等价关系见 [baseline.md](baseline.md)。使用保留版本 6aff86d 与 retained-v2。所有工作区、试合目录及运行副本均位于用户持久目录。工作树上只提交缺陷修正，在整合目录暂存试合，测试与构建仅使用冻结树的独立导出。未推送或写入生产。
- `devflow release --action <动作> --root <目标绑定目录> --change-root /Users/agoxq/Documents/Project/QuantLab --change scope-filter-to-strategy-run --input <输入> --json`。试合另给全新 --path，导出给 --release 和全新 --path。各动作 JSON 中保留来源与计划，含 out 的文件为输出。BE6、FE4 的 test 和 build 输入分别复用同目标的 QuantLab、QuantLab-FE 对应 purpose 文件。运行编号、提交、树和绝对路径见 out-test 和 out-build。
- 本地日志目录为 `/Users/agoxq/.devflow/test-runs/filter-1231-01`。Go 1.25.0，Node 26.9.0，PostgreSQL 16 Alpine 隔离容器，回环端口 55484 和 55485，临时库按测试组拆分。对照场景仅通过进程内环境提供规则输入，不在版本库写入用户公式和回测数据。前端使用独立 npm ci --offline --no-audit --no-fund，VITE_MARKET_BREADTH=true，Playwright Chromium。构建与测试分别校验 go.mod、go.sum、go.work、go.work.sum、package-lock.json。

## 原始失败及处理

1. 首次导出关闭 Go Workspace，pgx 依赖校验不能解析。行情测试库名称没有匹配夹具。前端先执行了依赖 dist 的站点检查，首页 404。初次日志 backend.jsonl、vet.log、fe-unit.log。改用原仓 go.work、指定的空 ql_market_dates_test 和先构建后测试的全新副本。
2. 后端 5c150f4e 的 TestSharedBatchFaults 无指数版本时返回错误码不符且明细为空。backend2.jsonl、batch-red.log 保留失败。3ceb5b20 保留原主码，明细给出所需区间与指数。batch-green.log、batch-svc.log 与最终批量测试复验。
3. 后端 911fef5f 的 TestPostgres_TDXSecurityHistoryAndST 发现目录回退仅在上市首日生效。postgres.jsonl、names-red.log 保留失败。cff3f5eb 改为上市区间内、同一交易日、可见且不冲突。names-repeat.log 验证精确可见时刻、跨日隔离和同库重复。开发时复用旧库同证券和已停止端口的运行均不计通过，后续换为独立证券、新库和正确端口。最终再次跑全套。
4. 后端 92630e5b 的附加 integration 标签 TestResearchRun 保留了上市起点旧断言，it4.jsonl 记录输入起点与结果。e3bfbd4b 只改用例，校验新模式、起点、预热日及可提交，另加 EMA 保留原拒绝及补齐断言。research-1.log 及最终 it7native.jsonl 复验。早期 trial4-delist 未启用标签无匹配用例，最终以带标签的浏览器执行为准。
5. 前端初版包含已合入的个人公式。第 02 批切换后重新核对主站、发布结果及 devflow 记录。原候选和过期范围不再用于请求验收。旧静态页面与当前站点的入口摘要见 observed1、observed14。

6. 附加性能检查的旧订单投影缺少结算列。4f543cfd 同步更新两侧投影并拆分子测试。MCP_PLAN_PROBE=1 时独立复核十万行成交分页的执行计划，主干原始查询也未能限制扫描量，见 plan-baseline.log。保留原断言。
7. 个人公式交付归档使后端主干前进，重新试合为 BE6，再次构建并复跑。多轮临时库使测试 PostgreSQL 的 tmpfs 空间不足，scale7.log 记录环境失败。使用独立新容器和专用角色重新运行压测及跨仓验证。

8. 构建后同一进程继承 Linux 交叉编译变量，it7.jsonl、itMCP7.jsonl、probe7.log 记录 exec format error。重新启动本地原生测试进程，使用新库，结果见带 native 后缀的日志。另一次误用目录的前端命令未启动测试，在 FE4-test 中用 BE6 夹具复测。

## 最终执行

### 后端

- 在 BE6-test，GOPROXY=off，GOWORK 指向该目录的 go.work。执行 `go test -json -count=1 -p 1 ./pkg/replaydata ./app/{backtest,formula,strategy,gateway,market,mcp}/... ./cmd/{market-backfill,market-sync,correct-suspension}/...` 和同范围 go vet，日志 backend7.jsonl、vet7.log。设置 QL41_PG、QL_TEST_PG、MCP_TEST_DSN、MARKET_DATES_TEST_DSN、COVERAGE_SCAN_TEST_DSN、FILTER_TEST_DSN 和 FORWARD_TEST_DSN。回归结果按顶层测试计算，子测试另在原日志。
- 在独立数据库启用策略、回测、公式发布、板块、名称、账号、公司行为、横截面、研究摘要与删除相关 DSN。执行 `go test -p 2 -count=1 -json ./app/{strategy/tests,backtest/tests,backtest/infrastructure/repository/postgres,backtest/internal/logic,formula/tests,formula/infrastructure/dataport,market/infrastructure/postgres/market_ingest} -run 'TestResearchSummaries|TestDeletionPostgres|TestPostgres_|TestOriginalReplay|TestScreenReferencePublication|TestAdmission|TestDailyPublicationVisibilityCoverageAndRollback'`，另跑 TestDatedName、TestSZSENameProjection。日志 postgres7.jsonl、names7.jsonl。设置 REPLAY_TEST_DSN 分库运行 TestVerifiedHistorySQL、TestSupplement。通过 QL_RUN_FIXTURE 另跑 TestRunParity 等五组对照，scripts/check-filter-resume.sh 使用 -race。摘要 BE6-parity.log、BE6-race.log。
- `go test -timeout=300s -json -p 1 -tags integration -count=1 ./app/backtest/{internal/server,tests} ./app/strategy/tests -run '^Test(Research.*|PrivateAtomic|PrivateCommandStorage|ReleaseUnusedPreview|ReadPathTradingTrace|ReplayWindowDifferential|DelistingHTTP|EvidencePlans|EvidenceProbeWiring)$'`。另在独立库执行 `go test -json -p 1 -tags integration -count=1 ./app/mcp/{infrastructure/oauth,interfaces/control,interfaces/transport}`，日志 it7native.jsonl、itMCP7native.jsonl。
- 负载按 linux/arm64 编译 svc 测试程序，容器 memory 和 memory-swap 均为 1g，GOMEMLIMIT=740MiB、GOMAXPROCS=4，独立 PostgreSQL 容器。执行 TestForwardHistoryMarketScale。scale7-clean.log 最后三行依次为 cgroup memory.peak 字节、退出状态、该测试窗口开启 SQL 日志的专用角色产生的 statement 与 execute 记录数，含建库和清理。preview-timing.txt 为接口冷热耗时。
- BE6-build 使用 GOWORK=off GOPROXY=off CGO_ENABLED=0 GOOS=linux GOARCH=amd64，执行 `go build -p 4 -mod=readonly -trimpath -ldflags='-s -w' -o bundle/bin/ ./app/{backtest,formula,strategy,gateway,market,mcp} ./cmd/{market-backfill,market-sync,correct-suspension}`。一并打包 0007、0008 和四组 systemd 单元。BE6-backend.sha256 记录逐文件摘要。构建只含交付文件，未运行部署脚本。

- 补充数据库环境运行 go test -tags integration，场景为 PlanPostgres、ResearchPaging、PublishedFormulaFieldsKeepSnapshotAndCutoff、DailyPublicationKeepsCommittedRevisions、HistoricalDayReplacementIsAtomic、PublicationGuard、ResearchCalendarAndAdjustedReturns。独立重跑 TestScreenTradingDateDB 及两仓储的 TestPlanPostgres，见 extra7.jsonl、dates7.jsonl、plan7.jsonl。另以 MCP_PLAN_PROBE=1 单跑 go test -count=1 -timeout 210s -tags integration -v ./app/backtest/internal/server -run '^TestEvidencePlans$'，与主干相同输入对照。

### 前端与跨仓

- FE4-test 离线安装，先 vite build，接着 npm run lint、node --test --test-concurrency=3 scripts/*.test.mjs。Vite preview 绑定 127.0.0.1。运行 `node --test --test-concurrency=2 scripts/{forward,settlement,personal-formulas,formula-library-state,training-records,studio,formula-profile}.browser.mjs`。对照 fixtures/compatibility.mjs 与 fixtures/upgrade.mjs。复用个人公式旧版数据脚本，原文件来源见 fixture-sources.sha256，旧版浏览器输入为 926455ab 的 store，使用 BE6-test 及 fixtures/library.go 编译内存公式服务。
- 在 BE6-test 对接 FE4-test 静态预览，分别以 FORWARD_BROWSER_TEST、QL_REPORT_BROWSER、MCP_BROWSER_ROOT 指向本次网页测试导出，执行 TestForwardHTTP、带 integration 标签的 TestDelistingHTTP 和 TestSaveRecovery。仅使用本地服务和隔离账号。
- FE4-build 另行离线安装，执行 npm run build，包含 TypeScript、Vite 及 5 项发布目录浏览器检查。对照 test 与 build 的 dist 原始内容，COPYFILE_DISABLE=1 tar 打包。构建包仅作测试和验收证据。


- FE4 浏览器兼容及升级用例使用 BE5 的本地公式夹具，BE6 仅继承归档文档变化。两次交付文件逐项 SHA256 一致。独立目录编译的夹具二进制摘要不同，重新用 BE6 夹具运行，最终采用 FE4-BE6-compatibility.log 和 FE4-BE6-upgrade.log。最终跨仓实连结果以 linked6-*.log 为准。
