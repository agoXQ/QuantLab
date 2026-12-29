# 行情中心 · 交易日验收报告

## 版本与环境

2026-12-29。两仓均使用隔离分支 codex/unify-market-dashboard-dates-1。分别从同一提交导出测试目录（运行 1）和构建目录（运行 2），核对提交、代码树和依赖锁一致。未推送、未发布。

| 仓库 | 基线 | 验证提交 |
| --- | --- | --- |
| QuantLab | 6fc66de | `8c7ac1aeb763eba97e35b36744eeabbd32b5de4b` |
| QuantLab-FE | 7e7b1b1 | `0a6b3445eca86abdda095b40e28c0bb430159b60` |

macOS arm64、Go 1.25、一次性 PostgreSQL 16.16、Node.js 26.9、Playwright 1.61 和 Chromium。全部行情数值为本地测试数据。

## 八个看板的独立日期

用股票、资金、板块和 ETF 的错日记录构建样本。下表列出在 656 × 665 窗口下，将候选后端实际查询返回的 JSON 交给前端构建包后的结果。逐页对照收盘标注、日期框及链接。没有一个默认日期写入地址栏。

| 看板 | 预期交易日 | 实际日期框与收盘标注 |
| --- | --- | --- |
| 市场全景 | 2026-12-28 | 一致 |
| 成交额榜 | 2026-12-28 | 一致 |
| 自选监控 | 2026-12-28 | 一致 |
| 资金流向 | 2026-12-21 | 一致 |
| 板块轮动 | 2026-12-29 | 一致 |
| 板块详情 | 2026-12-24 | 一致 |
| ETF 雷达 | 2026-12-25 | 一致 |
| ETF 详情 | 2026-12-22 | 一致 |

## 验收场景

| 场景 | 核对内容 | 结果 |
| --- | --- | --- |
| AC-2.1 独立收盘 | 标题框跟随本页主行情。成交额两种入口、账户与游客自选都按各自来源显示 | 通过 |
| AC-2.1 详情与筛选 | 板块和 ETF 详情分别使用该代码最后有效日。筛选无结果保留看板日，未上市或无匹配档案的基金不决定雷达日期 | 通过 |
| AC-2.1 行情更新 | 页面重新加载后日期随数据更新。资金请求晚于切换成交额榜返回时，没有覆盖当前日期 | 通过 |
| AC-2.2 指定日期优先 | 手选、点击资金趋势、含日期链接优先。明确指定无数据日不被默认值覆盖，ETF 回退行情保留实际日期和提示 | 通过 |
| AC-2.2 恢复默认 | 清空和点击“最新收盘”回到最新，分页重置并保留适用筛选 | 通过 |
| AC-2.3 未取得日期 | 初次加载、无有效日期、空游客自选及请求失败均留空，重试成功后回填 | 通过 |

独立截图验收使用另一组模拟行情，资金为 25 日、板块为 29 日、ETF 为 24 日。360 × 800、656 × 665 和 1366 × 880 共 9 张，均已核实日期框完整、未被遮挡，链接与请求未携带自动推算的日期。原生日期框按浏览器地区格式显示。

## 复验与构建证据

- 后端使用临时 PostgreSQL 的 4 个独立库，设置 MARKET_DATES_TEST_DSN、MARKET_INGEST_TEST_DSN、CHART_MONTH_TEST_DSN、CHART_WINDOW_TEST_DSN。新日期测试使用全新的 ql_market_dates_test。旧逻辑的 5 个失败场景均已修正。共 18 个顶层测试通过，其中交易日专项有 13 个子场景，无跳过。go vet 与格式检查通过，临时实例已关闭。
- 前端修复前新增的 7 项测试均失败。修复后再补测切页时请求晚到。完整 18 项日期用例在默认配置和打开市场宽度时各通过 18/18。市场宽度回归 7/7，构建内置回归 4/4，无跳过。ESLint 与类型检查通过。
- 测试记录保存在规格主仓本变更的 evidence 目录，含开发阶段断言、候选结果、数据库交叉核对与预览测量。构建目录与运行编号见 isolation.json。

### 后端命令

```sh
go test -v -count=1 ./app/market/infrastructure/postgres/market_ingest && go vet ./app/market/infrastructure/postgres/market_ingest && test -z "$(gofmt -l ./app/market/infrastructure/postgres/market_ingest/dashboard.go ./app/market/infrastructure/postgres/market_ingest/dashboard_dates_test.go)"
go build -trimpath -o market-local ./app/market && shasum -a 256 market-local
```

go.sum SHA-256 为 `a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44`。本机 market-local 构建 SHA-256 为 `55fa4b695c6e4f0142337d3be8d58a407c2eb862333c42f4a53416b5bbbd645a`。

### 前端命令

```sh
npm ci --offline --ignore-scripts --no-audit --no-fund && npm run lint && ./node_modules/.bin/tsc --noEmit && node --test --test-reporter=spec scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test --test-reporter=spec scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test --test-reporter=spec scripts/breadth.browser.mjs
npm ci --offline --ignore-scripts --no-audit --no-fund && VITE_MARKET_BREADTH=true VITE_FORWARD_ENABLED=true npm run build && COPYFILE_DISABLE=1 tar -czf web.tar.gz -C dist . && shasum -a 256 web.tar.gz
```

package-lock.json SHA-256 为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。本地 web.tar.gz SHA-256 为 `bd2ad7bc7d8e2213b23446cb6a89462b758d07256501609c7c4ab80d58bf7bee`。

## 验证边界

浏览器使用本地 Chromium 和模拟接口。跨仓核对使用临时库的 Go 查询结果，在浏览器中拦截请求并返回相应 JSON，未经过线上网关或生产数据库。未实测 iOS Safari。保留股票目录和个股原日期交互。资金分页、个股改版及社区变更独立开发，此次候选未合入这些未发布分支。后续发布前需复核实际基线。
