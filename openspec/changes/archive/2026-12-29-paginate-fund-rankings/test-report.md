# 资金榜分页测试报告

## 环境与版本

2026-12-29。四个分类的净流入榜与净流出榜均可浏览到最后一条。10 个验收场景全部通过，等待用户验收以下版本。未推送或发布。

| 仓库 | 已确认基线 | 实测提交 | Git 树 | 测试 / 构建运行编号 |
| --- | --- | --- | --- | --- |
| QuantLab 第 2 代 | `9b496c389adbfc652bd3bed47db53b5ca7a160d4` | `d7f55928af4c3ed70d684aaea8fdfe00de1f5730` | `e91c931dee075d3812235201b02a4e5e95a8b039` | 3 / 4 |
| QuantLab-FE 第 2 代 | `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a` | `887c01c172367b43256f29e4f1cdbd106b032ba6` | `5361b3d834d73977309e03e073214b04381b8d70` | 7 / 8 |

每仓使用两次独立导出，提交、树和复核摘要分别相同。[绑定与导出记录](isolation.json)保留具体路径。开发期的[测试驱动记录](coding.md)及[基线变更决定](review.md)另列。[上次用户验收](test-report-accepted-1.md)对应 a9c7ec0 和 8dbd7db，原决定不适用于本轮提交。前端源码相对上轮只增加一行测试等待，生产构建显式开启市场宽度。

- macOS arm64，Go 1.25.0，临时 PostgreSQL 16.16。资金榜、仓储、图表、月线使用独立测试库和合成数据。测试完成后已关闭临时容器。Go 依赖文件摘要见[测试](evidence/prod-be-test.txt)与[构建](evidence/prod-be-build.txt)开头。
- Node 26.9.0，npm 11.19.1，TypeScript 5.9.3，Vite 7.3.5，Playwright 1.61.0 和本机 Chromium。两次离线安装的 package-lock.json SHA-256 均为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。npm 提示 esbuild 和 fsevents 的安装脚本授权配置，未改安全配置，测试与构建正常。
- 打包后模拟登录预览，均为演示数据。[656 × 665 流入第 2 页](evidence/release-656.png) · [同尺寸流出末页](evidence/release-outflow.png) · [桌面两栏](evidence/release-1280.png) · [375 像素宽](evidence/release-375.png)。

## AC、场景、命令、预期、实测、结论与证据

按[原规格](specs/fund-ranking-pagination/spec.md)核对。A 为后端与数据库，B 为浏览器操作，C 为前后端联调，D 为打包后的日期跨页检查。

| 场景 | 预期 | 实测 | 结论 |
| --- | --- | --- | --- |
| AC-1.1 完整列表 | 两边都能看到第 13 名和末条 | 23 条分 10、10、3，13 条分 10、3。两榜标题显示各自总数，联调均看到第 13 名 | A B C 通过 |
| AC-1.1 四类同一规则 | 按正负分榜，绝对值降序，同额代码升序 | 行业、概念、地域、个股各两个方向逐页比对。跨页同额顺序稳定，无零值、空值、重复或遗漏。前 12 条与旧接口一致 | A B 通过 |
| AC-1.1 边界 | 每页 10 条，首末页有边界 | 9、10 条无翻页，11 至 13 条末页分别 1 至 3 条。首尾按钮正确禁用。最大页码无溢出，非法页码被拒绝 | A B 通过 |
| AC-1.2 独立翻页 | 不动另一榜和大盘 | 首次按汇总实际日期各查一榜，翻页仅查目标榜。流入第 2 页与流出第 3 页可同时保留 | B 通过 |
| AC-1.2 切换分类 | 双榜重置，保留日期 | 从概念切到个股后两榜均回首页，旧分类迟到响应无污染 | B 通过 |
| AC-1.2 切换交易日 | 日期框或趋势图选日后保留分类、重置页码 | 两种入口均按新日期回首页。全景默认日 12 月 29 日未覆盖资金收盘日 12 月 28 日，手选 12 月 24 日跨页保留，恢复最新后两榜回首页 | B D 通过 |
| AC-1.2 窄屏与详情 | 两组控件可用，链接带实际日 | 桌面并排，656 × 665 上下排列，登录后底栏未挡住按钮。后续页板块、股票可打开对应日详情并返回 | B 通过 |
| AC-1.3 单向无记录 | 只在空的一边显示 0 条 | 正负方向分别验证。空榜有对应提示，不提供翻页，另一边可浏览 | A B 通过 |
| AC-1.3 同步未完成 | 区分缺失和上次成功数据 | 缺失不误报零条，无交易日不发榜单请求。失败后有历史成功数据时保留记录和提示 | A B 通过 |
| AC-1.3 翻页重试 | 加载、错误和重试限定在当前榜 | 延迟后 503 仅该榜提示重试，恢复后四项条件未变。总数缩小时跳到最新末页，不使用错误缓存 | A B 通过 |

