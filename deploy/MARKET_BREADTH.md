# 市场宽度盘后任务

本说明供发布评审核对。仓库中的单元文件尚未安装。生产操作前核对目标、版本、备份与恢复方案，单独取得授权。

1. 在行情所在库用迁移账号执行 app/market/infrastructure/postgres/breadth/daily.sql。检查已有表结构与迁移一致。给独立任务账号授予 market_ingest 和 breadth 的 USAGE，行情库内 session、batch、daily_price、daily_revision、daily_revision_row、stock_suspension、sector_daily、sector_member、sector_label 仅 SELECT。给 breadth 下 current、calendar、feature、member、benchmark、index_basis、total 授予 SELECT、INSERT、UPDATE、DELETE。行情查询服务需读取这些宽度表。运行账号不得继承行情写权限或所有者权限，至少允许两个数据库连接。
2. 按最近 60 个交易日及至少 249 个预热日核实历史主档、复权因子、日线、停牌记录、行业与四条基准，停牌可能延长预热。指数成分只用截至当日已发布的有效名单。首份缺失时对应股票池不可用。先用 market-breadth -plan -to YYYY-MM-DD 核对缺口。缺主档时计划将列出 bak_basic，按下节核验。此命令不会补数。
3. 先安装匹配版本的查询服务、/opt/quantlab/bin/market-breadth 和 quantlab-market-breadth.service。单独的 /opt/quantlab/market-breadth.env 仅设置 MARKET_BREADTH_DSN 和 MARKET_BREADTH_DATABASE（实际库名），由 root 保管并限制读取。不要复用采集密钥。确认 systemd 支持 OnSuccess 后，再更新 quantlab-market-backfill.service 并重载单元配置。无需额外定时器。先核对首批结果再开放页面。
4. 采集成功后任务启动，上海时间 19 点前取前一自然日，休市跳过。缺日历或校验失败时查看单独任务日志，行情任务不重跑。补齐输入后可指定 -daily -to YYYY-MM-DD 重试。相同来源无需重算，逾期任务不能覆盖较新日期。
5. 停用时撤去触发配置并重载，移走专用环境文件，核对是否仍有运行任务。未提交事务失败自动撤销。保留已提交数据。若已提交数据有误，先关闭展示，再核实备份并按获批恢复方案处理。同库滚动更新不提供已提交版本的一键回退。

## 历史名单补录

- 先应用新版 daily.sql。盘后账号另需读取 breadth.history_master。补录账号只读行情、日历与修订，需要读写 breadth.history_master、breadth.request_count，以及既有共享调用额度账本 market_ingest.request_budget 的 SELECT、INSERT、UPDATE。无需行情表写权限。凭证与盘后账号分开保管。
- 复核近期 stock_basic 的上市、退市、暂停上市覆盖和采集时间。用 market-breadth -plan -to YYYY-MM-DD -max-requests N 查看清单。按日期核对 bak_basic 缺口、MasterRevision、预热范围和共享额度。未设置时请求上限为 500，5500 只、309 日的合成样本需要 618 页。实际分页和可用额度以运行前核实为准。
- 只在确定目标库、恢复方案和取数授权后，用相同日期、窗口和限额执行 market-breadth -history -to YYYY-MM-DD -max-requests N -approved-plan DIGEST。环境中设置专用 MARKET_BREADTH_DSN、MARKET_BREADTH_DATABASE 和 DAOSHARE_API_KEY。仅处理历史名单。每页先登记计划和共享配额，失败消耗额度。逐日核对成功才保存该日结果。重复审计后只对剩余缺口申请下一批额度。
- 原生逐日名单优先。上游撤回时先核实来源，不用后补名单覆盖。历史名称来自当日，上市日含、退市日不含。未知代码、上市日冲突、未获证实的发行阶段等会停止，按报错日期与代码回查。不得猜测上市日期或迁码。当日有效股票仍须在计算时核实价格、复权与停牌。补录不会发布统计或修改行情。

## v7 主档核验

本版只做本地模拟。实施迁移前需另行安排发布。daily.sql 为已有 history_master 增加 issuance_hash，并建立 issuance_evidence。计划核验、历史补录、盘后任务需读取该表。证明维护与计算权限分开。上线前先迁移并重新生成计划。计划里的 Issuance 会列出证据引用，source_ref 只填写不含凭据的核验记录编号。

