# 多副图与行情看板验收报告

## 环境与版本

2026-12-14，Apple M5，Darwin arm64，Go 1.25.0，PostgreSQL 16 / TimescaleDB 2.19.0，Node 26.9.0，Vite 7.3.5，Playwright 1.61.0，Chromium 149.0.7827.55。使用本地隔离库与合成行情。两仓各自的测试 run 1 和构建 run 2 独立导出，提交、树及复核摘要一致。以下基线仅为开发绑定，生产部署前另行核对真实版本。

### QuantLab

- 提交 89d59990bb3e1dc2e3f67139c49cb7924878f042，开发基线 a10712ab82c81aec9be718222cdbb57efa93e9b2
- 测试目录 /private/tmp/add-chart-subpanes-QuantLab-89d5999-test-01
- 构建制品 /private/tmp/add-chart-subpanes-QuantLab-89d5999-build-01/services.tar.gz
- SHA-256 4742b91cba62b065516df79a8bbb7021f1a72e3608211a695f4cc5c7426ffafb
- go.sum SHA-256 3f28ece6e588e2455e73e4a4ccb1f52cc05a0208fc22fc94038102f3c437de70

```sh
go test -v -count=1 ./cmd/market-backfill ./app/market/internal/server ./app/training/internal/server ./app/gateway/interfaces/handler ./app/market/infrastructure/postgres/market_ingest ./app/training/internal/logic ./app/training/infrastructure/marketdata
mkdir output && go build -o output/ ./app/gateway ./app/market ./app/training ./cmd/market-backfill && tar czf services.tar.gz output
```

### QuantLab-FE

- 提交 e698fd14f35a67e543c7f7ad8916b0d773ae57e1，开发基线 67ff6270dd632b700a852114cc415766ebc8c9c9
- 测试目录 /private/tmp/add-chart-subpanes-QuantLab-FE-e698fd1-test-01
- 构建制品 /private/tmp/add-chart-subpanes-QuantLab-FE-e698fd1-build-01/web.tar.gz
- SHA-256 013f40615f34ca91123a5616649d9d603d03446a49836dc930b8365eff58e285
- package-lock.json SHA-256 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6

```sh
npm ci --offline --ignore-scripts --no-audit --no-fund && node --test scripts/chart.test.mjs scripts/training-model.test.mjs && npx tsc --noEmit && npx eslint src/api/{market,marketDashboard}.ts src/components/{ChartWorkspace,StockQuotePanel,TrainingIndicatorChart,TrainingKLineChart}.tsx src/components/useChartContext.ts src/indicators/stockIndicators.ts src/pages/{TrainingRecordDetail,TrainingWorkspace,Trainings}.tsx && node scripts/training-workspace.browser.cjs && node scripts/chart.browser.mjs
npm ci --offline --ignore-scripts --no-audit --no-fund && npm run build && tar czf web.tar.gz dist
```

测试与构建命令分别在对应目录执行。前端训练回归使用独立 Vite 端口 58436，设 TRAINING_URL 指向本地，NODE_PATH 和 PLAYWRIGHT_MODULE 使用本机 Playwright。服务测试分别设置 MARKET_DRILL_TEST_DSN、ACCOUNT_FORMULA_TEST_DSN、MARKET_INGEST_TEST_DSN、TRAINING_CHART_TEST_DSN、CHART_WINDOW_TEST_DSN，指向临时实例的五个独立库。已停止两个临时实例。

## AC、场景、命令、预期、实测、结论与证据

Go 有测试的六包共 40 项通过，logic 包无测试文件，无跳过。前端 15 项单测，七宽度 36 项图表检查，四窗口训练操作检查通过。TypeScript、变更 TS 文件 ESLint 和两仓构建通过。原始日志位于本机 /private/tmp/chart-go-verify.log 和 /private/tmp/ql-final-{btest,ftest,fbuild,bbuild}。额外使用 go test -overlay 执行 TestChartWire，临时工具和响应在 /private/tmp/chart-contract.6om5iA，真实 gRPC 和 Gin 调用后将完整响应回放给实际前端组件。其余浏览器路径使用拦截的固定响应。

