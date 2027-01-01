# 变更交接

- 当前阶段 Deploy，2027-01-01 双仓已合入 dev，生产未执行，本次已上线并验证通过，进入归档交接。
- TD v1 的 12 项开发任务已完成。现有历史任务的三个缺日需在运行后复查，当前不计为已补齐。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2027-01-01 用户标注策略 95 的资产走势，提出「最高、最低、最大回撤、最大涨幅」及与关联回测联动。用户补充要求将指标直接放入图内，去掉按钮。用户进一步提出优化涨跌样式和补充数据标签。用户询问是否可以叠加基线，PRD v4 及原型供评审|
|技术设计|已确认|2027-01-01 TD v1，涵盖 QuantLab 和 QuantLab-FE，12 项任务与 22 个验收场景|
|产品验收|已通过|2027-01-01 本轮后端 c85d8002、前端 7269807a，完整清单见文末|
|生产授权|已取得|2027-01-01 本轮两版发布及失败回切，原文见文末|

## 变更与回退历史

2027-01-01 新建 link-strategy-trend-to-backtests。修改 AC-09，新增 AC-11、AC-12。保留现有版本表现、公式对比、训练入口及权限边界。前次 a7b5752c 为现状参考，历史审批不适用于本次需求。

2027-01-01 PRD v1 调整为 v2。按用户对原型的反馈，移除四个指标按钮和单项切换，改为图内同时标注高低点及两段区间。更新 AC-11、AC-12，保留任务联动。此前未获批准，未进入技术设计。

2027-01-01 PRD v2 调整为 v3。去除上下区间线，直接在曲线上标注，补充区间天数、收复用时、期末表现。更新 AC-11、AC-12，新增 AC-13。用户本次“最大跌幅”按原有最大回撤解释，新增信息为方案建议，待确认。

2027-01-01 PRD v3 调整为 v4，新增 AC-14。建议支持沪深300 和初始资金二选一或关闭。沪深300 真实行情来源及后端影响待技术设计核实。待用户确认，未沿用历史审批。

2027-01-01 用户确认 PRD v4 及对应原型，原文「可以，就按这个原型来，PRD v4 确认，进入技术设计阶段吧。注意看一下指数行情是否缺少，如果缺少的话，看看daoshare能不能拿到历史的指数行情。然后维护一下」。两仓 TD 范围 `c3c857ed7276e6b7f016a34fa25d84b2e34035c4aaf16720638f9775a018e6de`，不包含技术设计、编码或生产写入审批。

2027-01-01 完成 TD v1，双仓使用 retained-v2 的 devflow-td 和 references/guide.md。主仓 origin/dev 快照 fe798b2f9f40，前端 7259c8c1469c。两仓 TD 门禁、严格校验及场景映射检查通过。没有代码、生产写入或定时器变更。下一步为方案评审，生产专项须独立核准。

2027-01-01 用户确认 TD v1 及 12 项任务「可以，技术方案和任务清单确认，进入 Coding 阶段吧。」。两仓 coding 范围 `f19ded3f63fd9c5b14cea3937197460786fb55cc1cc97e3b4a28eee4ef3a8c6e`。均从 TD 核实的 origin/dev 提交创建第 1 代独立工作树，分支 codex/link-strategy-trend-to-backtests-1，参见 isolation.json。使用支持 retained-v2 的独立启动器核验，未继承共享目录编辑。

## 证据索引

- [技术方案](design.md) · [任务清单](tasks.md) · [行情核查与维护交接](evidence/index-maintenance.md) · [固定范围验收](evidence/index-verify.sql)。2027-01-01 实测 DaoShare 可返回三日四码，既有历史作业 2027-01-02 01:15 预计再次触发，结果须另验。

