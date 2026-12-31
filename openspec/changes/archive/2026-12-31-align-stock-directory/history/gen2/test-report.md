# 所有股票 · 第二代联合验收报告

## 环境与版本

2026-12-30，原版本已获得产品验收，详见[第一代报告](history/gen1/test-report.md)。两仓已在实测生产基线上合入原改动，本版依据 [PRD v3](prd.md)、[27 个场景](specs/stock-directory/spec.md) 和 [TD v2](design.md) 独立验证。5 组验收条件全部通过，产品验收待用户确认。点击「所有股票」后，进入匹配首只的日 K 所需的额外选股操作由 1 次降为 0 次。

[618 × 665 日线](evidence/daily-618.png) · [单栏抽屉](evidence/list-618.png) · [分类菜单](evidence/scope-618.png) · [深交所搜索](evidence/filter-618.png) · [1366 × 768 桌面](evidence/list-1366.png)。截图为本地 Chromium 运行候选前端，使用模拟行情和模拟账号。

| 仓库 | 第二代候选提交 | Git 树 | 独立测试 / 构建编号 |
| --- | --- | --- | --- |
| QuantLab | 921a0dd167cb8b65a88a8e9e3cb6e142b192c1cf | b556cd4a28e789489c51844634911558443c48b3 | 3 / 4 |
| QuantLab-FE | 2958332f07acf0ffa26971f2553e660bfcb77f7b | 53b888c451fd60fe3bdb80959d2f291734157e6a | 8 / 9 |

两仓均在已绑定工作树通过 test 准入。按 [工作树记录](isolation.json) 分别从同一仓的已复核提交导出，逐次比对提交、树、代次和摘要。主仓使用 retained-v1 84e82c2，两个工作树使用 retained-v1 v1.0.0 aec43e9。对照原版复核 range-diff，后端补丁未变，前端沿用现有刷新、重试和登录流程。运行环境为 macOS 26.5.1 arm64，Node 26.9.0、npm 11.19.1、Playwright 1.61.0、Go 1.25.0、Python 3.9.6、临时 PostgreSQL 16.16。

| 项目 | 运行目录 | 依赖校验 |
| --- | --- | --- |
| 后端测试 | /private/tmp/ql-asd2-QuantLab-align-stock-directory-921a0dd1-test-3 | SHA-256 (shasum -a 256 go.mod go.sum go.work go.work.sum) be5274f7593e3c8a2f936e89242db9e3f93bd8170ce30adf89a8dd2cfa1f97d9 |
| 后端构建 | /private/tmp/ql-asd2-QuantLab-align-stock-directory-921a0dd1-build-4 | 同测试，前后未变 |
| 前端测试 | /private/tmp/ql-asd2-QuantLab-FE-align-stock-directory-2958332f-test-8 | package-lock.json SHA-256 5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c |
| 前端构建 | /private/tmp/ql-asd2-QuantLab-FE-align-stock-directory-2958332f-build-9 | 同测试，前后未变 |

## AC、场景、命令、预期、实测、结论与证据

先按 PRD 的入口、操作与预期核对样例顺序、首末边界、异常和返回路径。独立复验预期如下。从 618×665 或 1366×768 的资金流向带 2026-12-14 进入，默认东百集团 1/12。只切深交所并输入 002 时原图保留，位置 0/3。点万润科技后应为 2/3，下一只应到潮宏基 3/3 并禁用，日期和资金流向返回地址不变。 实库预期另存于后端测试目录 ac-1.5.txt。测试表中每行的编号和名称均对应 PRD 同行的前置条件与操作。

