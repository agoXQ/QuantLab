# 公式回测发布与收口记录

2027-01-01 用户已确认按联合上线结果关闭原批次。[实际交付提交、回执和核验范围](integrated-delivery.md)。以下为历史申请与执行记录。

目标 quantlab.wang 生产环境，批次 formula-c2bede82-3a15b44d-01。已验收和授权，原包未执行，后续整合版已上线。保留[第二代历史记录](release-generation2.md)及原始审批，不得复用旧包或回切至行情上线前版本。

|仓库|已核对的 dev 基线|候选提交|测试 / 构建|
|---|---|---|---|
|QuantLab|b8af50d192fc98d56ace75e11f5aaf3951988ad0|c2bede8285bbd1ef538a7337f784c34a7bd524ba|11 / 12|
|QuantLab-FE|bef2999a20b5646ee35e5cf50785052e6db23e89|3a15b44d8a417d314b14a9dd8e56529032da5f4c|12 / 13|

|交付范围|构建目录内文件|SHA-256|
|---|---|---|
|QuantLab|formula-linux-amd64.tgz|17f34189330cb5ff6416239b74bfdc0affd1d42b8d0e6c7ae11727b88bf54cbe|
|QuantLab-FE|formula-web.tgz|177a6b9616369b7fdb9d38a9e2d1a6614aea5a8ad2e231ec52246da6e0f56d27|

制品路径见 isolation.json 正式构建运行。[后端清单](release-evidence-g3/QuantLab.sha)共 5 个 Linux amd64 服务及 0007、0008 两个 SQL，92,823,290 字节。[前端清单](release-evidence-g3/QuantLab-FE.sha)共 114 项，1,381,235 字节。市场宽度开关启用。回归见[第三代测试报告](test-report.md)。

## 实际基线和回切目标

01:38:41 核实生产已上线 stock-quote-4128797-bef2999-03，行情后端为 41287977803a758fad1d9b28837e0d93ef4be2c6，其后至 b8af50d1 只有规格归档，应用树相同。网页对应 bef2999a。后端 dev 从 f0a2f09 到 b8af50d1，前端从 558b844 到 bef2999a，历史连续。01:55 主仓与双仓 fetch 复核无漂移，两候选均包含对应 dev。原 30 和 10 项补丁无冲突，最终前端额外修复两笔。

01:54:59 至 01:55:02 在生产三把互斥锁内复查进程、端口及摘要，Nginx、健康、仪表盘、公开公式目录和 MCP 元数据正常。定时器活动，无运行采集，任务、派发、预检、MCP 在途和长事务为空，取消记录两条仍在。数据库符合 0006，旧收益精度及两索引已核实。磁盘可用 12,095,578,112 字节。已释放锁。

|程序|回切标识|当前 SHA-256|
|---|---|---|
|backtest|3172430|08ca9fa4e21ff8f158410b0c0410ecb454bb4895a976402b6a9f7ae3b0a3f341|
|mcp|3172430|093ca87ec426a20e4851efeaa1690c734d52843bd5d6554e39c862757085de6c|
|formula|32b2676|4dbbb56eb89eb622b1757a8b3b97df31d19a39c17b622373702fb60ad3b5b313|
|market|4128797|a4cac640d7201b4ead58e4eea2ed1e62094a670fcfd6283640b2d6ff7cf0794d|
|gateway|4128797|368a85af7e6a5d85406121559cf4f5a2df3f66a2ca623f5284d8efd609cb3225|

Web 回切至 /var/www/quantlab/releases/stock-quote-4128797-bef2999-03，清单 6ce8e9da2b491f81b4ca470b344557971f4a18fbe9d7eed8ce3c42bc20e70c73。保留旧资源后只有 index.html 同路径内容改变，目标 1400 文件，预计摘要 98302306d9b15d0d0aad9bfc1fd7f34c7d3b545e2c7ad6cde3d3ead81a4c5632。

## 授权边界

