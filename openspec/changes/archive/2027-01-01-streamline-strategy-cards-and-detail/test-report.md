# 策略卡片与详情 · Test 报告

2027-01-01，QuantLab-FE 第 1 代。7 项要求的 21 个场景通过前端验证。整版仅含 streamline-strategy-cards-and-detail，待产品验收。未合入、未部署。

[策略卡片](evidence/test-v1/web-list.png) · [详情 375](evidence/test-v1/web-375.png) · [详情 618×665](evidence/test-v1/web-618.png) · [桌面详情](evidence/test-v1/web-1280.png) · [历史版本](evidence/test-v1/history.png)

## 环境与版本

- 采用 retained-v2，目标为 github.com/agoXQ/QuantLab-FE 的 refs/heads/dev，prod/quantlab.wang/web 手动交付。浏览器访问本地开发服务 5278 和构建包预览 5281。业务接口用 Playwright 拦截，独立夹具使用 Chromium 149.0.7827.55。生产仅读取当前静态目录与入口摘要。
- Node v26.9.0，npm 11.19.1，两个导出独立离线 npm ci。package-lock.json SHA-256 为 0d38f6305b3baf52f5d7d1c94d44eb63d7951d6c4587683a2ecfd4239cb2f0d9。开发与构建均开启 VITE_FORWARD_ENABLED=true。[版本](evidence/test-v1/versions.log) · [实际命令和路径](evidence/test-v1/commands.md)
- 预期在试合前按已确认的 PRD、规格及 TD v1.1 固定，见[原始场景](evidence/test-v1/expectations.md)。测试分支、独立导出和产物范围见末节。

## AC、场景、命令、预期、实测、结论与证据

