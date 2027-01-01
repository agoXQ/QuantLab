# 变更交接
- 当前阶段 Deploy。生产已交付，9 条原跟踪自动恢复，未触发回滚。见[发布记录](release.md)。
- 下一步　无生产阻塞，封存本次回执、同步正式规格和归档至 dev，核对远端后仅释放本需求的占用。禁止重复部署。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2027-01-01 PRD v2，AC-4、AC-8、AC-9，用户选择修订版，原文见下。td 范围 bf5a899b0d2bc1f2b440a269d0fb634cc068c5255f05cc63042c4b0da6fc274c|
|技术设计|已确认|2027-01-01 TD v2，design.md、tasks.md，摘要见下|
|产品验收|已确认|2027-01-01 第三轮整版，原文与对应 R、H、group、scope 见下|
|生产授权|已确认|2027-01-01 仅第三轮 e675dc23 和第 01 批，原文见下|

## 变更与回退历史

2027-01-01 用户反馈“我在策略模拟盘里面新建了一个跟踪，提示301698这个股票缺数据，但是这个是一个新股，这里应该是有bug的”。用户尚未确认修复范围。按已发布的 scope-filter-to-strategy-run 之后的独立缺陷登记，不复用 align-forward-backtest-execution 的审批或改动其绑定。

2027-01-01 用户先说“确认以上修复范围，继续技术设计。”并提出真实缺行情也跳过且只记日志。原版见 history/prd-v1.md，真实缺口等待条款已被替换，不沿用 v1 范围审批。用户明确选择“按修订版继续。有限窗口内仅选股用的个股缺行情就跳过，明细仅记内部日志。持仓、待成交、显式引用、整批缺失、身份冲突或无可用股票时仍等待”。提问中已说明按剩余股票重算排名。无下游审批。

## 证据索引
- 2027-01-01 上海时间，只读查询生产行情与报错汇总。market_ingest.daily_price 在 2025-11-24 至 2026-12-31 期间仅有 301698.SZ 首日一行，批次 complete，收盘 31.13，与 market_bar 一致。security_reference 及当日可见的 stock_basic 完整修订 31513（20:50:18 上海时间，未撤回）确认上市日 2026-12-31，交易所 SZSE。security 中 301698 为 STOCK、UNKNOWN，交易所缺失，上市日为空。920316.BJ 同日上市也有相同的主表缺项，未确认其阻塞账户。
- forward_accounts.blocked 包含 301698 的汇总共 9 条，窗口终点均为 2026-12-31，起点分别为 2025-11-24（1）、2026-07-09（1）、2026-10-09（2）、2026-10-08（5）。未查询用户身份或策略。无生产写入。
- 本地 origin/dev 2582ccb1 与归档上线版本 6a7984ba 的 app/backtest 无差异。app/backtest/internal/svc/listing.go 的 listingCTE 用交易所生成后缀，缺失时无法连接完整代码。forward.go 的 publishedWindow.read 对短历史报告“窗口行情”，forward_history.go 的 eligibleWindow 也依赖上市日。application/forward/worker.go 的 Step 记录等待原因并重试。现有 TestForwardDependencyWindow 预设了交易所和上市日。
- QuantLab inspect 选用 retained-v2、默认 devflow-prd。proposal.md、prd.md、specs/strategy-forward-tracking/spec.md 原版覆盖 AC-8 六个场景。openspec validate fix-forward-ipo-window --strict 通过。历史 v1 范围 d5a50d13a1228f3e08dacf44b38358297ee8ac35ab82fdacaead22f7994e2f2a。未用该范围记证。
- 修订版共 14 个场景，严格校验通过。2027-01-01 td 准入通过，QuantLab 默认 devflow-td。已核对 14 个场景在 PRD、规格、设计和任务中的对应关系，7 项任务编号唯一且均有验收依据。检查只覆盖文档。
- design.md SHA-256 743858fb2dfa1b8516c8521ed539c2c161b59fd9b4f15c29c61300b9af4e553d
- tasks.md SHA-256 05c095e6270f201c47e29973afe2240861258de030786303e230789c0533b381

## 2027-01-01 TD v2 详细设计

