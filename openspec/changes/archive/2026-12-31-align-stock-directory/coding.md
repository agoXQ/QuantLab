# 所有股票 · 开发记录

## 实现版本与范围

2026-12-30，已确认 PRD v3 和 TD v2。第一代工作树均从复核过的远端 dev 建立。下列编号沿用 [设计](design.md) 的测试表及 [17 项任务](tasks.md)，覆盖 27 个场景。

| 仓库 | 基线 | 本地提交 | 变更 |
| --- | --- | --- | --- |
| QuantLab | b8af50d192fc98d56ace75e11f5aaf3951988ad0 | 9d14be0035e8e5c390e93deb8a96987245f3d55f | 公共分页、定位、范围确认、协议和测试 |
| QuantLab-FE | bef2999a20b5646ee35e5cf50785052e6db23e89 | a17aa8122b8adbe92015299ff3ac0c13315fb60c | 入口、单栏与抽屉、自选、历史、分页、分类和测试 |

没有存储迁移，没有推送或发布。现有行情和公式计算未改。自选接口沿用原权限和持久化。两仓工作树清洁，候选各只有上表一个提交。

### 第二代整合

- 2026-12-30，原 17 项 TDD 记录继续对应原行为。后端以 fef8283593d897fbf327042850d03415f945a758 为基线独立移入 9d14be00，得到 921a0dd167cb8b65a88a8e9e3cb6e142b192c1cf。新旧 git diff 的 SHA-256 均为 da7541de49832f673fe9ff64a9f25f1abfc64b886dc5833a0da090f0eaa09e89。重新导出验证，不复用旧制品。

- 前端基线 926455abf8874c4606466f4b774c7cb6608ce57d，移入 a17aa812，得到 09a4bcc0f0ffaba4e099495e60f28298b2ecba3b。针对任务 1.2、2.1、2.4，先加强已确认数据刷新提示的断言，新增空自选更新中和失败时都不显示空态的用例。执行 `node --test --test-name-pattern='a failed watchlist refresh|an empty account' scripts/stock-directory.browser.mjs`，第一轮未出现刷新提示与加载占位，两个行为断言失败。另有合并时 MarketCenter.tsx 账号变量未定义的 TS2304。
- 保留基线以账号隔离的行情查询、ETF 请求状态与个股错误重试。名单沿用 RefreshNotice，空自选刷新和失败时不显示空态，入口仍需本次读取成功才选首只。第一次复测已显示更新状态，Ant Design 两字按钮留白使严格字符串定位失败。使用与同仓测试一致的完整名称正则后 2/2 通过。类型、npm run lint 与 npm run test:formula 均通过。日志 /private/tmp/ql-asd2-{red,tsred,green,green2}.log。两仓原导出均不用于第二代交付。

- 任务 2.3 的旧游客测试在 09a4bcc0 等待中间地址超时。复核实际顺序为 guest-watchlist → 登录并携带 next。保留应用鉴权规则，测试改为断言 next、走完模拟登录并验证选股页实际三只代码。执行 `node --test --test-name-pattern='zero-result filter' scripts/stock-directory.browser.mjs`，游客及登录身份均通过。记录见 /private/tmp/ql-asd2-{newcore,guest,login}.log。最终提交 2958332f07acf0ffa26971f2553e660bfcb77f7b，仅增加测试，应用代码与 09a4bcc0 完全一致。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

