# 通达信单口径 Coding 记录

2026-12-14。基线为 QuantLab `39087a2` 和 QuantLab-FE `2b4e3bf`。TD v1 与任务清单已获确认。隔离构建使用两仓基线加本变更文件，排除形态选股、工具安装和工作区构建缓存。没有生产操作。以下记录分别列出失败行为或基线差异、实现与回归。阶段证据只对应开发夹具。

## 任务与验证

| 任务 | Red 或基线场景 | Green 与回归 |
|---|---|---|
| 1.1 | TestSingleDailyRequestProfile 在旧默认值、旧口径停用及未知值上失败 | Parse 统一执行值，StoredSource 保留历史来源。TestProfileReasonSurvivesRPC 和网关实测确认旧请求 400 与 FORMULA_PROFILE_RETIRED。 |
| 1.2 | 旧服务无参数目录只有 38 项，原 LONGCROSS 夹具与兼容行为不同 | 默认与显式通达信使用相同 159 项、编译和缓存。TestFormulaProfilePublicContract、TestFormulaProfileLongCrossDefaultAndCacheIdentity、编号函数及递归历史测试通过。修复重复哈希和局部变量遮蔽。 |
| 2.1 | TestSingleProfileSchemaDefaults 发现 saved_formula 仍默认原口径 | 批次加行锁，账本保存原值和错误，修订触发器保留原文。TestMigrateFormulaAndStrategyKeepsIdentityAndOldRevision 对 REFX 保留可修复错误，复跑新增零条。历史引用按固定修订编译，横截面、循环和授权测试通过。 |
| 2.2 | 同一默认值测试发现 strategy_version 仍写原口径 | 仅更新版本口径，不调用发布和同步服务。版本身份、原规则和重复执行经 PostgreSQL 测试与三库演练验证。 |
| 3.1 | TestOriginalReplay 最初接受重复交易日，TestSnapshotRequirements 对纯价量错误要求全部快照 | 核对归档身份、时间、行情版本、复权、日历与指纹。按编译计划检查依赖，拒绝无从证实的输入。账户撤权、指标版本、晚到数据回归见 history.log 和 browser.log。 |
| 3.2 | 归档登记后变更源账号，曾错误创建目标 | 锁定源行后复查账号，关联和目标事务提交。TestOriginalReplay 两个并发请求共一个目标，重复 CLI 迁移沿用同一 ID。 |
| 3.3 | TestPostgres_QueuedReplayKeepsFormulaProfile 暴露旧空值队列测试仍预期运行，缺省新建和历史空值需分开验证 | 新建省略与显式均第 5 根成交，历史空值拒绝运行。队列补送、会话锁、条件认领、清理目标部分产物。TestOriginalReplay 覆盖中断、失败、取消、同 ID 重试，固定快照重试及超时回归通过。 |
| 3.4 | 目标任务归属变化后测试报 leaked other owner task link | 双向投影检查归属，归档读取再次校验，列表按源任务去重。TestOriginalReplay、真实网关详情、旧链接与关联 ID 回归通过。 |
| 4.1 | 前端源码测试发现编辑器仍展示原选择器 | 删除选择器，编辑、保存、复用、补全和诊断使用同一目录。混合服务返回缺失或错误口径时阻止保存，3 组浏览器脚本与 3 个前端单测通过。 |
| 4.2 | 同一浏览器脚本在基线构建找到 0 个重算入口，预期 1 个 | 新构建桌面和移动端各 1 个成功结果入口。阻塞、失败、取消、排队和返回原记录均验证，旧任务无重试或取消按钮。 |
| 5.1 | 基线默认目录 38 项，旧夹具默认成交日期为 6 月 10 日 | 新构建 159 项，试算和选股均 6 月 5 日触发，6 月 6 日成交。快照 16 到 19 后原快照重试和独立重算逐笔一致，原始成交未变。 |
| 5.2 | 第一次回切将旧服务启动后状态与备份直接比较失败。旧服务启动即终结遗留运行态，即使队列关闭 | 分别断言还原后、启动后状态及中断原因。三库恢复、旧制品回切、部分续跑、放流后保留新写入的前向恢复均通过。 |

## 可复核证据