授权后首个无采集冲突的非交易 30 分钟窗口，末 10 分钟预留回切。先取安装、发布、公式三锁并重读双仓 dev、生产基线及制品，保持至验证结束。执行端检查不一致立即停止。暂停写入、相关调度和消费，备份 quantlab_backtest、quantlab_mcp 及旧程序和配置，目录 /opt/quantlab/backups/formula-c2bede82-3a15b44d-01。双库恢复演练沿用[同日 01:03 记录](release-generation2.md)，本轮另在本机演练 SQL 回退、提交及恢复。正式切换前重新做受控备份并核实可读。单事务依序执行 0007 和 0008，再按 market、formula、backtest、quantlab-mcp、gateway、Web 切换。失败恢复本页旧程序与链接，兼容扩列保留，禁止直接覆库、缩列或丢弃新写入。不启用新采集，不做历史回填。仅允许核准的两个制品，不执行会重构建的全量部署脚本。


## 2027-01-01 14:36 CST · 生产交付复核

第三代原包已获授权，12 月 30 日 02:02 只读预检发现宽度采集正在运行，尚未开始切换。后续自动审批服务额度中断。1 月 1 日恢复时，两仓 attempts 均为空，生产无本批站点或备份目录。没有执行本批迁移、重启、回切或数据修改。

**功能已由其他批次整合上线，本批原包不能重发。** [联合提交复核](../archive/2026-12-31-scope-filter-to-strategy-run/review.md)明确复用 b8af50d1..c2bede82、bef2999a..3a15b44d，保留新版行情图实现并合入回测结算、退市和研究界面。原补丁涉及的 204 个后端文件有 169 个与当前 dev 同内容，23 个前端文件有 15 个相同。其余有联合改动，不能据此宣称第三代原包已执行。

- [FILTER 联合发布](../archive/2026-12-31-scope-filter-to-strategy-run/release.md) filter-6a7984ba-9109c653-04。生产回执 SHA-256 为 d26d822be4c01bbe7422367ac280933e57d4bda42f53c333e7c06e58d704c792。Formula、Backtest、MCP 运行文件与该批核对记录相符。
- [股票目录回执](../archive/2026-12-31-align-stock-directory/evidence/gen3-release/deployed.json) stock-directory-c436ac7a-6be5dbe3-01。生产回执 SHA-256 为 23d12940bcfdf6ecd07c887b5289be066661c538599a57b0ec232efddb97f9ac。Market、Gateway 及网页清单 f51a10b2481927a8849a7d898600f682d584b52ae0da6623a80591cf417e975b 与该批一致。五个服务 active，进程映像和磁盘一致，Nginx、健康、[访客与公开页面](release-evidence-g3/resume-0101/web.log)通过。
- 两仓 dev 已到 2582ccb1bd1524de8ae847b321364ab304c06226 和 6be5dbe3f2c967cc936970b6f1044a4eae17c705。c436ac7a 至 2582ccb1 仅归档差异。使用独立启动器按 retained-v1 和实际基线检查，两仓 prepare-release、production 均因基线变更退出 3。原授权不转绑其他提交，不代填成功回执，不覆盖当前版本。第三代原分支、完整提交及授权保留，现有工作树干净，未发现本次未提交代码，无法据此证明其他历史本地编辑。未新建或迁移工作树。
- 生产只读确认 0007、0008 结果，settlement 为 jsonb，两列收益率均 numeric(30,6)。任务 295 仍为 CANCELLED。按原创建时间确认 292 在 1 月 1 日 02:46:28 启动，04:25:44 COMPLETED。此次没有重试或改写任务，未核实重新启动的触发来源。
- [线上逐项对照](release-evidence-g3/resume-0101/matrix.md)及[能力字段](release-evidence-g3/resume-0101/live.tsv)。公网与直连各 168 个唯一名称，版本 daily-dependencies-v8，开关和提示与已发布矩阵逐项相符。129 项常规支持，7 项部分支持，32 项暂缓。7 项为 INBLOCK、BLOCKSETNUM、HORCALC、INSUM、INSORT、FINANCE、TOTALHQINFO。示例调用 96 个静态就绪、27 个需状态、6 个需证据、39 个暂缓。FILTER 按新运行起点生效，取代本变更 AC-05 对 FILTER 的旧断言。INDEX_CLOSE 按实际报价覆盖开放。
- 对照 6a7984ba 核实 BE6-test 内 app/backtest、app/formula、pkg 和 Go 依赖文件内容后复跑[准入及退市](release-evidence-g3/resume-0101/targeted.log)、[整手及资金](release-evidence-g3/resume-0101/portfolio.log)、[运行起点](release-evidence-g3/resume-0101/filter.log)。首次缺空库的两项均在临时 PostgreSQL 16 [补测通过](release-evidence-g3/resume-0101/filter-pg.log)，容器已停止并自动移除。没有重新执行真实账户交易或全市场多年复算。