| 任务 | 验收 | 路径 | 首次行为失败 | 最小实现 | 重构与复测 |
| --- | --- | --- | --- | --- | --- |
| 1.1 | AC-1.1、AC-1.4 | D | 无代码入口实际停在 /markets/stocks，预期 /markets/600693。 | StockEntry 单独查第 1 页 1 条，明确代码直接进入详情。 | 无词、有词、缺日、历史为空、坏首条、行情失败重试、显式代码刷新均通过。 |
| 1.2 | AC-1.1、AC-1.4 | D、W | 自选搜 002 没有直达 002654。暖缓存再次进入只读 1 次，预期 2 次。 | 入口按身份读完整自选，共用原序匹配函数，等待本次读取，切身份取消旧请求。 | 游客、登录、切账号和迟到结果均通过，公共页查询未替代自选。 |
| 1.3 | AC-1.4 | D | 零匹配没有清空搜索按钮，预期 1 个。 | 入口保留条件和返回目标，拆分加载、失败、无匹配和空范围。 | 空自选、全市场为空、失败后原条件重试、清空恢复、无效代码均通过。 |
| 1.4 | AC-1.3 | D、N、M | 资金流向导航后落在带 date 的目录，预期对应日期详情。 | 三处入口传来源，仅继承有效显式日期，首股和随后选股替换历史。 | 资金页历经三只后后退回来源、前进到末股，自选空态入口返回监控，旧链接不注入快照日。 |
| 1.5 | AC-1.3 | D、N、R | 无来源详情返回目录，预期带日期的全景。板块返回后 sectorReturn 丢失。 | 分开恢复来源与条件，校验站内路径，保留板块、ETF 与公式对应的参数。 | 拦截循环来源、旧目录取词、板块二级返回、两种榜单、公式原批次及账号切换通过。 |
| 2.1 | AC-1.3、AC-1.4 | D、W、S | 第二页没有独立星标。标题与名单同刻操作发了两次写入，游客写失败后仍为已加入。切账号后的旧请求会触发新凭据续期。 | 名单和标题共享按代码加锁的目标状态。游客回滚，账号写后读回。身份切换中止读写与 401 重试，观察期查询也用相同身份约束。 | 列表页和图表不动，拒绝、丢回复、删除重试、迟到的 401、原账号续期和身份切回均通过。 |
| 2.2 | AC-1.2 | D、S | 600466 重复显示两次，预期一次。 | 提取 StockList 和可独立聚焦的行，显示非空附加信息，长内容可展开，星标 44 × 44。 | 1366、1440、1920 宽分别为 10、13、16 个完整行。四副图历史不足提示曾推移底部约 25 像素，改为跟随相应读数，复测页脚和图表保持可见。 |
| 2.3 | AC-1.3 | D | 普通详情自选区缺少公式入口。补测直接带无匹配关键词进入也缺少入口。 | 恢复表单和名单共用 WatchPool，依据完整池而非可见行生成链接。 | 游客、登录和零匹配均保留完整池链接，完整池为空隐藏，公式结果仍使用原批次。 |
| 2.4 | AC-1.3、AC-1.4 | H、D、S | 筛选后当前股位于第 2 页，实际显示第 2 页，预期第 1 页。 | 分开保存定位和浏览页，保留已确认页并绑定重试条件，按首行重排。 | 排第 12 时浏览第 1 页，步进到 13。公共翻页失败、自选刷新失败保留同身份确认页和计数，重试恢复。 |
| 2.5 | AC-1.2 | D、S | 320 × 248 时抽屉无法滚动至页脚，最小行高断言为假。 | 保留一行最小行高和可滚动侧栏，弹层、抽屉分级处理 Esc 和焦点。 | 320、390、618 宽实测滚动、触控展开信息、重开、焦点恢复和无横向溢出。 |
| 3.1 | AC-1.5 | B1 | 旧 RPC 兼容解码后 SZSE 首只实际为 600232，总数 3，异所锚点 found。预期 002493、2 和 missing。 | 新增可选请求字段 6 和响应字段 5。严格解码，补齐参数校验、映射和应用层范围回传。 | 复用 securityFilters，复测三所、未知、关键词、跨页、快照和深页。协议生成仅 market.pb.go 变化。 |
| 3.2 | AC-1.5 | B2 | 分页和定位传到 RPC 时漏掉 exchange，错误服务标记和非法输入都返回 200。 | 网关仅对分页、定位解析枚举，核验实际应用的范围及每一行。 | 重复、空、非法值为 400，错所和缺少确认值为 503，纯游标保持兼容，真实 HTTP 至数据库通过。 |
| 3.3 | AC-1.5 | A | 3 项契约断言失败，旧客户端接受未确认过滤的空页和定位。 | 分页和定位共用参数序列化，保留位置、长度、重复校验，额外核验标记与行。 | 缺标记、错误标记、全是同所的旧响应、合法空页、无筛选旧请求均通过。 |
| 4.1 | AC-1.5 | D | 带 SZSE 和 002 仍停在目录。补测末尾斜杠的入口误取 600232。 | 按目录路由解析条件并写入入口请求、历史与初次定位。私有名单优先。 | 618 宽未开抽屉即进入 002493，跨股和刷新保留过滤与日期。 |
| 4.2 | AC-1.5 | D、N | 没有名为股票范围的下拉，预期 1 个。补测菜单已关闭时 Select 仍拦截 Esc。 | 统一使用非搜索单选和普通输入框，切范围清词，保留当前股。显式处理关闭菜单后的抽屉焦点。 | 五项顺序、跨三所自选、未知所、触控、键盘、搜索不切图、重新打开抽屉和辅助提示均通过。 |
| 4.3 | AC-1.5 | H、D、S | 混排数据实际返回 22 条，预期 20 条，定位和分页不一致时未拒绝。 | 统一带筛选的读取与步进，核对总数和位置，测量期间只重定位已选目标。 | 62 条临时混排中 SZSE 与 002 匹配 20 条，每页 9、9、2，002007 → 002008 → 002007。另测 5266 条的第 317 页与第 586 页。 |
| 4.4 | AC-1.5 | H、D | 未确认的 BSE 空页未显示失败，旧操作仍可重试。 | 请求归属同时检查范围、身份、提交序号、股票及容量，区分首次、翻页和步进错误。 | 确认空页和未确认空页显示不同结果，沪深沪乱序、旧重试失效、清空仅移除词、详情保留均通过。 |

