# 策略卡片、详情布局与公式对比 · Test v2

## 环境与版本

2027-01-01，候选 `a7b5752cbf8bdbe68dd1aa161491dacf356ace7f`。必要场景 21/21 复验通过，待用户整版验收。无合入、推送、生产写入或归档。

[版本](evidence/test-v2/versions.log)为 macOS 26.5.1、Node 26.9.0、npm 11.19.1，Playwright Chromium 149.0.7827.55。使用本地 Vite、构建包和模拟账号、版本、交易计划与回测响应。生产仅只读核对版本。未操作真实账户或交易。按 [验收预期](evidence/test-v2/expectations.md) 和 [PRD 对照表](evidence/test-v2/matrix.txt) 核对，测试与构建均打开模拟盘入口。

[单版菜单](evidence/test-v2/picker-618.png) · [618×665 末行](evidence/test-v2/v1-final-618.png) · [桌面详情](evidence/test-v2/detail-1280.png) · [桌面对比](evidence/test-v2/version-1280.png) · [手机对比](evidence/test-v2/version-375.png)。对比截图为面板裁图，使用加高视口展示全部内容。布局测量使用实际测试尺寸。

## AC、场景、命令、预期、实测、结论与证据

[运行顺序](evidence/test-v2/commands.md)及[复验脚本](evidence/test-v2/retest.zsh)记录实际目录和命令。下表用例名对应 QuantLab-FE 的 scripts/strategy-review.browser.mjs 及 [12 个浏览器文件的日志](evidence/test-v2/regression.log)，单测对应 [全量日志](evidence/test-v2/unit-retest.log)。独立脚本从测试副本运行 node "$E/文件名.mjs"。另见 [acceptance-a](evidence/test-v2/acceptance-a.log)、[history-verified](evidence/test-v2/history-verified.log) 和 [draft](evidence/test-v2/draft-final.log)，对应 [acceptance.mjs](evidence/test-v2/acceptance.mjs)、[history-verified.mjs](evidence/test-v2/history-verified.mjs)、[draft.mjs](evidence/test-v2/draft.mjs)。