| 场景 | 预期 | 实测 | 脚本 | 结论 |
| --- | --- | --- | --- | --- |
| AC-1.1 · 全部股票直达 | 无需再点击股票，直接进入 600693 的个股详情和日 K。地址、名称、代码、主副图和当前行一致。无中间目录、重复标题或第二组行情导航 | 从行情导航进入后地址随首条变为 /markets/600693，当前行、东百集团、日 K 与成交量一致。额外选股从 1 次降为 0 次。 | D、V、E | 通过 |
| AC-1.1 · 按入口搜索 | 首只为 002493，名单保留 002 和匹配顺序，未混入其他股票 | 入口 q=002 选中 002493，名单保留 002，002654 在后。 | D | 通过 |
| AC-1.1 · 自选及组合条件 | 默认首只分别为 000620 和 002654，遵循自选顺序，范围和关键词可见 | 初次和再次进入都按本次身份读取。无词进入 000620，带 002 进入 002654。 | D、W | 通过 |
| AC-1.1 · 指定个股优先 | 仍看 000620，不因名单到达而跳回首只 | 直达并刷新 000620 仍为该股，未用公共首条覆盖。 | D、N | 通过 |
| AC-1.2 · 宽屏单栏 | 左侧一行一股、右侧为同一详情看板，数字分页可用，打开后保留所在页。选股只更新当前标的，匹配行高亮，无多列网格或加载更多 | 1366 × 768 左栏 10 行，1440 × 900 为 13 行，1920 × 1080 为 16 行。数字翻页、收放、键盘选行与右侧图联动。 | S、D、V、E | 通过 |
| AC-1.2 · 窄屏看图 | 默认看日 K，列表入口可见。单栏抽屉选股后收起，再开定位已选页。取消后保留原股并将焦点交还列表按钮。图表、翻页和最后一行可达，整页无横向滚动 | 618 × 665 默认看图，抽屉 9 行。390、320 宽和 320 × 248 短屏验证行、分页可达，选股关闭，Esc 分级关闭并恢复焦点，无整页横向溢出。 | D、S、V、E | 通过 |
| AC-1.2 · 行内容和焦点 | 名称、代码和可用附加信息可辨，缺名或名称同代码时只展示一次代码，无空分隔符。选股与星标焦点分开，星标热区至少 44 × 44 CSS 像素 | 600466 只出现一次，缺失信息无多余分隔符，长内容可触控展开。行与星标可分别操作，星标热区至少 44 × 44。 | D、S | 通过 |
| AC-1.3 · 搜索和切换 | 检索和切范围从第一页开始，切范围清空关键词。除明确选股外仍看 600693，当前股不在可见页时无错误高亮，重排保留筛选及当前股 | 筛选后当前股排第 12 时仍浏览第 1 页，下一只从原股到第 13 只。切范围清词，改变宽度不改当前股。 | D、H、S | 通过 |
| AC-1.3 · 独立星标 | 不切股，保留搜索和仍有效的浏览页，星标、操作名称、选中状态与完整自选计数同步，分别沿用本机或当前账号。移出后仍可看该股，不再将其标为名单成员 | 第二页加星、移除与标题同步，浏览页和当前图保留。游客本地写，模拟账户按身份读回。并发点同股只提交一次。 | D、W、S | 通过 |
| AC-1.3 · 公式选股 | 说明保存位置，游客进入 guest-watchlist，登录用户进入 watchlist，沿用完整自选池，与当前个股的选股入口区分 | 游客经模拟登录保留 next，账号直接进入。两种身份均验证实际带入 600693、000620、002654。筛到零行仍可用完整非空池，空池隐藏，单股及公式批次入口独立。 | D、N、R | 通过 |
| AC-1.3 · 旧入口和日期 | 兼容旧入口，自动进入东百集团日 K。初始保留自选与搜索，清空后仍在自选，切股沿用显式日期。无日期入口不自动补日期 | 旧自选入口保留东百和 2026-12-14，清词选股仍保留范围及显式日期。无日期时不写入快照日期。 | D、N、R、E | 通过 |
| AC-1.3 · 返回不循环 | 看板返回原行情页并保留适用参数，无站内来源时看板返回市场全景并透传显式日期。站内来源后退不经过自动选股中间页，不循环、不逐只倒退 | 资金流向连换三股后后退一次回资金页，前进到末股。直开详情返回全景，保留适用日期。 | D、V、E | 通过 |
| AC-1.3 · 其他详情来源 | 保留已有明确来源及其返回规则，公式不重跑。直接打开个股且无来源时返回市场全景，保留显式日期 | 从板块返回后可再回资金页，榜单及 ETF 来源保持，公式返回原结果与所在页，不重复计算。 | D、N、R | 通过 |
| AC-1.4 · 初始加载与乱序 | 等待时显示加载状态，只按最新有效身份和条件选首只，不闪现无关图表或沿用其他账号自选 | 入口等待本次结果。切换账号、迟到的读取和 401 不覆盖新账号、不串用新凭据。同账号续期仍可重试。 | D、N、W | 通过 |
| AC-1.4 · 没有匹配 | 说明没有匹配，不自动退到其他范围。清空后按原范围第一只进入。已有当前股时清空只恢复名单 | 无结果提示可清空。空入口清空后按原范围自动进入，已经看图时只恢复名单。 | D、H | 通过 |
| AC-1.4 · 自选为空 | 不展示任意行情或自选选股入口，提示可从全部股票添加。主动切换后才进入全部股票第一只 | 空自选只显示添加引导，未加载无关行情，主动切到全部后进入第一只。 | D | 通过 |
| AC-1.4 · 全部股票为空 | 提示暂无可用股票，允许重试或返回，不构造代码或行情 | 公共空页显示暂无股票，可重试或返回，未生成个股地址。 | D | 通过 |
| AC-1.4 · 首次加载失败 | 区分失败和空状态，保留条件，不擅自换名单。成功后才选首只 | 公共查询失败、账号加载失败及异常首条均未回退到其他股票。重试有效条件后才打开详情。 | D、W | 通过 |
| AC-1.4 · 首只没有行情 | 明示该股为空或失败，保留代码和名单，不自动跳过或显示其他股票的 K 线。失败可重试，仍可选另一只 | 首只空行情未跳过，缺日显示实际交易日，失败可重试或另选。旧响应未替换新股行情。 | D、R | 通过 |
| AC-1.4 · 翻页或星标失败 | 保留原页、当前图与已确认星标计数，按失败操作恢复，重试不重复加入 | 翻页失败保留原页。自选有已确认行时刷新失败仍保留列表并提示，空池更新时不误报空态。拒绝、丢失回复、写后读失败时保留确认状态，重试未重复加星或反向操作。 | D、W、H、S | 通过 |
| AC-1.5 · 范围下拉与搜索 | 范围单选依次为全部股票、自选（完整计数）、上交所、深交所、北交所。搜索仅过滤深交所，原单栏显示结果，无第二个搜索入口或候选弹层。操作下拉和输入框时快捷键不会切股 | 仅一个范围框和一个搜索框，顺序为全部、自选及完整计数、沪、深、北。触控、键盘和 Esc 可用，输入不误切股。 | D、N、V | 通过 |
| AC-1.5 · 按交易所取首只 | 均只按深交所匹配顺序选 002493，保留范围与适用关键词。未限定交易所时仍按全部原序，指定代码的详情优先显示该股 | 实库默认 600232，SZSE 无词匹配 21 只，带 002 匹配 20 只，两次首只均为 002493。 | D、B、P | 通过 |
| AC-1.5 · 切范围保留当前股 | 切换时清空关键词，展示深交所第一页。保留当前图、日期和来源，提示当前股不在名单，禁用上一只与下一只。重开维持范围，选股后才更新行情及位置 | 切深交所后保留 600693，范围外提示且相邻按钮禁用。搜索 002 后位置为 0/3，选 002654 后为 2/3，再到 002345 为 3/3，日期和资金页来源未变。 | D、H、V | 通过 |
| AC-1.5 · 分页与相邻切股 | 按匹配总数显示 3 页，手动翻页不切图。依次定位第 10 和第 9 只，末页 2 只，前后边界不循环，其他交易所不进入名单或相邻切股 | 实库筛后 9、9、2 行。第 9、10、9 只依次为 002007、002008、002007。首末越界停住，异所锚点为 missing，手动翻页不改行情。 | D、H、B、P | 通过 |
| AC-1.5 · 跨市场自选 | 自选计数增加一只，按当前身份原规则显示三个交易所的自选，搜索只过滤自选。用自选做公式选股仍使用完整池，公式批次名单不加分类下拉 | 北交所样例加星后自选含沪深北，搜名称仅过滤自选。公式使用完整自选池，原批次无范围下拉。 | D、N | 通过 |
| AC-1.5 · 未知交易所 | 全部和自选保留该股，不按代码猜交易所，不进入任何具体交易所结果，代码仅出现一次 | 600466 在全部和自选内可见。临时表三个无有效交易所的样例在三所结果中均为 0，未按代码推断。 | D、P | 通过 |
| AC-1.5 · 范围为空或失败 | 区分交易所暂无股票、没有匹配及请求失败。清空只移除关键词，重试沿用当前条件，旧响应不覆盖。未选股时等待有效首条，已看图时保留当前股，不自动切到全部 | 空所、无匹配、未生效范围、请求失败分开处理。沪深沪乱序和旧重试均未污染新条件。无效参数返回 400，缺范围确认的服务响应被网关拒绝。 | D、H、A、B、P | 通过 |

