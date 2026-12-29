# 行情中心交易日 · K 线训练整合版复测报告

2026 年 12 月 29 日。本次为发布前复测，本次候选尚未上线。旧版第 01 次已回退，第 02 次切换前发现新基线后停止。实际部署版本及回退点见发布记录。

## 本轮版本

| 范围 | 本次起点 | 复测提交 | 测试与构建运行 |
| --- | --- | --- | --- |
| 后端 | `9103ef2` | `2afd82eaa6036f9424719b443d1a7c524446c9b0` | 第 4 代 10、11 |
| 前端 | `fc4f1ea` | `558b8443d1810e6655c8e32cad8d31e96229b074` | 第 3 代 5、6 |

后端起点 9103ef2 与现网 d7f5592 的差异仅为归档文档。相对新起点，只有 dashboard.go 及相应数据库测试变化。前端完整保留已上线的 K 线训练页、历史读价与净流入、净流出独立分页。资金汇总加载中或出错时不显示推测日期，加载后直接复用双榜使用的交易日。只修改看板页面及日期测试。前后端的测试和构建均从各自同一提交的相同代码树独立导出。

## 重点复测结果

- 18 项行情数据库测试通过，其中交易日专项覆盖 13 个子场景，无跳过。图表用例 TestCombinedChartWindow 在 250 日窗口中去掉预热后测 50 次，P95 为 37.65 毫秒，低于原门槛 500 毫秒。
- 资金分页 6 项后端测试与图表接口契约测试通过。覆盖行业、概念、地域和个股四类的双向排行，以及非法参数、路由和失败处理。
- 行情和回测共用的读路径补测通过 76 项，包括行情完整与缺数、日线窗口、预热、冻结数据及回放指标。需单独开启的 TestCoverageScanScale 大规模压测跳过，未计入通过数。相关 go vet 和格式检查通过。
- ESLint 和类型检查通过。日期回归在默认配置和开启市场宽度时分别通过 18/18，市场宽度回归通过 7/7，分页回归通过 11/11，无跳过。
- 资金榜联调使用临时库、行情 RPC 和本机网关。浏览器在 656 像素宽度下对同一天的概念双榜分别翻页，找到第 13 名，页码分别为 2 / 3、2 / 2。
- 本地站点切换演练覆盖旧标签页加载、新页面默认日期、两个方向独立翻页、第 13 名、手动指定日期、清空、刷新与回切。新旧页面同名的静态资源内容均一致，只有 index.html 入口需切换。
- 训练模型、读价、图表与移动布局 30 项单测通过。训练图表、历史读价和工作区 3 套浏览器脚本全部通过，覆盖多图联动、横纵屏、缩放、模拟训练恢复、订单草稿及切换阶段。
- 前端生产构建内置的 4 项测试通过。新包 5 个入口引用及动态分包均可解析，API 使用同源路径，市场宽度和分页功能均已包含。

之前已作废的后端 7abda71 曾三次超出图表性能门槛，P95 分别为 507、5249、909 毫秒。未迁入日期改动的对照也达到 1641 毫秒。主机当时存在并发负载，原因尚未完全确定。保留原始失败记录。本轮未调高门槛，单机结果不表示生产延迟保证。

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

新包独立截图验收使用另一组模拟行情，资金为 25 日、板块为 29 日、ETF 为 24 日。360 × 800、656 × 665 和 1366 × 880 共 9 张，均已核实日期框完整、未被遮挡，链接与请求未携带自动推算的日期。原生日期框按浏览器地区格式显示。

## 环境和边界

macOS arm64、Go 1.25、PostgreSQL 16.16、Node.js 26.9、Playwright 和 Chromium。本地临时库使用合成行情。8 页交叉核对将真实 Go 查询的 JSON 交给浏览器本地拦截，样本响应与上次验收版本逐字节相同。独立资金榜联调经本机网关和 RPC 访问隔离数据库。未使用生产数据库进行测试，本轮未执行新包切换，未实测 iOS Safari。股票目录与个股 K 线保持原日期交互。

## 复现与原包核验

规格记录的 isolation.json 保存运行目录、版本和代码树。release-evidence/training-base 包含本次原始结果。将其中 helpers.zip 解压到空目录，按下列命令复现，BACKEND_TEST、FRONTEND_TEST 分别指向独立的新测试导出目录。临时数据库脚本从本机 Unix 套接字访问专属空库。无需其他生产配置。

```sh
npm ci --prefix pg-native --ignore-scripts --no-audit --no-fund
/bin/bash local-pg.sh "$BACKEND_TEST"
(cd "$FRONTEND_TEST" && npm ci --offline --ignore-scripts --no-audit --no-fund && npm run lint && ./node_modules/.bin/tsc --noEmit && node --test --test-reporter=spec scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test --test-reporter=spec scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test --test-reporter=spec scripts/breadth.browser.mjs && VITE_MARKET_BREADTH=true node --test --test-reporter=spec scripts/fund-rankings.browser.mjs)
/bin/bash integration.sh "$BACKEND_TEST" "$FRONTEND_TEST"
/bin/bash training.sh "$FRONTEND_TEST"
```

后端和前端各自使用独立构建导出目录，分别执行以下两行。

```sh
mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/market ./app/market && COPYFILE_DISABLE=1 tar -czf market-linux-amd64.tar.gz -C dist market && file dist/market && shasum -a 256 market-linux-amd64.tar.gz dist/market
npm ci --offline --ignore-scripts --no-audit --no-fund && VITE_MARKET_BREADTH=true VITE_FORWARD_ENABLED=true npm run build && COPYFILE_DISABLE=1 tar -czf web.tar.gz -C dist . && shasum -a 256 web.tar.gz
```

| 文件 | SHA-256 |
| --- | --- |
| go.sum | `a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44` |
| package-lock.json | `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c` |
| market-linux-amd64.tar.gz | `1259bb5acf82fa92b7323fc363dfe80e101d081b23fedaa3ecb8c2156ad1662a` |
| 解包得到的 market | `e8d6f37b8afe4b6b10a1bb2ee5d254a82be74b5efe71dcf712b1e6f930304a2e` |
| web.tar.gz | `9c038a169e48174b67f37d90cee1660f08bfce37efd11eed33169955ddc0084c` |

前端包 114 项，另保留 1143 项线上静态资源。合并后共 1257 项。