- 相同代码、上市与退市日期、身份、名称及状态的主档行只保留一次。同一交易所代码、证券身份和上市日下，若上市记录 L 缺退市日且退市记录 D 给出唯一有效的退市日，采用 D 的日期。两边都有退市日时必须一致。退市日当天及之后排除。若当天仍有报价，计算失败并保留上一版。不同上市日、不同明确退市日、同状态冲突或暂停上市状态矛盾均停止。历史名称来自当日名单，原生双状态上市期使用 L 名称。重复分页行仍拒绝。
- 发行证明是经独立核实、精确到交易日与代码的未上市事实。仅可由受信维护者登记，来源由 source_ref 追溯。应用不判断外部文件真伪。禁止从名称、无报价、空上市日期或未来申购推算具体上市日。不得自动跨日沿用。无主档且缺少上市日期时，须有当日证明并通过日线、停牌批次及代码核对，才允许排除。
- 证明录入、撤回或变更后重新生成计划。旧证明下的补录记录需重新核验。若当前名单、行情或停牌证据矛盾，保留前次成功结果，按代码回查。错误按代码排序，最多展示 20 条并列出剩余条数。前版无法识别新证明，回退时应先停用任务，核验受影响日期的备份和依赖后再恢复。


v7 的盘后版本包含 master7 标识。无需新增表，按原规则校验来源。旧版保留的历史名单不自动改写。对于此前因日期冲突未能补录的日期，需先重新审计缺口。离线回放时将 BREADTH_SAVED_CASES 指向本地 samples-v6/anomalies.json 的绝对路径，再运行 go test -count=1 -v ./app/market/infrastructure/postgres/breadth -run '^TestSavedDelisting$'。该测试只读取已保存子集，不连接数据库或供应商。未指定文件时该项会跳过。

## v8 发行阶段本地回放

仅用于核对留档。BREADTH_SAVED_CASES 指向变更目录下 samples-v6/anomalies.json 的绝对路径，变更目录还需包含 issuance-v8.csv 和 source-validation.md。执行 go test -count=1 -v ./app/market/infrastructure/postgres/breadth -run '^TestSavedIssuance$'。如需检查数据库保护，BREADTH_TEST_DSN 只指向本机一次性 breadth_test，执行同包 TestSavedIssuanceDB。未设置输入时相应用例跳过，不计为通过。

清单只记录 2026-12-11 的三条发行观察。来源列指向本地记录的行号，程序不打开网址。临时库中交易与停牌批次为模拟数据，证明撤回、批次失败、出现交易或停牌记录时不能据此排除。测试结束回滚。生产程序不自动读取该文件，不得作为永久排除表或全量行情核对结果。

## v9 首批专用输入与日常增量

仅限 2026-12-11 截止批次。由已验收副本分别使用 Go 标签 breadthfeed 构建 market 与 market-breadth。默认构建保持原始查询路径，用于回归及不安装专表的环境。网关沿用已核对的策略中心版本，Web 以 VITE_MARKET_BREADTH=true 构建。不得使用会覆盖其他服务的全量安装器。

1. 运行变更下 acceptance-tools/reconcile.py 重建新的输入目录。python3 -B deploy/breadth-input/bundle.py 输入目录 生成离线 psql 文件，核对清单与打包时摘要。禁止替换输入文件或直接导入测试数据库备份。
2. 经发布授权并核实备份后，在指定行情库执行 daily.sql，按最小权限建立角色。对经过摘要校验的离线 SQL 使用 psql -X -v ON_ERROR_STOP=1 -v target=实际数据库名 执行。该批只写 breadth_input、breadth_feed 与 breadth，失败时事务回退。同摘要重复执行不覆盖数据。执行 permissions.sql 传入 reader 和 runner 两个角色名。服务读取账号和盘后账号均不得拥有专用输入表。
3. 在受限盘后环境执行 market-breadth -to 2026-12-11 -offline-bundle ef275f3ee4fb38c195a950115af0c6dd808221284141c4d093668babe9cc64d9，逐日复核，可续跑。再执行 market-breadth -daily -to 2026-12-11。核对当前版、四周期、行业、指数及明细。不得用 history 从网络补取首批。遇到新的原生历史修订、撤回或价格、行业、停牌冲突应停止，保留现场复核。
4. 仅切换 market 和宽度任务，保留原采集服务及环境文件。使用独立 systemd drop-in 增加 OnSuccess，禁止覆盖采集单元。确认市场服务、网关、现有策略中心、历史日期披露和明细可用，再连同旧资源原子切换 Web。新日必须有原生主档、因子、日线、停牌、行业、基准和日历。缺失时保留旧版和真实统计日期，本批不建立外部采集任务。
5. 出错先核对链接与进程归属，撤销本次触发、回切旧 Web 和旧 market，核对系统服务、RPC、监控及原有功能。保留独立表和证据。恢复数据前核对恢复点与授权。
