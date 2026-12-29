# 资金榜分页测试报告

## 环境与版本

2026-12-29。四个分类的净流入榜与净流出榜均可浏览到最后一条。10 个验收场景全部通过，等待用户验收以下版本。未推送或发布。

| 仓库 | 已确认基线 | 实测提交 | Git 树 | 测试 / 构建运行编号 |
| --- | --- | --- | --- | --- |
| QuantLab 第 1 代 | `bfb589ddb37e7ed9ae2f6795723a691185ea3dfc` | `a9c7ec0f783a5c6ac0acb7210a06bff1e0fda05e` | `a8d62c413e78948335973c5374562c6c84d8fd6e` | 1 / 2 |
| QuantLab-FE 第 2 代 | `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a` | `8dbd7db79e39ff2c4f3a21f9bd9d73b55c4e9cd9` | `721fa7707ed8cca4e70526d7190d082574fd2460` | 3 / 4 |

每仓使用两次独立导出，提交、树和复核摘要分别相同。[绑定与导出记录](isolation.json)保留具体路径。开发期的[测试驱动记录](coding.md)及[基线变更决定](review.md)另列。初代前端 `cc7a123` 的[测试](evidence/fe-test.txt)、[联调](evidence/chain.txt)和[构建](evidence/fe-build.txt)只保留为历史。

- macOS arm64，Go 1.25.0，临时 PostgreSQL 16.16。资金榜、仓储、图表、月线使用独立测试库和合成数据。测试完成后已关闭临时容器。Go 依赖文件摘要见[测试](evidence/be-test.txt)与[构建](evidence/be-build.txt)开头。
- Node 26.9.0，npm 11.19.1，TypeScript 5.9.3，Vite 7.3.5，Playwright 1.61.0 和本机 Chromium。两次离线安装的 package-lock.json SHA-256 均为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。npm 提示 esbuild 和 fsevents 的安装脚本授权配置，未改安全配置，测试与构建正常。
- 打包后模拟登录预览，均为演示数据。[656 × 665 流入第 2 页](evidence/candidate-656.png) · [同尺寸流出末页](evidence/candidate-outflow.png) · [桌面两栏](evidence/candidate-1280.png) · [375 像素宽](evidence/candidate-375.png)。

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

### A 与 C　后端、仓储与联调

[行情、网关及参数与兼容测试](evidence/be-test.txt)中 6 个专项测试及 8 个分类方向子用例通过，相关包回归与 go vet 通过。第一次仓储运行有 5 个图表和月线用例缺少可选数据源。另设三套空库重跑，[全部 17 项通过，零跳过](evidence/be-repo.txt)。[联调](evidence/chain2.txt)使用浏览器、真实 HTTP 网关、Market gRPC 以及测试数据库，前端指向第 3 次导出。

按运行分别配置 MARKET_INGEST_TEST_DSN，仓储完整复跑另设 CHART_WINDOW_TEST_DSN 和 CHART_MONTH_TEST_DSN。首次及重复执行仓储包都单独建空库。下列命令从后端测试导出根执行。

```sh
GIN_MODE=release go test -count=1 -v -run '^TestFundRankings(Validation|RPC|InvalidPage|Routing|Errors|ExistingRoutes)$' ./app/market/internal/server ./app/gateway/interfaces/handler
go test -count=1 ./app/market/internal/server ./app/gateway/...
go test -count=1 -v ./app/market/infrastructure/postgres/market_ingest
go vet ./app/market/internal/server ./app/market/infrastructure/postgres/market_ingest ./app/market/pb ./app/gateway/interfaces/handler
FUND_RANKINGS_FE=/Users/agoxq/.codex/devflow-runs/paginate-fund-rankings/QuantLab-FE-8dbd7db-3-test go test -count=1 -v -run '^TestFundRankingsBrowserRPC$' ./app/market/internal/server
```

[个股执行计划](evidence/plan.txt)为开发阶段同一查询的本机事务样本，5,203 条中第 1 页 10 条，第 521 页 3 条。单次执行为 2.542 和 2.668 毫秒，仅核对结果与查询计划，未测生产并发或延迟分位数。

### B 与 D　前端及构建

[前端测试](evidence/fe2-test.txt)的类型检查、变更文件 ESLint 和 38 次浏览器测试均通过，含资金榜 11 项、市场宽度 7 项、全景日期开关两种配置各 10 项。构建时另有 4 项浏览器检查通过。

```sh
node --version
npm --version
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
./node_modules/.bin/tsc --noEmit
./node_modules/.bin/eslint src/api/marketDashboard.ts src/pages/MarketFunds.tsx scripts/fund-rankings.browser.mjs
node --test scripts/fund-rankings.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
VITE_MARKET_BREADTH=false node --test scripts/market-overview-date.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/market-overview-date.browser.mjs
```

两仓各自在构建导出根执行以下命令。构建结果在对应运行目录保留。

```sh
# QuantLab，运行 2
go version
shasum -a 256 go.mod go.sum go.work go.work.sum
mkdir -p out
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o out/market ./app/market
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o out/gateway ./app/gateway
tar -czf fund-services.tar.gz -C out market gateway
file out/market out/gateway
shasum -a 256 fund-services.tar.gz out/market out/gateway
# QuantLab-FE，运行 4
shasum -a 256 package-lock.json
npm ci --offline --no-audit --no-fund
npm run build
tar -czf fund-web.tar.gz -C dist .
shasum -a 256 fund-web.tar.gz
```

| 制品 | SHA-256 | 复核 |
| --- | --- | --- |
| [fund-services.tar.gz](evidence/be-build.txt) | `cbe4fbea081c799c32bab64184e842f67030220734c62177b36a8c23c8e21caa` | 包内 market 和 gateway 均为 Linux amd64 静态文件，提取后的两个摘要与独立构建一致 |
| [fund-web.tar.gz](evidence/fe2-build.txt) | `9581c06951f2df36045599d6c824f2d6056b12fa87ad4404a3f6c123cfa9b42a` | 解压逐文件比对 dist 无差异，[跨页检查](evidence/web-final-verify.txt)两种屏宽各连续通过两次 |

D 使用[补充检查脚本](evidence/cross-date.mjs)，在前端构建目录运行。

```sh
export WEB_DIST="$(mktemp -d /private/tmp/ql-fund-rankings-1229/package.XXXXXX)"
tar -xzf fund-web.tar.gz -C "$WEB_DIST"
diff -qr "$WEB_DIST" dist
node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/paginate-fund-rankings/evidence/cross-date.mjs
node --input-type=module < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/paginate-fund-rankings/evidence/cross-date.mjs
```

## 遗留风险及复验

- 首次开发时遇到[共享测试库重复写入](evidence/regress-20.txt)，切换到单独空库后[回归通过](evidence/regress-dev.txt)。第二代基线先复现[前 12 的旧行为](evidence/date-red.txt)，迁入四文件后[复验通过](evidence/date-green.txt)。
- 跨页补测[第一次超时](evidence/cross-first.txt)。浏览器地址已切换，旧日期框尚未卸载，输入实际落到资金页。脚本改为等待全景选中和收盘日可见后再填写，原断言不变。[构建目录复验](evidence/cross2-retest.txt)及解包复验均通过。未改变产品代码。
- 既有汇总接口保留前 12 名摘要以兼容旧客户端。新页面每次首次打开多两次单榜查询，翻页按需取一榜。本次为本地专项与相邻回归，未访问生产业务数据或执行发布。后续如需交付，先核验实际环境基线，再按行情、网关、前端顺序验证。