|场景|输入与预期|实测|证据或用例|结论|
|---|---|---|---|---|
|AC-02 · 多版切换|选择历史版，摘要同步且其他卡片不变|v6 三指标 −3.00%、−5.05%、−0.20，曲线改变。回 v9 恢复原曲线，第二卡文字未变|history-verified、1.2、list-state|通过|
|AC-02 · 单版和草稿|单版无可选项，草稿不允许切换、回测和分享|仅一版时给出当前版说明。草稿无版本按钮，回测禁用，保留原有操作边界|1.1、draft、picker-618|通过|
|AC-02 · 加载与重试|慢响应显示加载，失败允许再取|350 ms 延迟时有加载提示，500 后重试可选 v2|acceptance-a、1.1|通过|
|AC-02 · 空结果与迟到响应|缺少报告和慢回包不串版|v1 无曲线和指标，显示该版本未回测。延迟 v1 回包后 v3 仍为 27.00%|history-verified、1.2、report-error|通过|
|AC-02 · 单版首次打开及再次打开|618×665 第二卡可重复开关|卡高 175、下卡 offsetTop 754、版本栏高 30 均未变。Esc 回焦，Enter 重开，外部点击关闭|acceptance-a、1.1|通过|
|AC-02 · 多版展开与中途关闭|触屏关闭不弹回，无逐卡预取|延迟返回未重开，多版才显示箭头，首屏目录请求为 0|picker-lifecycle、acceptance-a|通过|
|AC-08 · 窄屏纵排|窄屏同宽、左距一致、末行可点|375/550/618/768 误差 0。v1 末行底边 525.75～534.07 px，底栏始于 616 px，命中 #231 链接|layout-grid、history-verified|通过|
|AC-08 · 宽屏并排|宽屏上下沿和分隔线差 ≤1 px|1280/1440/1920 顶底差 0，分类与表头底线差 0.5 px|layout-grid、acceptance-a|通过|
|AC-08 · 跨尺寸和不等长内容|跨断点不横溢，切页与规则保持|长任务号及负收益第二页在 549/550/551、999/1000/1001 保留，八档实测溢出 0|layout-stress、layout、trend-denied|通过|
|AC-09 · 按任务显示累计收益|按任务匹配收益，零值不丢失|#269 为 27.88%，失败为 —，#243 为 0.00%，#231 为 −10.54%。错版不显示，翻页显示 20.00%|acceptance-a、row-returns|通过|
|AC-09 · 走势来源和跳转|标记采样与正确报告，窄屏默认折叠|桌面展开，窄屏可用空格展开，链接指向实际来源。独立样例指向 #269|trend-view、acceptance-a|通过|
|AC-09 · 版本与全部范围|按主预览选择走势，不拼接全部版本|切换、迟到回包、翻页和全部范围后，链接与实际预览身份匹配|trend-scope、trend-view|通过|
|AC-09 · 缺失和受限数据|无权、失败或样本不可靠时不借用旧报告|访客不读私人数据，换号清除旧走势。样本无效不画线，截断保留说明，失败可重试|trend-user、trend-denied、trend-retry、partial-counts、单测|通过|
|AC-10 · 默认对比与独立选择|两版选择独立，不改变主上下文|v6 → v9 可改为 v1 → v6。预览仍为 v9，地址、任务和动作不变，新增请求 0|diff-summary、diff-touch、acceptance-a|通过|
|AC-10 · 最早版与目录边界|最早版本与目录边界配对正确|最早链接版选最近更新版，50 项加核实链接版共 51 项，禁止同端选择|diff-pair、单测 4.2|通过|
|AC-10 · 按类定位与反转|按类别汇总并随方向反转|修改 2、新增 1、移除 1。均线 5→10、仓位 8→5，反向后排序变移除、风险变新增|diff-summary、acceptance-a|通过|
|AC-10 · 分批规则与口径|分批参数和口径分列，未知内容不误判|加仓条件与比例归为同类，独立卖出、周期及口径分开比较。异常计划明确未比较|diff-plan、单测 4.4|通过|
|AC-10 · 相同内容与纯文本改动|忽略元数据和换行编码，保留有效文本差别|相同内容有提示，取消筛选可看 8 类，空白、中文、重复条件与长文本可还原|diff-text、diff-retry、单测 4.3～4.5|通过|
|AC-10 · 单版和失败恢复|单版不打开空面板，失败可恢复|v1 有说明，500 重试恢复，403 不渲染正文|diff-entry、diff-retry、history-verified|通过|
|AC-10 · 权限与陈旧数据|账号或可见权限改变立即清除旧结果|重新取数、失权、换号和退出不残留旧片段，只有执行权限不能查看源码|diff-refresh、diff-session、diff-entry|通过|
|AC-10 · 小屏阅读与返回|窄屏按类纵排，收起回焦并保留选择|1280 左右并排，618/375 组内上下排序，触屏和键盘可用，收起再开仍为所选两端，主页面无写入|diff-layout、diff-touch、acceptance-a|通过|

## 遗留风险及复验

1. [初次单测](evidence/test-v2/unit.log) 138/139。先跑测试时独立测试目录没有 dist，forward-web.test.mjs 的本地预览返回 404。保留首次导出 c93b5458e11e4921895f455fb5fa1930，[全新导出](evidence/test-v2/out-export-retest.json)核对同一提交、树和所有静态文件后引用构建目录 dist，原用例及全量 139 项全部通过。
2. [补充断言](evidence/test-v2/history.log)曾错误要求两次页面初始化均只有 GET。[请求记录](evidence/test-v2/trace.log)显示两次 POST 均为导航初始化的 /admin/sql/access 权限查询，首次发生在点击前，另一次为整页跳转。与 AppLayout.tsx 和 sqlConsole/api.ts 中 useSqlAccess 一致。修正独立脚本为核对这两次调用、切版仅 GET、面板操作零额外请求，复测通过。未改产品和仓内用例。
3. 并行回归 145 项中 144 通过，千股输入性能 P95 为 102 ms，超过原阈值 100 ms。关闭其他浏览器后，[同一用例](evidence/test-v2/isolated.log) P95 为 55.7 ms，[完整研究页文件](evidence/test-v2/research-final.log) 33/33 通过，P95 为 41.5 ms。均沿用原阈值。选股页及性能用例相对生产无改动。保留并行时的失败，负载相关性尚未证实，未将 145 项记为一次全绿。测试组有覆盖重叠。
4. 草稿初次按纯中文精确无障碍名定位按钮失败。图标也在名称内，改用卡片内的可见文字并输出无障碍快照，确认禁用状态。
5. 未验证真机 Safari、线上账户权限变动或未通知客户端的服务端撤权。未对超长公式推断语义等价。模拟接口仅用于本次页面回归。

