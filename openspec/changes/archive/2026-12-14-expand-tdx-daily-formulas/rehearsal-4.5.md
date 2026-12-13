# 4.5 双仓隔离演练

2026-12-13，Asia/Shanghai。实际 Gateway、Strategy、Formula、Backtest、Market 和 User 服务连接专用 PostgreSQL 16。浏览器以本机 Chrome 加载两套 Vite 生产构建。服务和测试代理绑定本机回环地址。账户、证券、行情和供应商响应均来自夹具。

## 制品

| 仓库 | 旧版来源 | 候选版来源 |
|---|---|---|
| QuantLab | `e5d679de00586cb00d3e151e465d3521e041f3bd` 的归档源码 | 同一 Git 基线上的本地 1.1–4.4 工作树 |
| QuantLab-FE | `8de3996cb5b5127379e7521bb6e844da6d3e836e` 的归档源码 | 同一 Git 基线上的本地 1.1–4.5 工作树 |

| SHA-256 | 旧版 | 候选版 |
|---|---|---|
| Gateway | `b00440561893704115ecdd6dc7a20bf92175c909d63ef013f842e24c456914f9` | `1513a8c2eb5af03890fcaf8f5d79b8bcc9c1b7bcf2b73a79be55363cb42b1cd5` |
| Backtest | `22667bbefb866b9844db341249b2c27aab05069b148f5bc631559f2e4d27e0fd` | `6049ffb04a23dd203cf7d29dd55aabf0fddf0dfa71d720691887311f2040335d` |
| 前端构建目录清单 | `3429d3998c7c8848a0cc306188bf87cae0bbdb30ab862330eeed6800450e8a81` | `f80feab862fecee8685c7b691fe3841ab9270d4c7a22e10b860a5221c1d084a6` |

前端摘要按排序后的相对文件名、空字节和各文件 SHA-256 原始字节拼接计算。候选制品来自未提交工作树，包含构建时已有的独立形态选股改动，本轮验收覆盖公式口径相关路径。

## AC-3.1 迁移、切换和混合版本

| 前端 | 后端 | Chrome 实测 |
|---|---|---|
| 旧 | 旧 | 旧策略编辑器可打开，界面无兼容选项。 |
| 候选 | 旧 | 原口径可选，兼容选项禁用，并提示当前服务尚未开放。初始混合及回滚后均验证。 |
| 旧 | 候选 | 旧编辑器可打开，界面无兼容选项。 |
| 候选 | 候选 | 兼容选项可选，恢复候选服务后再次通过。 |

旧服务创建策略 1、版本 1、公式库条目 1 和回测 1。切换前检查三个业务表均无口径和回测快照列。使用 `pg_dump -Fc` 备份，在同一容器的新库用 `pg_restore --exit-on-error` 成功恢复，查得策略版本、库公式、回测任务和成交各有 1、1、1、2 条，回测口径列仍未出现。

候选服务启动后，旧记录 ID 保持，版本、公式库和回测 API 回读 `quantlab_v1`。新增五列分别为三个业务表的 `formula_profile`、回测的 `daily_snapshot_id` 和 `account_snapshot_id`。旧版制品已写入的首笔成交日期为运行日 2026-12-13，升级及回滚均原样保留。候选版以同一旧策略新建回测 2，首笔成交日期为 2025-06-10，符合 4.3 所核对的原口径计算和候选版成交时间修复。

旧后端不会确认兼容口径。浏览器夹具另模拟页面已选兼容口径、保存前后端回退的竞态，保存失败，策略写请求为零。旧前端在兼容记录已存在的环境中只做只读验证，兼容版本的编辑及执行由候选服务恢复后开放。

## AC-3.1、AC-3.3 队列与回滚

1. 候选服务以一个 worker 运行。临时锁住夹具 `market_bar` 后创建两笔兼容回测。任务 3 进入 `RUNNING`，任务 4 保持 `QUEUED`。任务 4 的口径、日线快照和账户快照字段分别为 `tdx_daily_v1`、`16`、`0`。
2. 在本地代理冻结兼容目录、兼容试算和策略、公式库、回测的写入。抽查兼容目录、新建回测和写策略版本均返回 503。中断候选 worker 后解除夹具库锁，启动旧制品，设 `Queue.Enabled=false`。旧服务日志为 `requeued=0 failed_stuck=1 inspected=2`。任务 4 仍排队，口径与固定输入保持。任务 3 按孤立运行任务处理为失败。旧服务原口径试算和旧回测读取仍通过。
3. 在旧版运行期间用候选数据维护夹具发布一份历史财务修订，最新快照推进到 17。恢复候选 worker 后日志为 `requeued=1 failed_stuck=0 inspected=1`。原任务 4 自动完成，仍固定快照 16，首笔成交为 2025-06-06。解冻后用快照 17 重新试算同一规则，选择结果为空。

回滚仅切换程序，业务扩展列和已发布快照保留。旧服务读取兼容版本时省略口径字段，因此回滚制品的兼容写入和计算依赖流量入口冻结。该冻结通过本机代理演练，部署目标的等效配置仍须在发布阶段核对。演练未启用旧版数据写入器，以便保留快照发布和检查点的事务语义。

## AC-2.6 维护检查点

在同一专用容器的独立库中运行 `TestPostgres_BackfillCheckpointRestart`。首次运行用持久化请求预算在 `stock_st` 第二个交易日的翻页中断。关闭原连接池，之后重新打开连接池并获取 loader 锁。

| 执行 | `stock_st` 实际请求 | 发布与检查点 |
|---|---|---|
| 中断前 | 2025-06-05 第 1 页，2025-06-06 第 1 页 | 快照 3。六月五日完成，1 行。六月六日保留缺口，0 行，无完成标记。 |
| 重启后 | 2025-06-06 第 1、2 页 | 快照 4。六月五日未重取，仍为修订 3。六月六日完整发布 2 行并记为完成。按快照 3 查询六月六日仍为缺口。 |

真实 PostgreSQL 执行交易日历、预算、批次、修订、覆盖和锁操作。DaoShare 使用离线翻页响应，未测供应商线上可用性和实际数据覆盖。历史客户端对照仍沿用 4.3 的待验收项。

## 回归入口

- 后端制品使用两套源码分别运行 `go build -o <制品目录>/ ./app/gateway ./app/backtest ./app/strategy ./app/formula ./app/market ./app/user`。
- PostgreSQL 行情与修订用 `go test ./app/formula/tests -run '^TestPostgres_FormulaE2EFixture$' -count=1`，分别设置隔离 DSN 和 `FORMULA_E2E_PHASE=seed` 或 `correction`。
- `go test ./cmd/market-backfill -run '^TestPostgres_BackfillCheckpointRestart$' -count=1 -v` 通过。使用新建的本机 `/tdx_drill_ingest` 库和 `MARKET_DRILL_TEST_DSN`。
- `go test ./cmd/market-backfill ./app/backtest/application/backtest ./app/formula/tests ./app/strategy/tests ./app/gateway/internal/...` 通过。
- `node --test scripts/formula-mixed-profile.browser.mjs scripts/formula-profile.browser.mjs scripts/formula-dsl.browser.mjs` 共 3 项通过。设置浏览器、Playwright 模块路径和本地前端地址。`node --test scripts/formula-availability.test.mjs` 共 2 项通过。TypeScript 和两套 Vite 生产构建通过。

本轮证据用于 4.5 的隔离验收。尚待正式产品验收及授权环境的发布验证。
