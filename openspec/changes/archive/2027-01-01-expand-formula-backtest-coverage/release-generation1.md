# 日线公式回测联合发布预案 · 2026-12-29

**暂停在发布准备。** 以下是待执行步骤。两仓候选都遗漏最新 dev 改动，且未取得本轮生产实测版本。禁止用现有候选覆盖线上。

## 版本与目标环境

计划联合更新 QuantLab 与 QuantLab-FE。生产站点参考同日行情中心归档的 `https://quantlab.wang`，目标主机、端口、运行版本、Web 链接、数据库实例和窗口均待核实。历史回执不能代替本轮实测。

|仓库|第一代隔离基线|用户验收的提交|本轮 fetch 前后相同的 origin/dev|远端独有 / 候选独有提交|
|---|---|---|---|---|
|QuantLab|62e483567c827f692e1efad228fa04eff9852fad|19982265b1be3783f5c9cc7e25e47e81e5cf0ebf|f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1|16 / 28|
|QuantLab-FE|c2ff96974273a7ff95c1f28d95ba154c59ae2bb0|274a60fe57a50914f6d76009d6f17f1d3e127d3d|558b8443d1810e6655c8e32cad8d31e96229b074|46 / 9|

规格主仓及两个绑定目录已同步远端引用，历史连续。两绑定目录干净，规格主仓有无关改动，严禁从主仓打包。两仓 `git merge-base --is-ancestor origin/dev HEAD` 均返回 1。两仓 prepare-release 诊断均返回 unknown or changed baseline，未用开发分支冒充 observed-base。

[验收报告](test-report.md) SHA-256 为 `ec27c4259d27edc0318a46643cc82a7b2d1a4f2aa968ac480e3510d1586085f3`。复核运行 6 的五个本地二进制摘要及运行 4 的 Web dist 清单摘要，与 [gates.json](gates.json) 一致。macOS arm64 本地构建和目录清单均不可直接用作生产包。生产 Linux amd64 制品及 Web 归档尚未生成。

## 发布步骤及回滚条件

### 1. 解除基线阻断

1. 在获准的目标只读核对运行进程与磁盘二进制 SHA-256、Web 当前链接、入口及资源清单、部署回执和配置摘要。逐仓映射完整提交，涵盖未进 dev 的线上改动。无法唯一映射则停。确认最新 dev 与线上应用树的差异及兼容性。
2. 重新 fetch 两仓，保留原树和验收证据。按 FLOW 记录迁移决定，用 workspace replace 建立新一代隔离树。按序审核并移植本需求提交，跳过等价和无关变更。重点合并 proto 源再生成代码，核对预检投递与回执、重试、执行器、行情覆盖、公式计算和前端研究页、详情、API 类型。用 range-diff 和全量差异复核并行功能。
3. 解决下述迁移编号冲突。每仓导出前及持联合锁首次写入前执行 `sh .devflow/skills/deploy/scripts/check-baseline.sh "$CANDIDATE" "$DEV_SHA"`，缺脚本的仓使用主仓同一脚本绝对路径并在目标仓根执行。退出 3 重新整合，其余非零排障。重做独立测试和构建导出，重跑报告 AC-01 至 22、并行变更回归和迁移演练。新候选重新验收。逐仓执行下式，变量须来自该仓实测与当前绑定，任何不一致停止。

   ```sh
   python3 scripts/devflow.py check --root . --change expand-formula-backtest-coverage \
     --change-root "$SPEC_ROOT" --action prepare-release --observed-base "$LIVE_SHA" --json
   ```
4. 核实 Go、Node/npm、锁文件、令牌可用性和目标架构。优先审核仅替换受影响服务及 Web 的路径。若只能用全量脚本，须逐项确认配置、基础设施及其他服务重启范围。指定隔离构建的 QUANTLAB_FRONTEND_DIR 和私有唯一 QUANTLAB_RELEASE_FILE，使用 `bash scripts/deploy-production.sh --prepare-only` 演练。含令牌的归档限 0600，记录单文件摘要和包内清单。正式脚本会重建，限定同包授权时只能用经审查的同包入口，否则停止。禁用开发部署脚本，不叠加行情专项或 Web 同步脚本。
5. 确认新版本、环境、操作范围、窗口、恢复权限并获生产授权后，逐仓改用上述命令的 production 动作，登记实际制品、唯一尝试号及互斥策略。持联合锁到验证完成，重读生产与远端，任一漂移即撤销本批切换。

### 2. 窗口、备份与生产数据迁移

- 选择非交易时段，避开采集和维护任务。以恢复演练耗时预留回滚时间，未确认窗口结束时间和最迟回切点不得开始。记录发布前 15 分钟的错误率、延迟、队列、连接、磁盘、服务、端口、定时器和最新交易日。暂停新提交、重试及相关调度，等待在途任务清空，隔离旧预检，禁止新旧消费者混跑。
- 保留旧程序、配置、systemd 单元、定时器启停状态、Nginx 配置和 Web 链接及旧资源。由数据库运维在受控环境备份受影响库、结构和权限，记录恢复点、校验和、可用 WAL 和空间。在隔离实例验证还原、行数及旧版读取。不得将生产账户明细导出本机。
- **迁移编号冲突**。dev 已用 `0006_preflight_delivery.sql` 增加预检 delivery 和索引。保留该文件及嵌入顺序，整合时建议将候选 `0006_cash.sql`、`0007_report_capacity.sql` 依次顺延至 0007、0008，按最终未占用编号更新 embed.go、引用和测试。核对已执行记录和实际结构，禁止覆盖旧迁移。演练空库、旧库升级及连续两次启动。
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

## 授权记录

2026-12-29 用户确认原候选验收和发布准备，详见 [review.md](review.md)。无生产部署、迁移、测试写入、定时器启用或恢复授权。

## 执行结果与冒烟验证

仅完成远端同步、候选与本地制品核对、迁移审查和预案。未连接生产，未打生产包，未执行生产备份、迁移、切换、冒烟或回滚。解除阻断后追加实测基线、批次、授权、制品摘要、备份恢复证据、窗口、逐项结果、监控对比及清理记录。