### 命令与结果

前端在测试导出 8 中按锁离线安装。A 为类型、全量 ESLint 和 Node 单元测试，具体文件见 [gates.json](gates.json) 的 testCommand。D、N、S、W、H 分别为 directory、navigation、sidebar、watchlist、scope。R 为日期、公式返回、资金、行情和市场宽度。V、E 为本轮独立补测，脚本保存在测试导出目录。

```sh
npm ci --offline --no-audit --no-fund
./node_modules/.bin/tsc --noEmit --pretty false
npm run lint
npm run test:formula
node --test scripts/stock-*.test.mjs scripts/screen-navigation.test.mjs scripts/query-display.test.mjs scripts/screen-session.test.mjs
SIDEBAR_ORIGIN=http://127.0.0.1:53015 SIDEBAR_LIVE=http://127.0.0.1:53048 node --test --test-concurrency=2 scripts/stock-{directory,navigation,sidebar,watchlist,scope}.browser.mjs
node --test --test-concurrency=2 scripts/{market-overview-date,screen-return,fund-rankings,stock-data}.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
VITE_MARKET_BREADTH=false node --test --test-name-pattern="disabled flag" scripts/breadth.browser.mjs
node --input-type=module < stock-directory-visual.mjs
node --test stock-directory-acceptance.mjs
```