|编号|预期|实测及证据|结果|
|---|---|---|---|
|AC-01|0–4 可选且保留主图|chart.browser 1.3 切四张和零张，训练默认两张|通过|
|AC-02|去重、补齐、保序|360 触控关闭中间 MACD 后剩量和温度，扩至四张追加 MACD、KDJ|通过|
|AC-03|十项经典可用|chart.test 1.2 样本及逐项挂载，OBV 为 15900|通过|
|AC-04|同轴联动、小屏可访问|七宽度 320、360、390、697、977、1280、1366 通过，训练缩放可用，四张标题均命中|通过|
|AC-05|缺值与部分 K 遮蔽|1.6 未收盘第四项为横杠，切至复盘收盘可见，补历史六种指标逐点相同|通过|
|AC-06|偏好隔离与容错|1.1 迁移，实测零张跨页面保留，禁用 Storage 仍可切四张|通过|
|AC-07|29 项可查可替换|1.4 搜索收藏 CCI，实测筹码替换，360 轮换全部 29 项|通过|
|AC-08|量价及趋势|2.1 效率 100、量比 1、突破距离 10，截断后相同|通过|
|AC-09|波动与回撤|2.2 样本回撤 0、均线离散 4.6875%，波动分位暖机前无值|通过|
|AC-10|宽度与基准独立|TestCombinedChartWindow 缺行业不丢大盘差 100，网关 250 行回放市场温度 360/600 为 60%|通过|
|AC-11|训练按归属、时点可见|TestChartVisibility 和 TestFrozenSessionContext 排除后续修订，盲练限制，503 重试成功|通过|
|AC-12|筹码两项|4.2 区间宽度 25、获利比例 70|通过|
|AC-13|分单、内外盘与融资|3.5 主动强度 60，TestChartRevision 融资净买入 30，分单换算 50000|通过|
|AC-14|换手、估值历史窗口|120 样本分位 100，119 样本估值为空|通过|
|AC-15|板块当日归属|3.6 情绪 50、共振 12，SQL 次日无归属不沿用|通过|
|AC-16|稀疏事件区别缺失|4.3 封板值 2、龙虎榜净额 55，空事件无值，隔离库两类事件返回|通过|
|AC-17|手机控件紧凑可触达|七宽度抽屉及替换，360 下标题高 28、起点间隔 112 像素，三图示例可触发|通过|
|AC-18|八项常显且不泄漏|训练四窗口逐项计数 8，部分 K 收盘隐藏，移动光标未发新请求|通过|
|AC-19|三组明细可开合|1.5 和 stock context 展开共 24 项，两档合计 40 元，收起后可继续选图|通过|

性能样本为 1000 根 K 线，三四图切换 100 次 p95 为 19.4 ms，光标 300 帧 p95 为 17.5 ms，分别低于 150、32 ms。隔离库 250 日热查 50 次 p95 为 82.94 ms，低于 500 ms。回切 ql.chart.legacy=1 后多图控件消失，旧图仍渲染。

## 遗留风险及复验

- 开发期间的训练看板缺项与补历史起点变化已加回归，见 coding.md。触控后同步读取位置时新增标题尚未完成测量，首次返回两个相同坐标。等待三个动画帧后四个标题依次相距 112 像素，滚动后再次验证命中。此检查覆盖完成渲染后的布局。
- 浏览器为模拟触屏。未做真机、生产账号、生产回填和实时供应商覆盖率验证。新增四类采集需显式启用。盲练及缺少当时可见证据的训练数据保持空值，行业、市场及事件明细不会用今天数据反填。
- 制品为本地验证产物，未合并、未发布。业务验收与生产授权均待用户决定。

## 2026-12-14 顶栏与个股卡片复验（当前前端）

前端 cc19bade1e6163858d0286f47c76f8b74af42569 取代 e698fd1。后端 89d5999 未变。独立导出测试 run 3 和构建 run 4 的提交、树、复核摘要及依赖锁一致。测试目录 /private/tmp/add-chart-subpanes-QuantLab-FE-cc19bad-test-02，制品 /private/tmp/add-chart-subpanes-QuantLab-FE-cc19bad-build-02/web.tar.gz，SHA-256 c6f382f47d69f2120efbd448b2d9fa93335159d7bc112672b292695bd19c9c1d。