|执行内容|实测与证据|
|---|---|
|静态检查与构建|[npm run lint](evidence/test-v1/lint.log)、[tsc -b](evidence/test-v1/tsc.log)、[npm run build](evidence/test-v1/build.log) 均退出 0，含模拟盘构建检查 5/5|
|U · node --test scripts/*.test.mjs|[130/130](evidence/test-v1/unit.log)，包括回测摘要归属和规则模型|
|R · node --test --test-concurrency=2，11 个浏览器脚本|[122/122](evidence/test-v1/regression.log)，包括策略、选股、版本、独立训练记录、删除及结算|
|D · 构建包上的 strategy-review.browser.mjs|[24/24](evidence/test-v1/dist-review.log)，重复验证 R 的产品用例，依赖源模块的 scroll-and-legacy、account-change 仅在 R 运行|
|I · node acceptance.mjs|[独立脚本](evidence/test-v1/acceptance.mjs) · [6/6](evidence/test-v1/acceptance.log)，用另一组 ID 验证权限、请求范围和实际跳转|
|线上功能交叉回归|构建包 [unified.browser.mjs](evidence/test-v1/unified.log) 多宽度通过，[SQL_TEST_DIST=1](evidence/test-v1/sql.log) 管理员 SQL 控制台 10 项通过|

表中数字及英文名称对应上述日志中的测试名称。D 的数字编号来自 scripts/strategy-review.browser.mjs。各批次存在重复覆盖，不累计为独立场景。

|要求|场景|预期|观察结果|结论与证据|
|---|---|---|---|---|
|AC-01|按钮与窄屏|等高描边，回测强调，更多菜单可操作|375、618、1280 宽下按钮可达，无页面横溢，历史版保留编辑最新版|通过 D 2.3、layout|
|AC-01|其他入口|组合、广场和访客保留原有权限|访客广场没有新增作者操作，非作者详情可复制，无分享和编辑|通过 D 2.3、I guest square、non-owner|
|AC-02|多版切换|一张卡独立换版，曲线和指标同源|首卡切至历史 v2，仍标明当前 v3，第二张卡与列表状态保留|通过 D 1.1、1.2、list-state，U 1.2 completed jobs|
|AC-02|单版和草稿|单版无多余选择，空版禁用依赖版本的操作|单版直接展示，草稿可编辑和看详情，不能用空版本执行|通过 D 1.1、directory-limit|
|AC-02|加载与重试|目录延迟或失败时保留上下文|加载失败可局部重试，能读取多页版本|通过 D 1.1、directory-limit|
|AC-02|空结果与迟到响应|无数据不复用旧图，迟到响应不得覆盖|空结果、请求失败分开呈现，快速切回后保留所选版数据|通过 D 1.2、report-error|
|AC-03|详情和回测|所选版本贯穿详情和执行，普通链接保留全版统计|显式版本带入回测、选股、训练、试算，独立样本 version_id=86 跳至模拟盘 version=86，旧链接可看全部|通过 D 1.3、historical-run、old-version-backtest、3.4，I links|
|AC-03|编辑边界|浏览历史版，编辑始终进入最新版|显示编辑最新版，实际编辑页打开当前版，浏览未保存历史内容|通过 I history edit、D 1.3|
|AC-03|版本不可用|拒绝无效来源，不静默执行其他版|不合法深链停止执行，受限版本的顶部和行内操作均受限|通过 D deep-link，R account-change、strategy-version-scope，I denied execution|
|AC-04|公开策略|卡片直接预填，关闭不提交，成功打开帖子|预填标题和研究笔记，取消零发帖，确认跳转 /community/89，未重复公开|通过 D 2.1、community-sharing|
|AC-04|私有策略|先提示公开影响，取消零写入，确认先公开|取消后公开次数为零，确认后按当前版公开，再提交帖子|通过 D 2.2、verified-share|
|AC-04|历史版本|主动切回当前版才可发帖|v2 分享时提示切回 v3，手动确认才进入发布窗口|通过 D 2.1、verified-share|
|AC-04|发布异常|版本变化、权限变化或公开失败时阻断|版本变化保留标题，公开失败或结果未知均未发帖，重复点击受控|通过 D share-conflicts、double-submit，R account-change|
|AC-04|部分成功|公开成功后只重试明确失败的发帖|一次公开、两次发帖尝试，结果未知后禁止再提交|通过 D 2.2|
|AC-05|分组与切版|沿用编辑器顺序，每次只看一个面板|七类标签切换，跨版保留有效类别，旧版回到选股，长 AND 表达式完整|通过 U 3.1 all slots、D 3.2、R scroll-and-legacy、I links|
|AC-05|分批与非公式模式|按真实计划呈现条件和比例|买入出现 60% 和加仓条件，卖出含减仓、清仓，直接建仓和风控独立保留|通过 D 3.1、U 3.1 preserves staged amounts|
|AC-05|受保护与空态|无权不泄露源码，空版或失败可辨识|切换后原表达式消失，受限版无试算或隐藏条件，空态和失败可恢复|通过 D 3.2、no-version-and-retry，I denied execution|
|AC-06|选股结果|正常选股与恢复旧结果均退出跟踪|原公式执行及旧会话恢复无保存跟踪入口，无 signals 请求|通过 R 3.2 owned runs and restored results、3.2 save never replaces|
|AC-06|详情与旧链接|旧地址可打开详情，不加载批次、不触发迁移|带 signal_batch 和旧锚点可见公式，无跟踪卡片和批次请求，手动点击才进入模拟盘|通过 D 3.3、I links|
|AC-07|详情精简|去除训练统计和记录，版本表前置，保留回测|无关联训练及记录查询，版本对比在公式上方，回测计数与版本联动，缺报告不填零|通过 D 3.4、layout、partial-counts、compare-report|
|AC-07|训练仍可用|训练带入指定版本，独立记录和回测详情可达|选股训练携带 strategy_id=7 和 version_id=24，训练记录筛选分页正常，历史回测跳至 /backtests/400|通过 D 3.4，R training-filter、training-pagination，I open the selected backtest|

## 遗留风险及复验

- 前端自动化覆盖界面、请求参数和模拟响应。未对线上账户执行真实发帖、公开、回测、训练或模拟盘下单，未验证真实后端落库或服务器权限实施。历史批次没有迁移或删除。
- 私有策略公开和社区发帖分两次请求，后者失败时前者可能已经生效。未知结果先查社区记录，禁止自动重发。生产运行仍受模拟盘开关与账号权限约束。
- 本次无失败、跳过或阻塞的必要场景。更改候选需重新构建、测试及验收。合入和生产操作前分别核实目标和授权。

## 整版清单与验证（retained-v2 生产交付）

|项目|实测记录|
|---|---|
|清单 R|05fa49f3f81288b3cad0b2b28768f7c325e39ec4d96f028a6e2e1696be35cf15 · [冻结回执](evidence/test-v1/out-freeze.json)|
|唯一成员|streamline-strategy-cards-and-detail，第 1 代，源提交 147a4f5fd56e66cc850c80089adde965b3b88dc5，无跨项依赖|
|生产 P 与主干 M|均为 da55eb1bf177328e5d425777e4694ff3604eac66，生产修订 sql-0b46dae-da55eb1-05。活动目录后缀 04 与上次交付回执一致。[基线依据](evidence/test-v1/baseline.md) · [测试后复测](evidence/test-v1/observed-c.txt)|
|未决尝试与范围|[试合前](evidence/test-v1/out-status.json)和[验证后](evidence/test-v1/out-status-after.json)均无主干待发变化或未决尝试。[计划](evidence/test-v1/out-plan.json)仅含本项，其他工作树未合入的需求不在 P 到候选的差异中|
|试合 H|399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，双亲为 M 和源提交，树 c42e1e3e4872f037709069ef7418cf3a502f1b84 与开发源一致|
|差异复核|[试合](evidence/test-v1/out-stage.json)无冲突，无兼容补丁。[完整范围](evidence/test-v1/merge.txt)共 31 文件，从 P 到 H 的完整二进制差异 SHA-256 为 672a77b8eb8c3f7b1b3d34a7e802f1678e5e5e9d912ae4c715585e55d825befa，与已复核开发差异一致|
|测试导出|[769703c453ba4e5c825732571f6f75f8](evidence/test-v1/out-export-test.json) · /Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/validation-1609-test|
|构建导出|[b4ef6ac809974ff79315b4ac805fffb0](evidence/test-v1/out-export-build.json) · /Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/validation-1609-build|
|产物|两次导出 H 与树一致，安装前逐文件比较一致。[dist 文件清单](evidence/test-v1/dist.sha256) SHA-256 为 c1ad8ae0e46cb6bd17393a04f562ed0725e2fe4e9c89bd5da6d1139e39bce65b，复核 123/123 匹配。仅用于本次验证|

技术验证通过。产品验收、合入及生产授权分开记录，当前等待用户对该清单和候选提交的验收决定。