- A 通过，29 项单元测试和 3 项公式可用性检查。D、N、S、W、H 共 73 项，R 共 46 + 7 + 1 项，合计 127 项浏览器回归，失败、取消和跳过均为 0。集成用例实际连接上述两个本机端口。
- V 另测 2 个窗口。618 宽首屏先请求 1 条，再按代码定位 1 条，打开抽屉时按 9 行定位。1366 宽显示 10 行。E 另测旧入口保留原词和日期、从全景选第二页并按 Enter 后直接后退、三个窄屏触控选股并重开，5 项通过。前端原始日志位于 /private/tmp/ql-asd2-{finalcore,finalother}.log。
- B 在后端测试导出 3 运行。环境变量 SIDEBAR_TEST_DSN、QL_RESEARCH_TEST_DSN 和 COMMUNITY_TEST_DSN 仅指向本机相应临时数据库。16 个 Sidebar 测试和 39 个应用与接口测试及 2 个相邻网关集成测试通过，无跳过。8 个包 go vet 通过。完整命令和日志见 test-commands.sh、verify.log、sidebar-tests.log、service-tests.log、adjacent-tests.log。

```sh
GOPROXY=off GIN_MODE=release go test -count=1 -v ./app/market/internal/server ./app/market/infrastructure/postgres ./app/gateway/interfaces/handler -run '^TestSidebar'
GOPROXY=off GIN_MODE=release go test -count=1 -v ./app/market/application/market ./app/market/tests
GOPROXY=off GIN_MODE=release go test -count=1 -tags integration -v ./app/gateway/interfaces/handler -run '^(TestCommunityReactionsHTTP|TestPortfolioWorkflow)$'
GOPROXY=off go vet ./app/market/interfaces/grpc ./app/market/application/market ./app/market/internal/logic ./app/market/internal/server ./app/market/infrastructure/postgres ./app/market/pb ./app/market/testdata ./app/gateway/interfaces/handler
```

P 的两个服务分别用 62 行混排数据和 5266 行数据建立临时表。服务启动命令各自独立执行，端口由本机分配，复验时用新端口替换前端命令内的地址。具体见 joint-commands.txt、live5266.py、directory-probe.py。

