## 环境与版本

2027-01-01，add-community-boards，PRD v5、技术设计 v1。[15 项开发记录](coding.md)与[规格场景](specs/community-boards/spec.md)对应。后端 **c4e49443** 与前端 **7d624ab0** 组合复验通过，待用户验收。未合入、推送或部署。

- macOS arm64，Go 1.25、Node 26.9、npm 11.19.1、Playwright 1.61.0 Chromium。独立 PostgreSQL 16 回环容器，community_test 隔离 schema，boards_test 空库加载两只股票、三名测试用户和上日记录。验证时使用两个专用测试库，禁止对业务库运行夹具。
- [桌面列表](evidence/test2/desktop.png)与[日 K 弹窗](evidence/test2/dialog.png)为浏览器实拍，含合成行情和示例用户。另测 360px 窄屏。
- [后端回归](evidence/test/b-test.log)六服务 38 个含测试的包通过，[专项竞态](evidence/test/b-race.log)五包通过，[静态检查](evidence/test/b-vet.log)退出 0。[最终联调](evidence/test2/cross.log)再跑真实 Gin 路由、测试 JWT、社区及行情 gRPC、PostgreSQL 和浏览器。用户资料和公式来源另做服务分层测试。
- [前端构建](evidence/test2/f-build.log)含 5 项模拟盘回归。另有[账号重置 9 项](evidence/test2/f-reset.log)、[选股导航 10 项](evidence/test2/f-return.log)、[公式 5 项](evidence/test2/f-formula.log)、[选股和训练等 17 项](evidence/test2/f-units.log)，变更文件 ESLint 通过。

## AC、场景、命令、预期、实测、结论与证据

下表沿用规格的全局编号和 WHEN/THEN 预期。12 项 AC 共 57 个场景，按服务测试、浏览器操作和代码走查综合判定。场景数含共享断言与走查，不代表独立端到端用例数。Go 测试名对应 [b-race.log](evidence/test/b-race.log)，其他日志见 [复验目录](evidence/test2/)。