用户提出“方案能做得更加详细一点吗”。保留已确认 PRD v2 原 scope，未修改需求和审批。原设计与任务分别保存为 history/design-v1.md、history/tasks-v1.md，摘要与上节一致，v1 未获技术审批。

本次新增双账户推演、收盘时序、身份查询、逐股规则、估值和排名的不同输入、批次边界、日志分段、故障恢复及隔离对照方法。7 项任务逐项补齐输入、观察点和完成条件。已检查 14 个场景与 7 项任务双向对应、日志 JSON、示例计数和表格结构。严格校验与 td 检查通过，coding 检查仍返回 no binding。仅文档验证，未实测 SQL、性能或账户恢复。

- TD v2 design.md SHA-256 184c7c8251314039b41a60d55d40490c2312ae1feab0ad1b5f94c46d642aab4c
- TD v2 tasks.md SHA-256 af3fea72e50e006638d33c2b8629fa9f5b59eca40da6285095b3594d4455bbc7

## 并行变更
规格主仓和目标仓均为 QuantLab。2027-01-01 workspace status 为 unbound，coding 检查返回 no binding。本次首次设计，未创建 isolation.json。远端 refs/heads/dev 与本地 origin/dev 均为 2582ccb1bd1524de8ae847b321364ab304c06226，拟作为开发基线，创建前复核。主工作区有独立修改，不继承到专用工作树。

## Coding 交接
2027-01-01 用户原文“确认以上技术设计 v2 及开发任务，继续开发。” 复核两份 v2 摘要未变，coding 范围 48d9589b469e75b64c0939723931e25fd7ef6af258cfde1a34234c92072db313。复核远端 dev 与拟定基线一致，按 isolation.json 第 1 代创建独立工作树。

## 2027-01-01 开发完成与来源复核

[开发记录](coding.md) 含 7 项原始失败、实现和回归证据。常规测试 690 通过、151 跳过、0 失败，跳过中的 4 项独立通过。竞态 66 通过、1 跳过。剩余 147 项未验证，具体依赖见清单。未试合、未验收、未推送或发布，未重跑线上账户。保留主工作区原有修改。
第 1 代基线 2582ccb1bd1524de8ae847b321364ab304c06226，专用分支 codex/fix-forward-ipo-window-1，工作树 persistent、clean。候选逐文件复核，只有本项 14 个后端文件，无合并或未知编辑。

reviewed QuantLab 1 3198b034878ae7df988ffc95cdabb6195bfce410 73698e8fd567b41ba9becb9f268c9cac00f2c91e49d7b19c75c96d3d45fd4228 复核单提交相对 2582ccb1 的完整二进制差异与暂存摘要、candidate inspect 返回内容一致，限模拟盘输入、分类、日志和回归测试

## 2027-01-01 第一次试合回 Coding
retained-v2 整版 a35541581ab29884f1b7e1810c17684497304c19ed336fbd2a02e4d772b98385，候选 2e3d055ec4d63c63a654eee638b362ee38a7ccf1。旧代码复现 9 条 301698 后自然重试，7 条完成，270 日账户遇到 688766 在 2025-11-26 缺行后 27 日停牌，最后一条被测试终止打断。AC-9 失败，AC-8 恢复未全部通过。保留 evidence/integration、原试合目录和候选。无验收或发布授权可继承。沿用已确认的普通候选缺行情跳过规则，回到 2.2 复现，保护对象与首日估值锚点不放宽。

2027-01-01 复核 2.2 补充红绿及回归证据，原协议、代次和审批范围不变。

reviewed QuantLab 1 7ef9b358f1bc8cf8bda91d5baad36edc2b28d6e9 afb4d6a4ceae36d9881919f6351ad3457cb862edf8d889eba8ac6012caba3677 对照 2582ccb1 完整二进制差异与 candidate inspect 一致。原 3198b034 加 7ef9b358 两笔，仅原 14 个文件，新增修复只处理缺行后的停牌