- 主仓 QuantLab 与拟改动仓 QuantLab-FE 已核对项目计划与变更计划，均为 retained-v2，PRD 采用 devflow-prd 及 references/guide.md。主仓维护规格，基线需求可能涉及后端行情读取。此阶段没有代码工作树、构建、验收提交或部署。
- [提案](proposal.md)、[需求与现状依据](prd.md)、[规格](specs/strategy-detail-review/spec.md)、[决策索引](gates.json)。OpenSpec 严格校验通过。
- [离线原型](evidence/prototype.html)、[检查脚本](evidence/check.mjs)、[检查输出](evidence/preview.txt)。在装有 Playwright 的前端目录中用 Node 运行该脚本。Chromium 检查 8 种宽度 × 3 条曲线的图内标注数量、相互遮挡、越界及任务切换、区间读数、触摸、键盘、恢复默认等交互。仅作原型验证，不计作产品测试或验收。
- [1095 像素](evidence/prototype-1095.png)、[618 像素](evidence/prototype-618.png)、[375 像素](evidence/prototype-375.png)、[手选 #231](evidence/linked.png)。[区间明细](evidence/interval.png)、[未收复状态](evidence/mobile-loss.png)。[本金基线](evidence/capital.png)、[同日对照](evidence/compare.png)。已检查三种基线模式、任务切换和读数，均为模拟数据。

## Coding 来源与交接

2027-01-01，第 1 代，双仓 candidate inspect 与从绑定基线到 HEAD 的 git diff --full-index --binary 内容逐字一致，每仓只有本变更一条提交。没有修改共享开发源码或依赖，不含合并和生产操作。

reviewed QuantLab 1 eb059e1318f014ccf0c21a932ec2c7c118359252 95017297f22c90790a9973977cac204fcf94b7bf6f3bd1c21c171bc0001ba7b6 从 fe798b2f 单提交，核对 16 文件完整差异、协议再生成一致、行情读路径、双重归属和采集回归，无其他来源。

reviewed QuantLab-FE 1 c6dca93f01e372acbb5678b89335202e47cd1202 7cfdf229bc0f9e40236c25a223a76c254bf95331a9c56f61952a83cfd1f2eb6e 从 7259c8c1 单提交，核对 14 文件完整差异、走势及跨版本联动、按需读取、三态基线和回归脚本，无其他来源。

[开发验证和逐项证据](coding.md) · [回归输出与性能样本](evidence/coding-runs.txt)。生产行情三个缺日等待既有任务运行后另验，不阻塞本地交接。没有将生产补齐记为通过。

2027-01-01 交接复核。OpenSpec 严格校验、独立启动器及主仓脚本对两个绑定目录的 test 检查均通过。两仓工作树 clean，head 与 reviewed 完全一致，无未保护源码、未跟踪文件、未覆盖内容或未知缺口。本轮 npm ci 生成的依赖单独保留于前端工作树旁的 fe-deps-c6dca93/node_modules，不作为候选内容。无开发阻塞。

下一步在用户指示进入 Test 后先核查未决尝试，按 retained-v2 以最新主干在独立目录试合，执行整版测试与构建。实际测试验收与生产授权均未取得。既有指数历史任务运行后另核三日四码。

## 2027-01-01 · Test 交接

用户原文「可以，进入 Test 阶段吧。」仅进入测试。按 retained-v2 复读两仓和实装，在社区归档完成后重新试合。仅含 link-strategy-trend-to-backtests。5 组 AC、22 个场景通过，[完整版本、命令、判据、实测、首次错误和复验](test-report.md)。没有修改产品代码、主干、生产或定时器。

- prod/quantlab.wang/backend 候选 c85d80021914a745384a5e5783bf53e70b70c6b0，整版 0a4f09d290bb51c57fcf8a473a77f9fd4e3df5b1e67f2fd14da7cc66a59417ec。[输入](evidence/test-01/b-prepare.json)与[检查范围](evidence/test-01/b-prepare.out)。
- prod/quantlab.wang/web 候选 7269807aa4487def04df58217e592728908dcd11，整版 473b55159687775a590b2c7ce8146dfb5ced7e1b4e0370f59cc8db4407c84236。[输入](evidence/test-01/f-prepare.json)与[检查范围](evidence/test-01/f-prepare.out)。

两个 prepare-release 均只缺本需求本次产品验收。无其他测试阻塞。待用户明确验收上述两份清单后分别核对 group 和 memberScopes，记录决定并复查。合入和生产授权均未取得。生产历史数据 1694/1697，三个缺日四码仍待既有任务运行后核验，维护未计入已补齐。

## 2027-01-01 · Deploy

用户原文「可以，后端版本 c85d8002、前端版本 7269807a 产品验收通过，进入 Deploy 阶段吧。」对应上节两个完整 R 和 H，各自仅含本需求。重新读取测试报告、候选、目标及组和成员范围，与 Test 交接完全一致。[后端验收范围](evidence/deploy-01/b-approval.json) · [前端验收范围](evidence/deploy-01/f-approval.json)。验收依据已逐仓记录。生产授权尚未取得。

2027-01-01 21:26 北京时间。两仓 prepare-release 通过，普通快进后远端与验收候选完全相同。当前实装 backtest/gateway 为社区发布修订 boards-c4e49443-0101-03，Web 为 web-boards-7d624ab0-0101-03。两份生产范围只缺用户 production 决定。无生产意图，无生产变更、封存或归档。[发布交接](release.md)列有精确制品、源站与回切依据、操作号和两仓完整范围。下一步须先取得 trend-c85d8002-0101-01 和 web-trend-7269807a-0101-01 授权并重读实际基线。

2027-01-01 用户原文「可以，授权将本次后端版本 c85d8002、前端版本 7269807a 发布到 quantlab.wang 生产环境，上线验证失败时回切至原后端版本 c4e49443、前端版本 7d624ab0。」授权只覆盖本轮两个已验收候选、两个既定尝试和验证失败时回切原两版。两仓授权组和成员范围均与交接时一致。

2027-01-01 21:33:37 北京时间，两仓生产验证通过。后端 c85d8002 和前端 7269807a 均已在 quantlab.wang 生效。原版未回切，备份保留。两仓 record 已成功，验收、生产授权、回执及详细实测见 [release.md](release.md)。当前交接为封存与归档，历史缺日由既有任务另验。