### A 与 C　行情、网关与联调

[后端结果](evidence/prod-be-test.txt)包括行情与网关 6 个专项测试、四类双向 8 组子用例、行情服务与网关回归、仓储全部 17 项和 go vet。首轮即为图表、月线和仓储分别设置空库，无跳过。[跨仓结果](evidence/release-chain.txt)通过本机 PostgreSQL、Market gRPC、真实网关和 Chromium 核对两榜总数和第 13 名，使用前端运行 7。监控 Go 测试通过。考虑当前线上行情程序单独交付的时间，[另行复验的 27 项仓储测试](evidence/release-market.txt)全部通过。

从后端测试导出执行。使用一次性空库设置 MARKET_INGEST_TEST_DSN，仓储回归改用另一空库并另设 CHART_WINDOW_TEST_DSN、CHART_MONTH_TEST_DSN，联调切回资金榜测试库。最后的仓储专项另设 COVERAGE_SCAN_TEST_DSN。无生产数据。

```sh
GIN_MODE=release go test -count=1 -v -run '^TestFundRankings(Validation|RPC|InvalidPage|Routing|Errors|ExistingRoutes)$' ./app/market/internal/server ./app/gateway/interfaces/handler
go test -count=1 ./app/market/internal/server ./app/gateway/...
go test -count=1 -v ./app/market/infrastructure/postgres/market_ingest
go vet ./app/market/internal/server ./app/market/infrastructure/postgres/market_ingest ./app/market/pb ./app/gateway/interfaces/handler
FUND_RANKINGS_FE=/Users/agoxq/.codex/devflow-runs/paginate-fund-rankings/QuantLab-FE-887c01c-7-test go test -count=1 -v -run '^TestFundRankingsBrowserRPC$' ./app/market/internal/server
go test -count=1 ./app/ops/...
go test -count=1 -v -run '^(TestCoveragePackedSlices|TestCoveragePackedGuard|TestCoveragePackedRevision|TestCoverageSizes|TestCoveragePackedPlan|TestCoveragePartialFailure|TestCoverageCursorFailure|TestCoveragePackedSettings|TestCoverageOneReducer|TestCoverageRawEquivalent|TestCoverageRawCancel|TestCoverageRawSlots|TestCoverageSource|TestCoverageRawReservation|TestCoverageRawBudget|TestCoverageRawBudgetFallback|TestDailyWindowQuery|TestDailyWindowPlan|TestDailyWindowBounds|TestDailyWindowErrors|TestClipOpeningPreservesTupleOrder|TestRawDailyProofAndPlan|TestRawDailyOmittedColumns|TestRawDailyStreamErrors|TestWarmLimitMemory|TestCompactExact|TestWarmSQLParity)$' ./app/market/infrastructure/postgres
```