## 2027-01-01 第二轮整版测试
详见 [测试报告](test-report-round2.md)。清单 ca182bdeb0cc44e37c79ac48be25fd647cdd128c0472be01d1fbbd18b33e03cc，H=f14a021617b027b73854be411ee44fc85bf4c5d0。9 个样本均自然恢复，已提交日结保留。独立 270 日订单样本只成交一次。运行时生产网关从 c436ac7a 变为 0b46dae0，远端未包含该版本，release status 返回 3。跨版接口与构建比对通过，无法据旧基线申请整版验收。无合入或上线，未触碰生产跟踪。无用户验收或发布决定。

## 2027-01-01 第三轮整版测试

生产网关已同步到 dev，P=M=908bab73387871a15959639c89672a67305393ed。全新试合与两次独立导出，见[整版测试报告](test-report.md)，报告 SHA-256 为 b1f55be77916789ad176ee5d9ba465ce6968a3a0ed50b97a783a49001fd0434e。9 个隔离样本全部推进一次，19 条既有记录不变，新增 9 条日结。另一个含 3 条日结的 270 日待成交样本通过。常规与竞态回归、网关、数据库、压力和构建通过，未执行项详见报告。

- QuantLab，prod/quantlab.wang/backend，单项 fix-forward-ipo-window
- R 为 729f3b870d3d54cf7e1818c0ee27d60c66c025140975380a9fe9a96f3e9980ab
- H 为 e675dc23ce49dedb517b32cf23cb884274a108ee
- [验收检查输入](evidence/integration3/verify.json)及[结果](evidence/integration3/out-prepare.json)，仅缺用户验收。以下为待确认范围，无审批记录。
- group 为 15e1db1ced69ed6cdaba2dd082bc011ac8336f9c0d16b4ad6ba7d264bbcc0773
- scope 为 c1abaa8924475134c8a86f773853a36669ead7f25683841c60adbab74a1c9a84

## 2027-01-01 整版验收

用户原文“确认验收以上整版测试版本，继续发布准备。” 对应第三轮整版 R=729f3b870d3d54cf7e1818c0ee27d60c66c025140975380a9fe9a96f3e9980ab H=e675dc23ce49dedb517b32cf23cb884274a108ee。登记前已复查报告 SHA-256 和两项范围一致。验收不含生产授权。

## 2027-01-01 发布准备交接

主仓和工作树均已 fetch，远端 dev 仍为 908bab73，线上修订 sql-0b46dae-da55eb1-05。[检查通过](evidence/release-prep/verified.json)，没有未决尝试。分支权限与快进预演通过。已核实原制品和回切副本，9 条仍等待，生产样本核对脚本已只读预演。计划仅替换 backtest，拟用 forward-ipo-e675dc23-01，尚未建立本批生产备份或执行 begin。正式操作须重查基线、互斥、业务排空和备份恢复。

## 2027-01-01 合入及生产授权

用户原文“确认授权将 e675dc23 合入 dev，并按上述方案发布至 quantlab.wang 生产环境，异常时按方案回滚。上线后重点验证 301698 导致的 9 条已有跟踪是否全部自动恢复。” 对应 forward-ipo-e675dc23-01，目标 prod/quantlab.wang/backend。
仅适用 R=729f3b870d3d54cf7e1818c0ee27d60c66c025140975380a9fe9a96f3e9980ab，H=e675dc23ce49dedb517b32cf23cb884274a108ee，制品 e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420，生产修订 sql-0b46dae-da55eb1-05。

dev 实测快进到 H，[回执](evidence/production01/merge-record.json)。生产授权 group 为 6b6cea83005ce829b8a443656d7fe5acdcb36626190d4a63aef6755de29908a9，scope 为 8598776b144af497a80a421f4b75b6ee318c833a480b47cd8359e5e3a6ca54cb。见[执行输入](evidence/production01/deploy.json)。

## 2027-01-01 交付交接

H 已在 dev，[归档前同步](evidence/production01/archive-sync.txt)核对通过。15:49:43 交付 forward-ipo-e675dc23-01，原组 9/9 恢复且各推进一次。详见[生产复查](evidence/production01/postcheck.txt)及[交付回执](evidence/production01/recorded.json)。仅从已核实 dev 独立提交本次归档及 strategy-forward-tracking 正式规格，保留其他活动变更和原开发工作树。