|验收项|规格场景|实测和核对依据|结果|
|---|---|---|---|
|AC-1.1 署名|#01 昵称优先、#02 用户名兜底、#03 资料不可用、#04 同名作者|TestBoardNames、TestCommunityCommentsIncludeOnlyPublicAuthorFields、TestBoardHTTP/author。检查昵称及空昵称时回退用户名、同名不同 ID、缺失和改名。三处共用公开投影，操作校验账号，未暴露私密字段。|通过|
|AC-1.2 板块|#05 默认浏览、#06 按类型归类、#07 跨页查找、#08 快速切换、#09 窄屏与键盘|TestBoardRepositories、TestBoardHTTP/feed 与 edges.log。公开范围过滤后分页 20+1，排序和删除锚点正常。无效链接回全部，慢响应未覆盖后选板块，360px 可键盘切换。|通过|
|AC-1.3 导航及加载|#10 刷新与返回、#11 板块为空、#12 加载失败、#13 内容撤下|edges.log、cross.log 和 CommunityDetail 返回路径走查。重载和评论返回保留来源，旧链接无来源回全部。翻页失败保留前页，重试接续。撤下后拒绝访问，空列表与错误分开。|通过|
|AC-1.4 发布和讨论|#14 登录后评论、#15 评论与互动、#16 评论失败、#17 发布归类、#18 预测来源|edges.log、quote.log、cross.log 和 TestBoardHTTP。各板块预选、访客登录回跳地址、评论失败保稿及重试、两用户赞藏撤销通过。核对发布按最终类型归类与后端禁止冒充预测。|通过|
|AC-1.5 卡片与主题|#19 观点只说一次、#20 保留作者理由、#21 差异化标签、#22 公式主题|TestBoardLegacyPrediction、TestBoardHTTP/tags、TestBoardRepositories、f-boards.log、f-tags.log。核对可验证的系统句去重、独立理由及分类标签。第四项和重复提交无效。修复后三主题等序显示，选满有提示。|通过|
|AC-1.6 投票交互|#23 首次投票、#24 单边票数、#25 多入口同步、#26 登录与换号、#27 跨日与历史、#28 异常核对、#29 投前看统计、#30 暂无投票、#31 弹窗投票|cross.log、f-boards.log、edges.log、dialog.log、quote.log。投前 62.5% 与 37.5%，零票仅提示暂无投票。单边 100.0% 与 0.0%。卡片、弹窗共享状态，已投收起按钮。断网核对、身份隔离、失焦返回刷新与到期关闭按测试和组件走查核实。|通过|
|AC-1.7 公式工具|#32 公式选股、#33 公式训练、#34 旧帖与不适用公式、#35 保护草稿与权限、#36 独立操作|TestBoardSources、TestBoardVerifyExecution、TestBoardProfile、f-tools.log、return.log。两种计算口径及多行表达式随版本传递，点击前零写入，409 显示变化。旧帖按公开性和用途核验，失效不随机替换。取消草稿复制和返回均无执行请求。|通过|
|AC-1.8 我的发布|#37 跨板块查看、#38 按板块管理、#39 列表恢复、#40 登录隔离|TestBoardRepositories 与 edges.log。本人 20+1，按板块刷新后可退回原公共板块。空列表和加载重试独立，换号取消旧确认框，后端按身份取数。|通过|
|AC-1.9 删除|#41 核对与取消、#42 确认删除、#43 旧链接和并发、#44 保留关联内容、#45 越权与失效、#46 失败与结果未知|TestBoardShared、TestBoardRepositories、cross.log、edges.log 与 f-boards.log。取消无请求，丢响应一次写和一次核对，拒绝时保留帖子。撤下后讨论不可读写，重复删除、并发及越权受控。同股另一帖仍有原比例，再分享返回冲突。走查事务仅撤下社区内容。|通过|
|AC-1.10 密度|#47 桌面首屏、#48 长内容与窄屏|f-boards.log、edges.log 和 desktop.png。1095×978 卡片上下各 6px，第四个标题底部 665.42px。360px 无页面横向滚动，检查预览两行与详情完整原文。|通过|
|AC-1.11 日 K 弹窗|#49 从卡片看图、#50 独立入口与返回、#51 行情与投票独立、#52 过期与切换|dialog.log、f-boards.log、edges.log。标题和看 K 线入口可独立打开图表，截止原日、开高低收和理由可见。投后保留画布，Esc 恢复焦点。行情失败仍可看统计，历史弹窗无按钮。检查图表按股票与日期隔离查询。|通过|
|AC-1.12 每日票池|#53 同股同日共享、#54 不同股票独立、#55 按发布日截止、#56 次日重新统计、#57 日期异常与历史保留|TestBoardShared、TestBoardLegacyPrediction 和 boundary.log。两帖共享，第三人投后 66.7% 与 33.3%，八次并发反选未改写结果。不同代码独立，改名保留票池。数据库拒绝昨日及明日，今日空池到单边再到均分，昨日保持不变。检查自然日逻辑无交易日过滤，缺日期不补成今日。|通过|

### 复现命令

在下方相应导出目录执行。两库连接由 COMMUNITY_TEST_DSN、BOARDS_TEST_DSN 注入，限定 127.0.0.1 的独立测试容器。COMMUNITY_TEST_FE 和 BOARDS_TEST_FE 指向相应前端测试导出，COMMUNITY_BASE_URL 对应回环 Vite。首轮端口 5217，复验 5227。E 指向规格目录下 evidence/test2 的绝对路径。额外测试仅使用外部脚本和测试文件覆盖，产品源码保持导出状态。