测试命令 npm ci --offline --ignore-scripts --no-audit --no-fund && node scripts/quote-layout.browser.mjs && node --test scripts/chart.test.mjs scripts/training-model.test.mjs && node scripts/chart.browser.mjs。构建命令沿用上文。日志 /private/tmp/ql-nav-test.log 和 /private/tmp/ql-nav-build.log。六宽度同排、单卡、八项常显和开合通过，15 项单测、36 项图表检查、构建通过。训练工作区专项沿用原版结果，本次没有重跑。实际 5268 平安银行页 656×665 确认五项全部可见，360×665 保持单行并可横滑。仅本地预览。

## 2026-12-15 生产兼容候选复验

原报告与原验收保留。此节为当前候选，服务源码适配已上线的市场宽度、形态选股及策略中心，前端提交不变，构建显式保留现网市场宽度开关。Apple M5，本机 Go 1.25.0，Node 26.9.0，PostgreSQL 16 隔离实例，目标 Linux amd64。严格分开测试和构建目录，逐仓核实提交与树。旧制品不参与本次切换。

上次 QuantLab 制品 4742b91cba62b065516df79a8bbb7021f1a72e3608211a695f4cc5c7426ffafb，测试、构建编号 1、2。

### QuantLab 7de8d5fe7aceab07769a70dbc2da63b4a067cdb9

- 目标基线 2627bc6b8317173f98d0c3fbcfeda47e020d096a
- 测试 run 3，/private/tmp/ql-pane-7de8d5f-test-v2
- 构建 run 4，/private/tmp/ql-pane-7de8d5f-build-v2/services.tar.gz
- SHA-256 ee6e2ee2b78312042b7bcbba5825b525c220d0d831bf2bd82364aaba3a00e325
- go.sum SHA-256 3f28ece6e588e2455e73e4a4ccb1f52cc05a0208fc22fc94038102f3c437de70

```sh
go test -tags breadthfeed -v -count=1 ./cmd/market-backfill ./app/market/internal/server ./app/training/internal/server ./app/gateway/interfaces/handler ./app/market/infrastructure/postgres/market_ingest ./app/training/internal/logic ./app/training/infrastructure/marketdata
```

```sh
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
mkdir bin
go build -buildvcs=false -trimpath -ldflags='-s -w' -o bin/ ./app/gateway ./app/training ./cmd/market-backfill
go build -tags breadthfeed -buildvcs=false -trimpath -ldflags='-s -w' -o bin/market ./app/market
file bin/*
shasum -a 256 bin/* deploy/quantlab-chart-* > SHA256SUMS
COPYFILE_DISABLE=1 tar czf services.tar.gz bin deploy/quantlab-chart-* SHA256SUMS
```

上次 QuantLab-FE 制品 c6f382f47d69f2120efbd448b2d9fa93335159d7bc112672b292695bd19c9c1d，测试、构建编号 3、4。

### QuantLab-FE cc19bade1e6163858d0286f47c76f8b74af42569

- 目标基线 67ff6270dd632b700a852114cc415766ebc8c9c9
- 测试 run 5，/private/tmp/ql-pane-cc19bad-test-v2
- 构建 run 6，/private/tmp/ql-pane-cc19bad-build-v2/web.tar.gz
- SHA-256 c17c80290faf6a511eddbc590c551fd10e9a04de530f57586a7072e57db89baf
- package-lock.json SHA-256 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6

```sh
npm ci --offline --ignore-scripts --no-audit --no-fund
export VITE_MARKET_BREADTH=true
node --test scripts/chart.test.mjs scripts/training-model.test.mjs
PLAYWRIGHT_MODULE=/Users/agoxq/.npm/_npx/e41f203b7505f1fb/node_modules/playwright/index.mjs node scripts/quote-layout.browser.mjs
PLAYWRIGHT_MODULE=/Users/agoxq/.npm/_npx/e41f203b7505f1fb/node_modules/playwright/index.mjs node scripts/chart.browser.mjs
```

```sh
npm ci --offline --ignore-scripts --no-audit --no-fund
VITE_MARKET_BREADTH=true npm run build
test -s dist/index.html
(cd dist; find . -type f |LC_ALL=C sort |while read -r f;do shasum -a 256 "$f";done)>WEB.sha256
COPYFILE_DISABLE=1 tar czf web.tar.gz dist WEB.sha256
```