复核时本需求尚待收口决定。用户后续已确认结束原批次，保留历史审批。下列发布步骤仅作历史记录。

## 发布步骤及回滚条件

### 1. 执行前提

1. 产品重新验收本次两个提交，逐仓通过 prepare-release。单独确认生产窗口、同包切换命令、五服务范围、数据迁移及可回切权限。单独核实生产备份恢复与定时任务状态。禁止使用会重建和扩大发布范围的全量入口直接替换这两个包。
2. 使用已审核的同包切换流程。锁内复查实际主机、两仓最新 dev、进程和站点清单与上表一致。逐仓重跑 check-baseline.sh、带实测 observed-base 的 prepare-release 和 production，登记互斥策略、批次号、包摘要及回滚路径。漂移或任一检查失败即停。全过程持联合锁。
3. 受控暂存前后分别比对包及展开文件摘要。Web 在新目录保留旧哈希资源并叠加新 dist，先检查同名资源冲突和入口，准备原子切换。仅替换所列程序，保留生产环境配置及服务账户权限。上传和解包目录按批次记录绝对路径、设备及 inode。

### 2. 窗口、备份与生产数据迁移

- 选择非交易时段，避开采集和维护任务。以恢复演练耗时预留回滚时间，未确认窗口结束时间和最迟回切点不得开始。记录发布前 15 分钟的错误率、延迟、队列、连接、磁盘、服务、端口、定时器和最新交易日。暂停新提交、重试及相关调度，等待在途任务清空，隔离旧预检，禁止新旧消费者混跑。
- 保留旧程序、配置、systemd 单元、定时器启停状态、Nginx 配置和 Web 链接及旧资源。由数据库运维在受控环境备份受影响库、结构和权限，记录恢复点、校验和、可用 WAL 和空间。在隔离实例验证还原、行数及旧版读取。不得将生产账户明细导出本机。
- 已解决编号冲突。保留 0006_preflight_delivery.sql，生产以其为升级起点，仅按序执行 app/backtest/migrations/0007_cash.sql 和 0008_report_capacity.sql。
- 核实目标库和 schema，检查长事务、锁等待、字段类型及表规模。按最终脚本顺序在单一迁移会话中设置经演练的锁等待与语句超时，事务遇错回滚。先核对预检列及两索引，再增加 `backtest_order.settlement` 可空 JSONB，旧订单保持 NULL。仅将 `backtest_report.total_return` 与 `annual_return` 从 numeric(10,6) 放宽到 numeric(30,6)，保留六位精度。遇定制类型先复核，不缩窄。记录迁移前后行数、旧值汇总和耗时。生产 configure.py 会开启 AutoMigrate，服务启动会执行 Schema()，先完成受控迁移，单实例验证幂等性后再放开其他实例。
- 行情侧检查采集路径按需创建的 market_ingest 下 report_queue、request_budget、prefix_checkpoint、equity_prefix 及 market_sync_request_budget 的实际 schema、主键、权限与既有计数。核查现有同步命令的兼容性，不重置配额或检查点。新增 daily/history/monthly 计时器保持关闭，本批不切供应商、不跑专项补采、不导入测试库、不回填历史订单或改写 visible_at、冻结快照、旧报告。历史证据不足继续拦截。