```sh
GIN_MODE=release GOPROXY=off SIDEBAR_SERVE=1 go test -count=1 -timeout 90m -v ./app/gateway/interfaces/handler -run '^TestSidebarDirectoryIntegration$'
GIN_MODE=release GOPROXY=off python3 live5266.py
python3 directory-probe.py
```

24 项 HTTP 断言通过。实测分页、定位、首末、未知交易所、空页标记、非法与重复参数和旧游标兼容，详见 directory-probe.log。5266 行下第 317、586 页均为 1 次 RPC、2 条 SQL，分别为 6.51 和 5.55 毫秒，详见 live5266/market 的最后一组。仅为本机单次观测。联调完成后已停止专用服务和临时数据库。

### 构建与逐文件核对

下列命令分别在前端导出 9 与后端导出 4 执行。前端 npm run build 包含 tsc、Vite 和 4 项 dist 浏览器回归，均通过。日志为 /private/tmp/ql-asd2-finalbuild.log。后端构建日志为 build.log。

```sh
npm ci --offline --no-audit --no-fund && npm run build && COPYFILE_DISABLE=1 tar --no-mac-metadata -czf quantlab-fe.tar.gz dist && shasum -a 256 quantlab-fe.tar.gz
```

```sh
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOMAXPROCS=4 COPYFILE_DISABLE=1 GOPROXY=off
mkdir -p dist
go build -trimpath -buildvcs=false -ldflags='-s -w' -o dist/market ./app/market
go build -trimpath -buildvcs=false -ldflags='-s -w' -o dist/gateway ./app/gateway
tar --no-mac-metadata -czf dist/stock-directory-services-linux-amd64.tar.gz -C dist market gateway
```

| 构建目录内文件 | SHA-256 | 复核 |
| --- | --- | --- |
| quantlab-fe.tar.gz | 0a391f705459bed264772b0f06403e18f37bc62f2597ffe7acc62d145583d91d | 1,383,818 字节。116 个普通文件与 dist 目录逐一匹配 |
| dist/stock-directory-services-linux-amd64.tar.gz | 52f25b2cccd6db83a281b300e6f37c426d01efcedde6a5d846aed213720f2666 | 40,600,370 字节。仅 market 与 gateway，两份静态 Linux amd64 可执行文件的权限和字节已核对 |

对实际 dist 使用 Vite preview 和 QUANTLAB_BROWSER_URL 运行 scripts/loading.browser.mjs，共 14 项通过，覆盖自选、行情、ETF 和刷新失败。核验包内入口资源、API 相对路径和旧静态资源兼容性，见[制品清单](evidence/release/packages.txt)。

## 遗留风险及复验

- [第一代验收](history/gen1/gates.json)对应前端 a17aa812 和后端 9d14be00。第二代新增基线修复并重新导出，以上结论仅指本报告两笔新提交。初次合并及定向复验见[开发记录](coding.md)。
- 09a4bcc0 的前端导出 4 核心用例中，8 项范围测试因 Vite 写入失败超时。导出 5 安装依赖时也出现 ENOSPC。只释放本次新建的工作树与失败构建中已确认身份的 node_modules，保留代码与证据。导出 6 的 8 项范围测试通过，另有 1 项游客跳转仍超时。导出 7 未用于交付。原始输出位于 /private/tmp/ql-asd2-{core,build,newcore,guest}.log。
- 独立复现显示用户会从公式入口进入登录页，旧用例只检查转瞬即逝的中间地址。仅修改测试，验证 next、提交本地模拟登录及三只代码完整导入，登录用户同样核对完整代码。应用代码未改变。导出 8 所有用例通过，导出 9 重新构建且验证实际 dist。未修改登录或授权规则。
- 浏览器交互使用 Chromium 和模拟行情、账号，不涉及真实账号写入。证券查询使用真实服务和临时 PostgreSQL。未做真机、多浏览器或线上压测。未执行生产切换。
- 临时服务已停止，本机专用端口已关闭。Docker Desktop 元数据库出现 I/O 错误，临时容器 ql-asd2-pg-921a0dd1 的停止记录仍待清理，未重启共享服务。见[关停记录](evidence/release/shutdown.txt)。此项仅涉及本地测试环境。