### 预期及实测

- 服务 55 项通过。原七包中两个自选宽度夹具在常规命令中跳过，另起默认标签的 breadth_test，顺序执行 TestScope、TestBreadthFixtureRPC 与 TestBreadthBrowser 全通过。原始夹具只建 market_ingest，用生产标签调用 TestScope 因缺少 breadth_feed 失败，未当作生产标签端到端通过。新 TestCombinedChartWindow 按生产版本键结构实测市场宽度，修正前出现 invalid page or breadth，修正后 250 日查询 p95 70.95 ms。TestChartWire 另行联调，手机回放 360/600，与 60% 一致。日志 /private/tmp/chart-go-second.log、/private/tmp/ql2-secondtest.log 与 /private/tmp/breadth-{rpc2,browser2}.log。
- 前端单测 15 项、六种布局、七宽度 36 项图表检查通过。切换及光标 p95 分别 19.9、17.5 ms。日志 /private/tmp/ql2-secondfe.log。AC-01 至 19 沿用上表案例与本次新增复验，未重跑未改动的训练操作专项。两份构建日志 /private/tmp/ql2-prodgo.log、/private/tmp/ql2-prodfront.log。核验四个静态 ELF、四个 systemd 单元及 78 个 Web 文件清单。
- AC-10、11、12、13、15、16 的补充验证见 preflight.md。真实供应商样本 59/60 批已发布至本地隔离库。缺失批次没有记为通过，生产回填和调度未执行。初次筛选 schema 恢复因空库缺 schema 失败，在另一个空库先建 market_ingest 再恢复成功。未将本地样本当作生产备份。

## 2026-12-15 第三代复验

两仓复拉前后 dev 未变，均通过祖先检查。原生产程序四项、三项运行中进程和 76 个前端文件已只读验证。新映射基线仅更新部署规则与规格归档，实测生产业务源码映射不变。独立测试和构建命令同第二代，见 gates.json。测试与构建目录为 /private/tmp/ql-pane-短提交号-gen3-test 和 -build，日志同前缀加 .test.log、.build.log、.db.log 等。

- 后端 5/6，dev 402ea0929ccf05bbe20ad0fa9d4595e296e48663，生产映射 75c8ef08956ff67806afc34d72614bad68a24f3d，候选 7c069fb283d55b684f2ded5f57d8305a41b31ce6，树 cb5a3c247b5b85ec0f7b3642d7a0968bee8b30a9，包 SHA256 404a9abb1f29f8a2c77db25a5da4f6ffd364124220ce17dc76925218969bf33f。
- 前端 7/8，dev 937e6b8ac190da528d6869d7b1fb4adf68500042，生产映射 cee2935c1f758e7a48744c7408827674d7352864，候选 0de0924e3781a2f36d710756a4b12aedc18d40a8，树 ed6a2282f1d78e4c250c1bf0ef4c9767e8892be4，包 SHA256 81f8d0fdd584451034c6b22a8134076438de1a07288066906770121397e3fc2a。

- 后端常规 44 通过、13 跳过。提供六个独立临时库重跑后 55 通过，250 日 p95 45.79 ms。余下两个宽度夹具单独以默认标签顺序执行 TestScope、TestBreadthFixtureRPC、TestBreadthBrowser 通过。生产 breadthfeed 标签另行通过 TestCombinedChartWindow 与 TestChartWire 双端 overlay 联调，返回 250 行，5 日线上 360/600。临时数据库已停止。
- 前端 15 单测、6 个布局、7 个宽度共 36 项图表检查和另测四窗口训练操作均通过。切换与光标 p95 为 20.6 和 17.6 ms。8 个服务及调度文件、78 个静态文件与第二代逐项摘要相同，打包后归档文件摘要变化。
- 本机原网关历史请求曾返回 504，chart-context 返回 404，未计为新版联调通过。独立入口 http://127.0.0.1:5271/markets/000001 使用本代 dist、模拟量价和本次 TestChartWire 返回的宽度数据，390px 实测看板和三图通过。未提供线上实时行情。生产备份、发布、回填、定时器均待本代验收和授权。