### 测试路径与命令

在各自工作树执行。D、N、S、H、W 分别对应下列首条浏览器命令中 directory、navigation、sidebar、scope、watchlist。M 是日期脚本，R 为公式、资金和市场宽度，A 为 stock-exchange 等 Node 单元脚本。B1 为 Market RPC 和 postgres，B2 为 Gateway。临时库使用 SIDEBAR_TEST_DSN，SIDEBAR_ORIGIN 和 SIDEBAR_LIVE 分别为本机 62 与 5266 行临时表的测试服务地址。

```sh
npm ci --offline --no-audit --no-fund
node --test --test-concurrency=2 scripts/stock-{directory,navigation,sidebar,scope,watchlist}.browser.mjs
node --test scripts/stock-*.test.mjs scripts/screen-navigation.test.mjs
node --test scripts/{market-overview-date,screen-return,fund-rankings,stock-data}.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
VITE_MARKET_BREADTH=false node --test --test-name-pattern='disabled flag' scripts/breadth.browser.mjs
./node_modules/.bin/tsc --noEmit --pretty false
go test -count=1 -v ./app/market/internal/server -run '^TestSidebar(Page|Locate)RPCExchange$'
go test -count=1 -v ./app/gateway/interfaces/handler -run '^TestSidebar(Page|Locate)GatewayExchange$'
go test -count=1 -v ./app/market/internal/server ./app/market/infrastructure/postgres ./app/gateway/interfaces/handler -run '^TestSidebar'
go test -count=1 -v ./app/market/application/market ./app/market/tests
```

- 前端先按脚本或单项运行。D 首轮 5 个入口断言、9 个名单断言失败，H 首轮 4 个失败，A 的范围契约 3 个失败，W 首轮 8 个中 7 个失败。B1 旧绑定测试先兼容解码以观察漏传，改为严格解码后复测。B1、B2 各 2 个新增 RPC 或网关用例先失败后通过。
- 回归覆盖 71 个核心浏览器用例。随后补自选刷新失败和更精确的行选择器，D 完整 24 项通过。Node 单元 21 项通过。原行情、日期和公式四个脚本共 46 项通过。市场宽度在开关关闭时另外 7 个启用场景找不到控件，分开执行后启用 7 项与禁用 1 项通过。定向 ESLint、TypeScript 和差异检查通过。
- 后端临时 PostgreSQL 16，16 个 Sidebar 与 39 个应用及接口测试通过，无跳过。相关 8 个包 go vet、gofmt 和差异检查通过。跨仓实测第 317 和 586 页各一次 RPC、两条 SQL，单次观测约 5.90 和 4.75 毫秒。选股额外点击从一次降为零。618 × 665 关闭抽屉时只请求首条和一次定位，展开后按实测 9 行重定位。
- 环境与夹具问题没有作为行为失败。安装依赖的工作树权限、protoc 动态库、热更新干扰、异步跳转等待、链接子节点定位和模拟写入路径均单独修正并重跑。明细可在本机临时日志 /private/tmp/ql-dir-{entry-red,list-red,extra,extra2,run3,core,other,breadth}.log 与 /private/tmp/ql-stock-{api-red,scope-red,scope-regression3}.log 回查。最终独立验收另见测试报告。

### 第三代基线整合

2026-12-31 按原 17 项任务与 AC 迁入已验收提交，无新增行为。后端 c436ac7a，前端 6be5dbe3。两仓完整差异与独立试合树匹配，新增基线保留。原 Red / Green 见上文，第三代须重新执行全部受影响测试。详见 review.md 第三代来源核对。