迁移前后在回测库执行只读核对，先确认 search_path。另对照最终脚本核对预检索引定义及约束。

```sql
SELECT table_schema, table_name, column_name, data_type, is_nullable,
       numeric_precision, numeric_scale
FROM information_schema.columns
WHERE table_schema = current_schema() AND
 ((table_name = 'backtest_order' AND column_name = 'settlement') OR
  (table_name = 'backtest_report' AND column_name IN ('total_return','annual_return')) OR
  (table_name = 'backtest_preflight' AND column_name = 'delivery'));
SELECT count(*), sum(total_return), sum(annual_return) FROM backtest_report;
SELECT count(*) FROM backtest_order;
```

### 3. 切换和上线验证

在维护窗口保持入口关闭。按已审核路径更新行情、公式、回测、MCP、网关及 Web，先验证依赖再恢复入口。全量脚本需明确目标 QUANTLAB_SERVER、QUANTLAB_SSH_PORT，核对实际上传包摘要与退出码。若实际顺序不能保证隔离，先停止。保留旧静态资源供已打开页面使用。

|检查|放行标准|
|---|---|
|服务与站点|逐项对照 systemctl list-units 'quantlab@*'、list-timers、journal 和 RPC 监听。nginx -t 通过，127.0.0.1:8000/healthz 与经 Nginx 的 /healthz 正常。/api/v1/dashboard/metrics 返回 code=0 且含 today_backtests。外网入口、脚本和样式可加载，核对哈希与浏览器控制台。|
|目录与预检|按 [168 项清单](acceptance-v15-168.md) 核对限制。FINANCE(1) 在嵌套和卖出条件也拒绝，允许的调用仍查日期证据。预检输入变化返回 PREVIEW_CHANGED 且不建任务。固定股票池按提交配置复用，撤权后停止。|
|资金与报告|验证先卖后买，受阻卖单不贡献现金。初始 10000、股价 10、费用 5、目标 1000 股时成交 900 股，余 995。无负现金、超卖或重复成交。旧报告仍可读，新订单结算与报告一致。|
|退市|普通模式持仓确认退市后停止，返回 DELISTED_HOLDING，页面说明退市原因和调整方法，不可重试。研究模式仅凭签名样本配置启用零回收，撤单清仓、现金不变、无虚假成交且展示质量警告。普通行情缺口不得判为退市。|
|并行功能及观察|验证预检投递回执、研究编辑与行情面板独立交易日。恢复原调度，分步开放提交，观察至少 15 分钟并跟踪下一轮同步。对比发布前错误率、延迟、数据库锁及队列积压。|

写入类和故障场景先在隔离环境执行。线上默认仅做只读冒烟，写入需另外覆盖专用测试身份与清理权限，未执行逐项标注。专项全市场重跑和并发优化仍延期。

### 4. 停止与回滚

1. 基线、授权、备份或清单不符时禁止写入。迁移失败、锁超时、关键服务异常、页面资源缺失、业务断言失败、错误持续上升或到达最迟回切点，立即停止放量。记下批次、日志、失败步骤和新写入边界，保持互斥并暂停消费。
2. 未提交的迁移回滚事务。已提交的兼容性扩列保留，禁止直接删除 settlement 或缩窄收益率。隔离新版预检、任务和快照，防止旧版重放。确认旧程序兼容当前数据后恢复上一组程序、配置、单元和 Web 链接，校验摘要，检查 Nginx 后重载，按原依赖顺序重启。
3. 若旧版不能安全读新数据或有损坏，保持停写。先将备份和 WAL 恢复到独立实例，核对恢复点后新增业务与幂等回执，提出差异处理方案，取得专项恢复授权后再切换。禁止原地覆盖或丢弃新订单。
4. 重跑服务、Web、旧报告、订单汇总和队列核对，恢复原有任务与入口。记录恢复时间、版本、数据差异及未解决项。失败不归档。成功后核对临时路径、设备及 inode，只清理本批无引用临时文件，保留备份和旧资源。逐仓追加回执，封存、核验 dev 推送后再按 FLOW 归档。