- 后端执行 `go test -count=1 ./app/formula/... ./app/backtest/... ./app/strategy/... ./app/gateway/interfaces/handler ./cmd/formula-profile-migrate ./pkg/formulaprofile`，工作区数据库回归和隔离代码回归均有 25 个包通过。[隔离输出](evidence/go.log)。同范围 go vet 通过。无测试文件的包不计入。另以独立临时数据库启用 FORMULA、STRATEGY、BACKTEST、PROFILE_MIGRATION、CROSS_SECTION、ACCOUNT_FORMULA、BLOCK_HISTORY、COMPANY_HISTORY 和 SECURITY_HISTORY 的 TEST_DSN。[六项专项检查](evidence/history.log)。
- 前端 npm run build 与 npm run lint 均通过。工作区缺 ESLint，使用隔离依赖检查。Chrome 运行 scripts 下 formula-availability.test.mjs 及 formula-{profile,dsl,mixed-profile,e2e,replay}.browser.mjs。[7 项加 1 项](evidence/browser.log)。联调使用 6 个本地服务与 PostgreSQL，切页时临时代理记录客户端断开，浏览器断言均通过。原回测由已知夹具构造历史来源，未使用真实生产归档。
- [三库演练](evidence/drill.log)使用队列关闭、隔离代理冻结写入、各库 pg_dump 和新库 pg_restore 后按主键校验业务行摘要。201 条公式分 200 和 1 条，事务约 234 和 1.63 ms，第一批查询含行锁约 2.84 ms。单策略约 2.13 ms，3 个回测盘点写入约 7.34 ms。另一次[受控锁冲突](evidence/contention.log)观测 PostgreSQL Lock/transactionid，选取并加锁 1.068 s，事务 1.348 s，进程峰值约 18.36 MiB。选取时间包含 SQL 执行。
- 旧制品与还原后旧制品均返回 38 项，Web 入口摘要前缀均为 e069950f4e63a021。新制品返回 159 项，入口 5a929785b4224c32。放流前按账本复原字段并在备份还原库核验原状态。放流后冻结并前向重启，保留新增记录。独立 Kafka 4.0 消费组用测试消息验证[位置与积压](evidence/offsets.log)从 1/1 到 1/2 再到 2/2。服务联调中关闭策略同步，未向生产或真实业务主题发送事件。
- [性能](evidence/performance.log)使用 Linux ARM64、500 只证券、120 个交易日、3 个重叠板块，逐场景预热后 3 次。对照[上版 10 次基线](../archive/2026-12-14-expand-tdx-daily-formulas/performance-4.4.md)。单日基础和横截面 p95 从 48.91、364.26 ms 到 55.53、384.14 ms，120 日回放从 0.983、24.876 s 到 0.962、29.113 s。均在 3 s 和 90 s 预算内。最大 RSS 增量 71.69 MiB，取消 2.68 ms。样本数不同，不能据此断言性能差异显著。

## 下一阶段和操作边界

迁移入口为 cmd/formula-profile-migrate。通过 QUANTLAB_PROFILE_MIGRATION_DSN 逐库指定连接，-entity 取 saved_formula、strategy_version 或 backtest_job，默认只读。写入前冻结写入和消费者、排空活动任务并备份，确保新表已建，显式 -apply，每批最多 200 条。公式与版本以原口径剩余行和逐行账本续跑，回测以源任务唯一关系续跑。单条补证用 -source-job、-original-archive 和留存时的 -archive-sha256。按依赖配置 QUANTLAB_REPLAY_MARKET_DSN 与 QUANTLAB_REPLAY_FORMULA_DSN。归档须含源任务 ID、用户 ID、原创建时间、数据版本、复权口径、交易日及已复权价量。不得取最新行情拼接历史输入。

隔离演练中无归档的两条任务均阻塞，另一条已取消。独立联调中有可信输入的一个样本重算成功。上线前按旧来源 ID 去重，分别统计取消、待核验、阻塞及原因、已排队、运行、失败和成功数。覆盖率以通过原输入核验的任务数除以未取消的原口径任务数，完成率单列。尚未盘点生产数据。发布前还需验证真实留存归档的完整性、业务消费组位置、制品及恢复点，并单独取得发布授权。

## Test 回退修复 4.1

2026-12-14。独立浏览器场景填入小写 hysyl(C)，关闭补全并将指针移动到函数名。第一版只在补全菜单显示签名，等待 .cm-tooltip-hover 3000 ms 超时。回到 Coding 后在 QuantLab-FE 的 src/dsl/completion.ts 复用函数签名和帮助信息生成器，使用 CodeMirror 语法树识别函数名，大小写不敏感。src/dsl/language.ts 限制提示宽度。未修改接口或需求，也未改变审批范围。

npm run build 和 npm run lint 通过。node --test scripts/formula-dsl.browser.mjs 在本地 Chrome 通过，耗时 5.52 秒。断言覆盖参数、说明和依赖，保留了旧目录拒绝、分页、补全与前视诊断用例。补充公式修复页面测试，首次定位“我的公式”同时匹配标题和切换控件，改用控件 title 精确定位。独立数据库断言见 test-evidence/identity.log。