```bash
# 后端测试目录，首轮六服务
go test -p 4 -count=1 ./app/{gateway,community,market,user,training,formula}/... >$E/../test/b-test.log 2>&1
go test -count=1 -race -v -run 'TestBoard|TestCommunity' ./app/community/tests ./app/gateway/interfaces/handler ./app/user/internal/server ./app/market/internal/server ./app/training/infrastructure/formula >$E/../test/b-race.log 2>&1
go vet ./app/{gateway,community,market,user,training,formula}/... >$E/../test/b-vet.log 2>&1
# 最终两仓组合和独立数据库日期边界
go test -race -count=1 -v -run 'TestBoardShared|TestCommunityReactionsBrowser' ./app/gateway/interfaces/handler
go test -count=1 -race -overlay="$E/overlay.json" -run TestBoardDailyBoundaryEvidence -v ./app/gateway/interfaces/handler
# 前端测试目录
npm ci --offline --ignore-scripts
node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5227 --strictPort
# 另一个终端，同目录及环境
node scripts/boards.tags.mjs
node scripts/boards.browser.mjs
node scripts/boards.tools.mjs
node "$E/../test/edges.mjs"
node "$E/../test/quote.mjs"
node scripts/password-reset.browser.mjs
npm run test:formula
node --test scripts/{screen-diagnostic,screen-navigation,screen-session,training-model,training-quote,personal-formulas}.test.mjs
npx --no-install eslint $(git -C /Users/agoxq/.devflow/worktrees/7d19cd62cc4ac83536560a3e/QuantLab-FE diff --name-only a7b5752cbf8bdbe68dd1aa161491dacf356ace7f HEAD|grep -E '\.(tsx?|mjs)$')
node scripts/screen-return.browser.mjs
node "$E/dialog.mjs"
node "$E/return.mjs"
```

## 遗留风险及复验

- 首轮前端 73695d43 在 AC-1.5 #22 [复现详情漏主题](evidence/test/f-tags-red.log)。回开发补充详情主题、选择上限提示，使用新目录重新试合、导出、[验证](evidence/test2/f-tags.log)与构建。首轮前端清单作废，后端未更改。edges-fixture 日志保留调整测试选择器、换号预期和异步等待的过程，修订后[重跑通过](evidence/test2/edges.log)。
- [板块及弹窗](evidence/test2/f-boards.log)、[窄屏投票](evidence/test2/dialog.log)、[行情页](evidence/test2/quote.log)使用受控响应。截止通过模拟服务器时间和[真实数据库相邻日期](evidence/test2/boundary.log)验证，没有实际等到零点。访客路径核对登录目的地址和零写入，未接入线上登录。未用生产股票或真实用户账户。
- [公式选股和训练](evidence/test2/f-tools.log)、[草稿取消与返回](evidence/test2/return.log)采用浏览器契约夹具，结合网关版本校验、训练适配与公式服务包测试。未连接线上行情执行选股或创建真实训练。权限分支、异常日期、未发布过滤及旧帖兼容部分通过分层断言与代码走查覆盖。
- npm 提示部分依赖安装脚本未授权，未变更本机授权。离线安装、构建及浏览器测试均成功。

## 整版清单与验证（retained-v2 生产交付）

两个目标均为 refs/heads/dev、manual，仅含 add-community-boards。两次 status 无未决操作。生产版本依据 [最近部署读回](../archive/2027-01-01-add-admin-password-reset-link/evidence/deploy-01/confirmed.log)及同目录两份 delivered 回执，未重新登录生产环境。后端实发 d31ecca24af1397c0425de6a2261efa48165fc79 至 fe798b2f 仅有规格归档，前端实发等于主干。两仓比较应用代码均无其他待发项，未纳入共享工作区编辑。试合前、冻结和测试结束复查远端一致。生产操作前仍需重新核实实际基线、制品与授权。

后端仅 app/user/pb/user.pb.go 存在文本冲突。按整合后的 user.proto 用 libprotoc 33.2 和 Go 插件重新生成消息及 gRPC 绑定，保留主干 CheckSession、密码重置和社区公开署名。其余 56 文件差异与开发提交一致，[试合回归](evidence/test/b-stage-regression.log)通过。前端 22 文件差异逐字节一致。将来交付需先更新社区表结构及后端服务、网关，再更新前端。需协调旧页面分享接口新增日期字段的兼容窗口，切换后提醒旧标签页刷新。两仓联合验收。

### QuantLab · prod/quantlab.wang/backend