## 整版清单与验证（retained-v2 生产交付）

- [目标](releases/targets.json) 为 github.com/agoXQ/QuantLab-FE，refs/heads/dev，prod/quantlab.wang/web，手动发布。[试合前](evidence/test-v2/observed-a.txt)、[冻结前](evidence/test-v2/observed-b.txt)和[验收前](evidence/test-v2/observed-c.txt)核对生产和主干，P=M=`1977399120d4c0d9ac67a53a9546f9cdfd2c8c24`。修订 web-panels-19773991-0101-01，链接身份及站内外入口摘要与已归档的 2027-01-01-align-responsive-workspace-panels 成功记录一致。
- [状态](evidence/test-v2/out-status.json)无未决尝试，生产到 dev 无差异。[计划](evidence/test-v2/out-plan.json)仅含 `refine-strategy-picker-and-detail-layout`，其他未合入分支不在候选内，无撤销项、同版依赖或后端改动。开发起点 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，第 1 代来源 c10044d9aeeca266b3ebf71a53992cda880c4157 含前一提交 b70022eb7274d7968614699e398bc20a835de2c5。
- [试合](evidence/test-v2/out-stage.json)无冲突。[双向比较](evidence/test-v2/merge.txt)确定保留线上 8 个文件及开发 15 个文件，未额外修改。[布局](evidence/test-v2/stage-panel.log) 4/4 和[策略](evidence/test-v2/stage-strategy.log) 6/6 均通过。第一次 freeze 多传 --path 被拒，按登记路径重新执行。[冻结清单](evidence/test-v2/out-freeze.json) R 为 `d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70`。H 为 `a7b5752cbf8bdbe68dd1aa161491dacf356ace7f`，父提交依次为 M 和开发来源，树为 `83b8372419f22467fd9c5928d369962923ba3507`，P 到 H 的完整差异 SHA-256 为 `4f6a82d2561c4ba1b88a4f3223c9a106cc5b9655eab53c64d7f52352a5e8d3a3`。
- 测试 run d19a3de5a554447b829a0046d01f5ed5，目录 `/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-retest`。[依赖](evidence/test-v2/ci-retest.log)、[lint](evidence/test-v2/lint-retest.log)、[tsc -b](evidence/test-v2/tsc-retest.log) 均成功，tsc 无输出。两份 package-lock.json 的 SHA-256 为 0d38f6305b3baf52f5d7d1c94d44eb63d7951d6c4587683a2ecfd4239cb2f0d9。使用 npm ci --offline --no-audit --no-fund，未放开安装脚本策略。
- [构建 run](evidence/test-v2/out-export-build.json) 46185c027ffd4274ab7ab07c4942d42d，目录 `/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-build`。[构建](evidence/test-v2/build.log) VITE_FORWARD_ENABLED=true npm run build 通过，含模拟盘 5/5。[构建包策略](evidence/test-v2/dist-review.log) 26/26，[线上布局回归](evidence/test-v2/dist-panel.log) 4/4，覆盖工作台、排行、公式、回测与移动布局。训练入口可见，跟踪和关联训练没有恢复。[dist 清单](evidence/test-v2/dist.sha256) 123 项，清单 SHA-256 为 f8144aa8fef3cbb010ef29af390951a2de809fd2d2c189b234b856746a874e1c。[回读](evidence/test-v2/dist-post.log)一致。交付对象为此构建目录，未制作生产安装包。