[首末页计划](evidence/plan.txt)沿用同一 SQL 的开发期证据。5,203 条样本的首末页分别返回 10 和 3 条，单次执行 2.542、2.668 毫秒。未做生产并发压测。

### B 与 D　浏览器与打包后验证

[前端运行 7](evidence/release-fe-test.txt)的 TypeScript、全仓 ESLint 通过，资金榜 11 项、市场宽度 7 项、开关各 10 项全景日期测试共 38 项通过，无跳过。运行 8 的构建后检查另有 4 项通过。

```sh
node --version
npm --version
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
./node_modules/.bin/tsc --noEmit
npm run lint
node --test scripts/fund-rankings.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
VITE_MARKET_BREADTH=false node --test scripts/market-overview-date.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/market-overview-date.browser.mjs
```

构建在同一提交的独立导出目录分别执行。制品 SHA-256 和文件清单已[核验](evidence/verified-packages.txt)。

```sh
# QuantLab 运行 4
go version
shasum -a 256 go.mod go.sum go.work go.work.sum
mkdir -p out
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o out/market ./app/market
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o out/gateway ./app/gateway
COPYFILE_DISABLE=1 tar -czf fund-services.tar.gz -C out market gateway
file out/market out/gateway
shasum -a 256 fund-services.tar.gz out/market out/gateway
# QuantLab-FE 运行 8
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
VITE_MARKET_BREADTH=true npm run build
COPYFILE_DISABLE=1 tar -czf fund-web.tar.gz -C dist .
shasum -a 256 fund-web.tar.gz
```

| 包及构建日志 | SHA-256 | 结果 |
| --- | --- | --- |
| [fund-services.tar.gz](evidence/prod-be-build.txt) | `f20132529e86181decacf410e1f41531a5cbc72cbccdf4bfcf3e100a38a32c26` | 两个静态 Linux amd64 文件均与原验收时程序字节一致，独立构建新包 |
| [fund-web.tar.gz](evidence/release-fe-build.txt) | `a3f6eba1438c0c888dc690618e73bf1b6b9b23a4c8d93c76b251e2ab98fd3303` | 113 个文件与 dist 一致，宽度开关已启用 |

[解包后的三组演练](evidence/release-webcheck.txt)全部在本机运行。656 和 1280 两档都能在市场全景看到市场宽度和正确日期，进入资金页、翻阅两边第 13 名、刷新、手选跨页与恢复最新均通过。旧版 7e7b1b1 的本地 113 项已对照交付清单。模拟旧标签延后加载、使用新版和刷新、回切后再刷新均符合预期，无页面异常。

```sh
export WEB_DIST="$(mktemp -d /private/tmp/ql-fund-rankings-1229/package.XXXXXX)"
tar -xzf fund-web.tar.gz -C "$WEB_DIST"
diff -qr "$WEB_DIST" dist
echo "$WEB_DIST"
stat -f 'volume=%d inode=%i' "$WEB_DIST"
node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/paginate-fund-rankings/evidence/web-release-check.mjs
node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/paginate-fund-rankings/evidence/cross-date.mjs
node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/paginate-fund-rankings/evidence/rehearse.mjs
```

## 遗留风险及复验

- 原验收包运行 4 的[市场宽度缺失](evidence/release-red.txt)已由生产构建开关修复。源码测试覆盖不能替代对解包后的验证。
- [运行 5](evidence/fe-5-failure.txt)在 MA20 控件出现前计数失败。已[独立复现](evidence/ma20-red.txt)并等待控件可见后执行原断言，[单项与 7 项回归](evidence/ma20-green.txt)通过。未采用运行 5、6 的输出。最新测试与构建均基于 887c01c。
- 静态检查首次将分段拼接的资金路径误当成带前导斜线的单一字面量，已校正为检查同源 API、行情前缀和相对路径，浏览器另核验完整请求。保留旧客户端所需的前 12 名摘要，首次打开多两个并行查询。线上新版本冒烟、实际备份及生产回切均未执行。
