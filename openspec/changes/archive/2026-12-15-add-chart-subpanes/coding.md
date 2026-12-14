# 2026-12-14 开发记录

任务对应 AC 见 tasks.md。下列顺序为预期行为失败、实现、重构后验证入口。前端首轮在第 1 代验证，第 2 代保留新版训练控件和形态入口，重新回归。环境和夹具问题不计入行为失败。

|任务|失败证据|最小变更|通过证据|
|---|---|---|---|
|1.1|旧偏好迁移与显式空数组断言失败|有序去重、增减与存储容错|chart.test 1.1|
|1.2|OBV 未得 15900，前插后原点从 0 漂至 3700|经典指标共用计算接口，递推序列固定初始起点，OBV 向前反算|chart.test 1.2 和 unchanged recursive|
|1.3|找不到 4 张副图按钮|单图实例共享时间轴，零副图时移除量柱，按序号锁定|chart.browser 1.3 与训练缩放|
|1.4|找不到指标库|抽屉、搜索、收藏、说明、替换及关闭|chart.browser 1.4 和 stock context|
|1.5|缺展开看板入口，新训练布局收起时读数 0 项而非 8 项|按当前点呈现八项和三组明细，压缩训练行距|chart.browser 1.5 和 training-workspace|
|1.6|部分 K 线未找到第四项收盘占位|遮蔽未收盘字段，按会话隔离读数，接入训练及复盘|chart.browser 1.6、replay 和 training-workspace|
|2.1|趋势效率未得 100，突破距离未得 10|冻结前高，计算相对量和效率|chart.test 2.1 和递推回归|
|2.2|上涨样本回撤未得 0|滚动波动分位、均线离散及负面积回撤|chart.test 2.2 和 29 项挂载|
|3.1|服务描述符缺 ChartContext|日线版本与按组快照、HTTP 和 RPC|TestChartContract、TestChartRevision、TestChartWire|
|3.2|上下文分组合并期望不符|按窗口和版本合并分组、取消过时响应及失败重试|chart.test 3.2、stock context 和 retry|
|3.3|训练契约缺失，冻结样本缺预期 50|复用会话归属，校验行情匹配与可见时点，排除后来 90|TestTrainingChartContract、TestChartVisibility 和 TestFrozenSessionContext|
|3.4|宽度缺值，无行业成分时大盘差缺预期 100|独立左连接历史归属与基准，携带分母|chart.test 3.4、TestCombinedChartWindow 和 360 宽实包回放|
|3.5|分单累计缺值|按日转换金额和内外盘，滚动百分位|chart.test 3.5、TestChartRevision|
|3.6|情绪指标无结果|按当日板块归属取净额率与涨跌家数，禁止跨日沿用|chart.test 3.6、TestCombinedChartWindow|
|4.1|四数据集不识别，分页交叠有重复|显式采集、必填校验、稳定去重和修订发布|TestChartSources、TestChartEventPagination、TestChartRevision|
|4.2|成本区间未得预期宽度|成本分位、获利盘、融资净额与余额双轴|chart.test 4.2、TestChartRevision 和 stock context|
|4.3|多事件映射未得预期值|区分无事件和无数据，支持同日多原因|chart.test 4.3、TestChartRevision 和 29 项挂载|
|4.4|目录数量不符，轮换测试无法识别目标 pane|逐项渲染，模拟失败重试和旧模式回切|chart.test 4.4、coverage retry and fallback、原训练回归|

- node --test scripts/chart.test.mjs scripts/training-model.test.mjs 15 项通过，npx tsc --noEmit 及变更 TS 文件 ESLint 通过。node scripts/chart.browser.mjs 七宽度 36 项，node scripts/training-workspace.browser.cjs 四窗口通过。开关为构建变量 VITE_CHART_SUBPANES=off 或浏览器 ql.chart.legacy 数值 1。回切保留旧偏好，默认采集计划不变。
- go test -v -count=1 覆盖 market-backfill、行情及训练 server、gateway handler、market_ingest、训练 logic 和 marketdata，隔离库 /private/tmp/chart-go-8.log 共 40 项，无跳过。250 日 p95 45.08 ms。
- 附加 Go overlay 测试 TestChartWire 连接隔离 PostgreSQL、真实 gRPC 与 Gin 路由。将完整响应回放给 360 宽实际个股组件，触摸三图示例核对 60% 与 360/600。临时记录 /private/tmp/chart-contract.aw4lxL。非线上实盘，未执行生产采集。盲练外部数据和不可确认历史版本的训练字段显示缺口。

## 2026-12-14 任务 1.6、4.4 布局复验

用户在 656×665 验收页标注顶栏和个股卡片。沿用 AC-17、18，只有展示修正。node scripts/quote-layout.browser.mjs 初次 aligned、merged 均为 false。取消导航换行，允许窄屏横向滑动，合并日线卡片并移动分时按钮。相同断言在 320、360、390、656、768、1280 全部通过，八项行情与看板开合保留。类型检查和组件 ESLint 通过。

## 2026-12-15 生产基线适配及 3.4、4.1、4.4 补充回归
保留 89d5999 开发证据。按 2627bc6 上线源码映射重放自有变更，保留原 RPC，重新生成 dashboard 桩。补充 go test -count=1 证据如下。

- TestChartVendorOutliers 先报 invalid winner_rate、invalid rzche。将无效比例和负偿还额留空，不替换为零。TestChartRevision 曾报 unsupported daily dataset for withdrawal，统一原始修订数据集清单后撤回不可见。
- TestChartCatalogueRepeat 与 TestChartCatalogueConflict 原先拒收整批。现在去除完全相同行，跨状态矛盾按证券排除，不猜测归属。TestChartMemberDates 对应入退日期 ISO 格式。十日真实样本补采详见测试报告。
- TestChartSchedules 和 TestLateFeedRecovery 原先缺少独立时间窗和次日重试。增加显式服务及定时器，复用采集锁、预算与磁盘保护，不在构建中启用。
- TestCombinedChartWindow 在模拟生产 daily-v4 的逻辑版本与物理键不同时报告 invalid page or breadth。查询对齐已上线读法，保留逻辑版本用于分页，复验 41.18 ms。原市场宽度夹具需默认编译标签，breadthfeed 下缺专用输入表不计通过；改用默认夹具 TestScope 配合 TestBreadthFixtureRPC 和 TestBreadthBrowser 均通过。
2026-12-15 第三代仅迁移基线。原任务红绿测试证据保留，后端和前端二进制补丁 SHA256 分别为 04e96f2503f4d156cb695da8bbf7f27ea05454cf626505cd2fdef7dbca7909ad 和 ec7ad892a2ce9cb67fe9e7bc8251d6b86fcd0c2b73f073ab2bc5b7f1faa0c219，与第二代一致。