- 生产修订 reset-d31ecca2-0101-01，应用等价基线与远端主干均为 `fe798b2f9f40417e8a89e82c29a6ac4cbb86e54e`。[远端复查](evidence/test2/b-final.log)
- 第 1 代基线 `6cb652c93dddaa8dc10d6587426e2d5a6fa9976a`，来源 `9f602f235bb48d5be9b2e8e34afd2d13eeed544e`。[来源及差异复核](evidence/test/b-plan.json)
- [清单 R](evidence/test/b-freeze-result.json) `9c060cd28840b9aad15cd1ded306d7f49a5e9a450ec9cfd90045ede63886c73c`
- 候选 H `c4e49443290cf80222bcc446f8daaf26d8737269`，树 `d2ea7e53dedca5752b6432bf4f740672596166ea`，整版差异 SHA-256 `cbf780e25031828f4447805fd59ad28ec9b715795d23491fd7a68f0ad5b0b29e`
- [测试导出](evidence/test/b-export-test-result.json) `f3ca27e563e64f219805f4a506cf454b`，目录 `/Users/agoxq/.devflow/test-runs/boards-0101-g1-b-test`
- [构建导出](evidence/test/b-export-build-result.json) `1feb4ab4272e4fa58bf3be0f6284c0b8`，目录 `/Users/agoxq/.devflow/test-runs/boards-0101-g1-b-build`
- 两次导出核实同一清单、提交和树。[依赖锁](evidence/test/b-lock-test.log)与构建逐字节相同。[构建记录](evidence/test/b-build.log)与[制品校验](evidence/test/b.sha256)复核通过。

```bash
mkdir bin; export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
go build -p 4 -trimpath -ldflags='-s -w' -o bin/ ./app/{user,community,market,formula,training,gateway}
cp deploy/schema/quantlab_community.sql bin/
shasum -a 256 bin/*
tar czf community-linux-amd64.tar.gz bin
shasum -a 256 community-linux-amd64.tar.gz |tee $E/b.sha256
```

制品 SHA-256 与文件名为 `c00c318ec34c1810ab31be22783cee1d0f9895bb7a4bf96c271eade1cb452874  community-linux-amd64.tar.gz`。

### QuantLab-FE · prod/quantlab.wang/web

- 生产修订 web-reset-7259c8c1-0101-01，应用等价基线与远端主干均为 `7259c8c1469c9649bce7efe3b765df0f7748489b`。[远端复查](evidence/test2/f-final.log)
- 第 1 代基线 `a7b5752cbf8bdbe68dd1aa161491dacf356ace7f`，来源 `959bd13fd177749569f600c682b39343dff82ccb`。[来源及差异复核](evidence/test2/f-plan.json)
- [清单 R](evidence/test2/f-freeze-result.json) `ac087458172b1d8ea821b19de003bfc91a4d9b31fab699ac7692ea0d33ae19e6`
- 候选 H `7d624ab0169e95398eae6de1acb94d8124d05836`，树 `86f8344e83653618a419751f3e583b86fac4cec2`，整版差异 SHA-256 `3dbc742612f3476ac9b0533a61377028364314972826bdd217fae98b0ca50206`
- [测试导出](evidence/test2/f-export-test-result.json) `afb874cba15c471aa88b5d77559e2368`，目录 `/Users/agoxq/.devflow/test-runs/boards-0101-g1-fix-f-test`
- [构建导出](evidence/test2/f-export-build-result.json) `16ba0ae7f5604a7986bd77e72436efd0`，目录 `/Users/agoxq/.devflow/test-runs/boards-0101-g1-fix-f-build`
- 两次导出核实同一清单、提交和树。[依赖锁](evidence/test2/f-lock-test.log)与构建逐字节相同。[构建记录](evidence/test2/f-build.log)与[制品校验](evidence/test2/f.sha256)复核通过。

```bash
npm ci --offline --no-audit --no-fund
VITE_FORWARD_ENABLED=true npm run build
tar czf community-web.tar.gz dist; shasum -a 256 community-web.tar.gz|tee $E/f.sha256
```

制品 SHA-256 与文件名为 `4840d231e466251b32a3a8772bfa136dd43b3b2be73e91d08fafe6aa0b29f13b  community-web.tar.gz`。


