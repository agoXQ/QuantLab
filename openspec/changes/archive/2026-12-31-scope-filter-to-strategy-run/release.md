# 策略回测与模拟盘 · 联合发布方案 01

**第 04 批已上线，三项验收通过。实际交付与回执见文末，以下保留各批次历史。**

**历史计划 · 2026-12-31 上海时间，Deploy 准备完成，待合入与生产授权。** 用户已验收两个候选。未向远端推送，未上传或切换，未改生产配置、行情或用户账户。首次现场检查时行情历史和宽度任务均在执行。下面的操作为计划，备份和恢复验证尚未执行。

## 版本与目标环境

本次仅含 scope-filter-to-strategy-run，两个手动目标均为 refs/heads/dev，先后端再前端。生产为 https://quantlab.wang ，VM-0-11-ubuntu，43.139.151.228 端口 22，Linux amd64。现场 [主干](evidence/deploy01/fetch.log)、[环境](evidence/deploy01/observed.txt)、[生产映射](evidence/test/baseline.md) 和 [制品复核](evidence/deploy01/integrity.txt) 一致。仅用冻结的原包，禁止由共享工作目录或全量安装脚本重建。网站旧版为 /var/www/quantlab/releases/personal-formulas-d7c0a1dd-02。保留原主工作区未提交内容。

### BE6 · prod/quantlab.wang/backend

- 实测 P 与主干 M 均为 `77d7635f15d1ee962df9e768b8c164eab1ca201c`，修订 `core-web-d6fe46c-926455a-02@fb1122e841af6df2`
- H `6a7984bae9a56a0b7970b8e7a9040eac5a837ff4`
- R `fb2ef52a89e23ebee03aca78a3a9e5d903c97c38eac42de0a52303591367e0fe`
- 构建运行 `943db5d93bbb41f8b14c4cad2247d64f`，文件 `/Users/agoxq/.devflow/test-runs/filter-1231-01/BE6-build/filter-backend-linux-amd64.tgz`
- SHA-256 `0303640eb4dacf63a0d8371055a8bc28d72f0344e6a1a5c6405d00fb3ddae85b`
- 拟合入操作 `filter-be-6a7984ba-merge-01`，拟生产尝试及操作 `filter-be-6a7984ba-01`，均未发起
- [整版准备通过](evidence/deploy01/BE6-prepare.json) · [完整冻结清单](evidence/test/BE6-out-freeze.json)

### FE4 · prod/quantlab.wang/web

- 实测 P 与主干 M 均为 `d7c0a1dd87a2839f6e50d3b40f1e49118a73f267`，修订 `personal-formulas-d7c0a1dd-02@64514-2621441`
- H `9109c653d279317d33b3bbbf22878471ad173993`
- R `11187ecb74dc2977991ffcce97b2b8fe8d9006dfccfd80e3c89ac0c8a01f2635`
- 构建运行 `26fe50a3646f468089024ab3254c8048`，文件 `/Users/agoxq/.devflow/test-runs/filter-1231-01/FE4-build/filter-web.tgz`
- SHA-256 `97fa9f41134d5de60f5d35b9e86187c545b265a90bf56561b92cec61800a0d21`
- 拟合入操作 `filter-web-9109c653-merge-01`，拟生产尝试及操作 `filter-web-9109c653-01`，均未发起
- [整版准备通过](evidence/deploy01/FE4-prepare.json) · [完整冻结清单](evidence/test/FE4-out-freeze.json)

## 发布步骤及回滚条件

### 合入与维护窗口

1. [权限查询](evidence/deploy01/permission.log) 顺序为后端、前端。两仓可推送、dev 未设保护，无未决操作。取得合入许可后再查两仓状态、基线、生产修订和权限。逐仓登记 merge 意图，使用校验远端旧值 M 的 pre-push 钩子和普通快进推送，禁用强推。实际读回 H 后逐仓 record。若结果未知先查询。任何偏差停止，不能用另一候选的验收或授权替代。
2. 以合入后的实际 H 和复读的 P 核对两仓生产授权范围，取得具体生产和回切授权。选择无采集冲突的非交易维护窗口，建议预留 60 分钟，末 15 分钟用于恢复。预先完成可逆的验证工作，切换时网关和回测等服务可能短时不可用。以执行端互斥方式依次取得 /run/quantlab-install.lock、/run/quantlab-release.lock、/run/lock/quantlab-formula-release.lock。锁内复查主干、远端落点、目标修订、文件身份和制品，逐仓重跑 check-baseline.sh、prepare-release 和 production。每仓写入前先登记本次 deploy 意图，锁持续到验证或回切完成。
3. 检查告警、任务、采集和锁，不抢占运行中的作业。记录定时器、服务与配置，限制新写入，排空回测、租约、派发、预检、MCP 请求，暂停相关任务、旧 worker 和受影响服务。旧快照不重算。生产准备时 [系统基线](evidence/deploy01/server.txt) 显示可用约 28 GiB，回测内存上限 1 GiB。存在 10 个模拟账户，未读取用户规则或操作账户。

### 备份、迁移与切换

1. 创建受限、独立、不可覆盖的 /opt/quantlab/backups/filter-6a7984ba-9109c653-01。留存旧程序、配置、服务与定时器定义、启用状态、Web 链接和静态目录清单。停写后备份回测、策略、公式及 MCP 相关库，逐个检查校验和、pg_restore 目录及隔离恢复后的关键记录。行情库约 54 GB，禁止在余量不足的系统盘直接复制整个库。提前验证可恢复的外部快照或异盘一致备份，另存受影响的修订、原始批次、投影、衍生证据、缓存版本和表结构。无法证明恢复能力即停止。
2. 逐仓原包私有暂存，记录本地与远端路径、设备和 inode，解包前后分别核对包与逐文件摘要。只交付清单内的 market、formula、backtest、strategy、mcp、gateway、market-backfill、market-sync、correct-suspension 和前端。先以受控事务执行回测 0007、0008，核对新增结算列和报告收益精度扩容。行情以同版存储初始化计划日历和停牌修订审计表。保留既有安全配置。strategy 专属 drop-in 启用 FORWARD_ENABLED=true 并验证回环 8092 的开户与删除互斥。暂禁新 worker 处理账户。
3. 三项数据验收按下节先核实可执行性，再逐项写入、复读。仅新增计划日历定时器。原包附带的三个通用公式定时器不在本次自动启用范围，避免触发全市场历史采集。按 market、formula、backtest、strategy、MCP、gateway 顺序启动并验证新程序一致性。先检验兼容接口，再从原包准备前端目录，补留旧版哈希资源，原子切换 current。验证合格后方可恢复新建和 worker，观察首轮处理。
4. 任一门槛失败立即停止扩大范围。未切换则保持旧服务，切换后在授权内恢复旧链接、配置、定时器和程序，复验健康与旧入口。保留兼容扩列。已出现新口径任务、成交或账户时不允许旧 worker 接手，先停写隔离并核对兼容读者。不得回放旧指纹、抹去新修订、缩列、直接覆库或删除用户数据。需要补偿修订或恢复生产数据时另核授权。部分成功和回切也逐仓记实，未知操作只查询原尝试。

### 三项上线验收条件

| 项目 | 发布前实测 | 执行与通过标准 |
|---|---|---|
| 2027 交易日历 | 生产 session 截至 2026-12-30，新计划表未建。上游 2027 实际响应未核实 | 先启动同包 forward-calendar 单次同步，再启用每日上海时间 06:20 的 timer。检查从实际排期起点逐日连续、明确闭市、2027 已公布范围、首个缺日和下一次调度。以只读预览验证首次收盘及下一开盘可跨年，重复同步不改相同版本，缺口不得猜测。缺少所需日期或同步失败不得签收。 |
| 容百科技 | [原批次](evidence/deploy01/data.txt) 5515，16 行完整，688005.SH 在 2026-01-16 为 S、09:30-09:30。1 月 13 日收盘 37.35，14 和 15 日有停牌，19 日有成交。 | 对照设计 D6 的公告。先运行 correct-suspension 默认预览，确认整批指纹、投影、成交和相邻交易日不变，仅限该证券日及原修订 5515。授权后按原修订号发布，版本漂移即停止。仅复核该证券的前收及停牌链，按新编号重建目标日 HALT_MATCH 和相关覆盖缓存，验证另外 15 行不变、旧修订可查。复测截至 2026-12-25 的 250 日窗口，前收估值、禁止成交、复牌恢复均正确。 |
| 指数报价 | [日期覆盖](evidence/deploy01/reference.txt) 和 [双源比对](evidence/deploy01/archive-coverage.txt) 见下。 | 按本次明确授权范围，用原包 market-backfill 的 bao_index_close 接口发布已核验的历史收盘价。每个日期按沪深 300 和上证指数各一条独立版本逐项核对。复验原回测 258 及预热、最新模拟盘窗口，逐日无缺价或冲突。模拟缺价仍需显示指数和日期。不得通过修改原始可见时间或放宽缺价校验放行。 |

T02 的沪深 300 均线需要 60 期。按 12 月 30 日收盘日末可见性抽查，近 60 期仅 13 期已有可直接读取的修订。原回测区间 2025-12-26 至 2026-12-25 加前 59 期，共 301 期，原始及配对行情各 301，日末可用 10，待补 291。缺口为 2025-09-26 至 2026-12-11。候选自带命令同时处理 000300.SH 和 000001.SH，这 291 日两个指数均通过归档摘要格式、完整来源和价格相等预查。拟限此范围最多 582 个收盘版本，逐日写入并非跨日期单一事务，失败须先查已提交日期。上述统计只验证数据前提，最终按候选执行路径复验。不得扩大到其他指数、日期或暂缓函数。

## 授权记录

[用户对两仓的验收原文和范围](review.md) 已登记，成交明细分页另行优化。两仓 prepare-release 均通过。合入、生产发布和失败回切尚未执行，未代填生产审批。本次涉及短暂停服、备份和恢复验证、数据库扩展、有限批次新增数据及服务开关，需要核实具体授权。

## 执行结果与冒烟验证

当前只完成准备。前端公式可用性 5 项通过，原包后端 19 文件、前端 118 文件及依赖锁一致。Nginx、网关和仪表盘只读检查正常。发布后须核对每个进程实际二进制与 RPC、健康接口、仪表盘、MCP、静态资源及旧标签页。按三项条件检查日历、停牌及报价，再验证 T02 只读预览、旧报告、归档保护与模拟盘状态，无用户账户试单。必要业务验证缺任一项均不可记录成功。

## 整版交付记录（retained-v2 生产交付）

[后端状态](evidence/deploy01/BE6-status.json)、[前端状态](evidence/deploy01/FE4-status.json) 均无未决尝试。两目标尚未推送，未登记 begin，无生产回执，未封存、未归档。最终需记录实际执行端、备份还原证明、落点、生产修订、逐项冒烟与回执。仅成功后清理确认属于本批的暂存文件，保留制品、备份与审计记录。


### 补充只读检查 · 01:37 前

- [窗口复核](evidence/deploy01/window.txt) 与 [盘符和任务](evidence/deploy01/jobs.txt) 显示数据盘余量 19 GiB、系统盘 28 GiB，PostgreSQL 工具为 16.16。备份须覆盖受影响的全部对象和修订，先验证隔离恢复。全库物理复制没有空间保障。当前无本批备份，不把已有其他批次的备份作为本次恢复依据。
- [日末覆盖 SQL](evidence/deploy01/index-coverage.sql) 用于补数前后比对。另按候选的相同日期范围、相同来源收盘价和摘要要求做了[只读演算](evidence/deploy01/price-rehearsal.sql)。[结果](evidence/deploy01/price-rehearsal.txt) 依次为取样 304 日、原可用 13 日、符合配对的补入候选 291 日、预计可用 304 日、原回测 242 日、预计具备完整 60 日收盘价的回测日 242 日、预计最近 59 个预热日覆盖 59 日。只证明价格输入可补足，未模拟其他依赖。现用 reconcile.py 与受验收来源文件 SHA-256 一致。未登录上游、未采集、未发布新修订。
- 发布前已存在三项失败。12 月 30 日 [日增量](evidence/deploy01/ingest.txt) 的 ETF 份额等待确认，bak_daily 为空。12 月 31 日 [市场宽度](evidence/deploy01/job-reasons.txt) 检测到快照变化，[历史采集](evidence/deploy01/history-last.txt) 的 dc_member 在 2025-06-27 返回无效代码或日期。01:36:59 历史采集已退出，查询的两把采集锁均未占用，宽度任务下次在 01:45。切换前需复读状态和锁，逐项排除对当前依赖的影响。保留原错误，不借发布清除告警或擅自补其他数据。

## 2026-12-31 · 用户对方案 01 的明确授权

> 确认本次发布和回滚方案，授权后端 6a7984ba 和前端 9109c653 合入 dev 并上线到 quantlab.wang 生产环境，按方案完成数据修订和三项上线验收，失败时按方案回滚，继续。

仅对应[原方案](evidence/production01/approved-plan.md) SHA-256 e871c323e5b2f56518601d6525837afb0deb8dc1a2a82ff1bd81c194e5784388。合入和生产分别登记，生产按实际落点及制品核对范围。

### 两仓合入完成 · 01:59 CST

第一次本地 dry-run 的 refspec 被 shell 误解析，未发起外部写入。修正后按方案分别登记 merge 并快进，两仓实际落点均等于 H。[后端回执](evidence/production01/BE6-merged.json)、[前端回执](evidence/production01/FE4-merged.json) 与[远端复读](evidence/production01/post-observed.txt)一致，实测生产仍为原修订。


### 02:10 发布前发现预热边界变化，生产未启动

1. 两仓按方案 01 的合入已完成，远端 dev 已读回 H。[后端生产检查](evidence/production01/BE6-prod-ok.json)、[前端生产检查](evidence/production01/FE4-prod-ok.json) 仅覆盖原批准的两指数 291 日、最多 582 条范围，未登记生产 begin。合入成功不等于线上生效。
2. 只读现场检查确认 [2027 上游日历](evidence/production01/calendar-source.log) 自 2026-12-31 至 2027-12-31 共 366 条，无缺日，含当日共 244 个开市日。独立来源的 [停牌日核对](evidence/production01/suspension-check.txt) 确认 14 至 16 日不交易、前收 37.35，19 日恢复交易。现有生产数据库及旧站未切换。
3. 原方案按 60 日均线加前 59 日推导，遗漏了完整策略的额外 1 期。[本机只读预览与边界测试](evidence/production01/preview-window.txt) 用冻结树 BE6-test 及 [Go 测试覆盖文件](evidence/production01/preview_test.go)，通过临时输入复用 T02 真实规则和生产交易日期，不写真实账户。执行 executionRequirements 证实 61 期、不依赖上市起点。原回测首日 2025-12-26 需向前 60 个交易日，从 2025-09-25 开始。缺首个报价时 referenceWindows 返回 REFERENCE_WARMUP_GAP。跨年预览时钟在 2026-12-31 08:00，首收盘 15:00，次开盘 2027-01-04 09:30。隔离库已停止，以上不能替代上线验收。
4. [新范围的只读演算](evidence/production01/reference-61.sql) 和 [结果](evidence/production01/window61-dates.txt) 为 305、13、292、305、242、242、60，分别表示取样日、直接可用日、配对补入候选日、预计总覆盖日、回测日、预计 61 期齐全的回测日、最新模拟盘前 60 期可用日。[双源复核](evidence/production01/paired-61.txt) 证实两个指数各 292 天均一致。这里只新增 2025-09-25 的沪深 300 和上证指数收盘版本各一条。
5. **待明确补充授权**。建议起点改为 2025-09-25，终点仍为 2026-12-11，292 日、上限 584 条。原批准的方案和范围原样保留，不能将其视为对新增两条的同意。若批准，保持两仓原制品，重读事实并核实对应生产授权范围，按新决定登记。旧验收不更改。当前只保存操作草稿，未执行生产发布程序或下载用户账户数据，未创建生产临时目录或备份，未迁移、未修订、未停服。未启用任何新 timer，无需回切。

### 2026-12-31 02:16 · 补充授权

> 确认追加 2025 年 9 月 25 日的两条指数行情记录，其他发布和回滚方案保持不变，继续上线。

基于上一条生产授权，唯一调整为增加 2025-09-25 的沪深 300、上证指数收盘各一条。起止日为 2025-09-25 到 2026-12-11，292 个交易日，最多 584 个收盘版本。两仓程序、原包、主干落点、目标、单日停牌、跨年日历及回滚条件不变。原生产检查留作历史记录，执行取最新批准范围。

### 2026-12-31 · 第 01 批失败，原站复验通过

- 批次 filter-6a7984ba-9109c653-01。[执行记录](evidence/production01/live.jsonl) 显示 02:18:38 持锁，原包及旧程序、配置和 1603 个站点文件备份核验完成。02:24:58 在停服前恢复行情备份时，隔离 PostgreSQL 创建 ql_events 失败。原因是本批恢复命令漏配生产已有的 shared_preload_libraries=monitor。未切换程序或入口，未迁移，未写计划日历、停牌、指数或用户数据。三项新版本验收均未执行。
- 02:24:59 按授权停止扩大范围，停止隔离容器并恢复调度。[主机复查](evidence/production01/recovery-readback.txt) 与 [原基线](evidence/production01/post-observed.txt) 对比，六个服务的 PID、可执行文件及原站目录身份、入口摘要未变。11 个定时器已恢复，原停牌修订仍为 5515，目标区间无新增收盘修订。旧版 [公网路由](evidence/production01/web-recovered.txt)、Nginx、健康和工作台均通过。两仓均保留 failed 并记录恢复 pass，[后端回执](evidence/production01/BE6-recovered-result.json)、[前端回执](evidence/production01/FE4-recovered-result.json) 下一步均为 plan。生产未上线，不归档。
- [断网诊断](evidence/production01/restore-diagnosis.log) 使用相同镜像及本批行情备份，补齐预加载后恢复通过。30914 个历史修订、62760 条停牌投影，5515 的 16 行及指纹一致，两指数各有 292 个源日期。02:26:14 已确认独立诊断容器消失。该诊断只验证行情备份可恢复。原脚本在迁移预演前会提前停止隔离库，辅助检查因恢复失败未触发，后续改为迁移预演结束再停库。
- 依失败保留规则，未清理本批现场。VM-0-11-ubuntu 设备 64514，/opt/quantlab/backups/filter-6a7984ba-9109c653-01 inode 1311497、/opt/quantlab/.stage-filter-6a7984ba-9109c653-01 inode 142985、/var/www/quantlab/releases/filter-6a7984ba-9109c653-01 inode 2624659，另有数据盘同批备份目录和已停止的断网演练容器。未使用其备份覆盖生产。

### 第 02 批准备 · 未启动

两仓 [后端状态](evidence/production01/BE6-status-recovered.json) 和 [前端状态](evidence/production01/FE4-status-recovered.json) 都已回到 merged / plan。按 FLOW.md「结果、恢复与归档」，失败后重试须新尝试和新授权。已请求第 02 批重试，未登记新生产授权或 begin。第 01 批的授权仅保留为历史。

拟用 filter-be-6a7984ba-02、filter-web-9109c653-02，批次 filter-6a7984ba-9109c653-02。两仓沿用已合入原包，SHA-256 复核通过。重新持锁、重新做新目录备份，旧现场保留。数据范围仍为 292 日两个指数各一条、容百科技单日及计划日历，验收与回切条件沿用已确认方案及补充范围。仅调整发布工具，隔离库预加载 monitor，明确核验启动配置，预演 0007 和 0008 后再停隔离库，生产迁移先于行情变更。历史修订按同一快照分两段取互斥集合，[只读查询计划](evidence/production01/query-review.txt) 证实命中索引。两脚本通过语法及顺序静态检查，未据此认定上线成功。若获授权，重新核对远端、线上基线、实际运行时刻、上游日历及操作窗口，重新生成两仓执行输入和范围，启动本地预览库并检查就绪，再逐仓通过生产检查。禁止沿用旧批次号或重发合入。

### 2026-12-31 · 第 02 批联合重试授权

> 确认授权第 02 批重试上线，后端 6a7984ba 和前端 9109c653 版本不变，数据修订范围、三项上线验收及回滚方案保持不变，继续。

在 quantlab.wang 使用上节两仓新操作号。范围依据[原方案](evidence/production01/approved-plan.md)、[补充两条](evidence/production02/approved-supplement.json)和[本批决定](evidence/production02/retry-decision.json)。[两仓 dev](evidence/production02/post-fetch.log) 拉取前后一致，为原 BE6 和 FE4。原制品、[权限](evidence/production02/post-permission.log)、[生产旧版](evidence/production02/post-observed.txt)和[305 个交易日](evidence/production02/window61-dates.txt)已复核。第 01 批结果保持 failed，未重新合入。

### 2026-12-31 · 第 02 批在停服前中止，原版复验通过

- 03:03:27 三把锁内复核 dev，后端 6a7984ba、前端 9109c653 与批准版本一致。[执行日志](evidence/production02/live.jsonl) 显示两仓原包核验通过，备份旧站 1603 个文件。隔离库已预加载 monitor，03:04:37 行情备份隔离恢复及异盘核验通过。生产未进入停服窗口，业务库未备份，未执行迁移、数据修订、服务或站点切换。三项生产验收均未执行。
- 03:04:40 控制器在 begin 之后误将 prepare-release 作为切换前复查。该检查会拒绝所有未决尝试，包括当前尝试。[后端复现](evidence/production02/BE6-prepare-release-diagnosis.json) 和 [前端复现](evidence/production02/FE4-prepare-release-diagnosis.json) 均返回 pending。未发出 switch。03:04:42 已停止隔离容器并恢复 11 个定时器。原站 [六项服务、进程、磁盘、旧入口、网关和数据库状态](evidence/production02/recovery-readback.txt) 及 [公网复测](evidence/production02/web-recovered.txt) 一致。账户数仍为 10，原停牌修订 5515 未变，未新增指数或计划日历数据。[后端恢复回执](evidence/production02/BE6-recovered-result.json)、[前端恢复回执](evidence/production02/FE4-recovered-result.json) 均保持 failed、recovery pass。两仓复查为 merged / plan。
- 失败现场保留在 VM-0-11-ubuntu。设备 64514 上，/opt/quantlab/backups/filter-6a7984ba-9109c653-02 inode 1311634、/opt/quantlab/.stage-filter-6a7984ba-9109c653-02 inode 146170、/var/www/quantlab/releases/filter-6a7984ba-9109c653-02 inode 2626344。保留异盘副本及已停止的隔离恢复环境。未清理失败现场或写入成功交付。
- [修正后的控制器](evidence/production02/controller-check.py) 在开始前及持锁登记前继续逐仓完整检查。登记后先复查 dev，此时只执行 release status，并逐项验证当前操作号、发布号、成员、授权范围、原意图、基线及制品摘要。在登记失败回执之前用本批真实未决状态 [复验通过](evidence/production02/controller-recheck.txt)。对两仓分别注入 11 种不匹配，全部 [拒绝通过](evidence/production02/controller-negative.txt)。未改 DevFlow 框架。第 02 批[上游日历](evidence/production02/calendar-source.log)与[独立预览](evidence/production02/preview-pre.txt)通过。随后用相同镜像在无网络、无生产卷的临时库恢复本批行情备份，用两项原包命令完成 [数据修订预演](evidence/production02/isolated-rehearsal.log)，两指数各 292 日的价格、摘要、可见性逐条通过，单日停牌改为全天，再次预览无需修订。预演修订号仅存在于临时库，03:07:20 确认诊断容器已移除。

### 第 03 批准备 · 尚未执行

已准备独立脚本和批次号 filter-6a7984ba-9109c653-03，拟用 filter-be-6a7984ba-03 和 filter-web-9109c653-03。按 FLOW.md「结果、恢复与归档」，新尝试需另获用户授权。保留前两批回执，不重复合入。获得授权后复核当前时间与基线、日历及实际窗口、服务和任务、原包及权限，重新生成两仓输入及状态查询文件，按第 03 批新授权范围执行生产检查。若已跨日，先重验受影响的日期边界和日历同步范围。三项上线验收及回切规则保持原方案及补充范围。

### 2026-12-31 · 第 03 批联合重试授权

> 确认授权第 03 批重试上线，后端 6a7984ba 和前端 9109c653 版本不变，数据修订范围、三项上线验收及回滚方案保持不变，继续。

在 quantlab.wang 使用上节两仓新操作号。范围依据[原方案](evidence/production01/approved-plan.md)、[补充两条](evidence/production03/approved-supplement.json)和[本批决定](evidence/production03/retry-decision.json)。[两仓 dev](evidence/production03/post-fetch.log) 拉取前后一致，为原 BE6 和 FE4。原制品、[权限](evidence/production03/post-permission.log)、[生产旧版](evidence/production03/post-observed.txt)和[305 个交易日](evidence/production03/window61-dates.txt)已复核。前两批结果保持 failed，未重新合入。

### 2026-12-31 · 第 03 批失败，旧程序恢复，数据部分生效

- 上海时间 03:15:43 取得三把发布锁，两仓 dev、生产旧程序、切换前状态与原制品分别复核。03:16:52 行情库备份隔离恢复通过。切换前分别复核 [后端登记](evidence/production03/BE6-preswitch-query.json) 和 [前端登记](evidence/production03/FE4-preswitch-query.json)。03:17:04 进入停写，03:18:31 策略、公式、MCP、回测四库全部隔离恢复完成。[第 03 批执行记录](evidence/production03/live.jsonl) 记录了每库摘要、时间与结果。
- 03:18:35 迁移 0007、0008 已在隔离及生产库复核。03:18:48 日历单次与重复同步验证通过。03:18:57 两指数核验通过，容百科技由 5515 发布新修订 31499。原修订可追溯，同批另外 15 行保持原样。随后 remote.py 第 258 行对相邻停牌日的校验中止。未安装新应用、未切换前端、未启用新定时器、未生成三日停牌核验证据。两仓均未交付，不能归档。
- 03:19:06 按授权恢复旧版服务与 11 个定时器，保留扩列和新修订。[主机复读](evidence/production03/recovery-readback.txt) 对照[原站](evidence/production03/post-observed.txt)，六个进程已重启，二进制与原版逐一相符，入口 SHA-256、原站目录身份未变，Nginx、健康、监控与 [公网路由](evidence/production03/web-recovered.txt) 通过。维护前后账户数、账户版本总和、订单、成交、快照、回测数均为 10、24、56、38、10、372。无新建真实账户。后端 [失败及恢复](evidence/production03/BE6-recovered-result.json)、前端 [失败及恢复](evidence/production03/FE4-recovered-result.json) 都为 failed 且 recovery pass。两仓状态已回到 merged / plan。
- 保留 VM-0-11-ubuntu 第 03 批现场。设备 64514。备份 /opt/quantlab/backups/filter-6a7984ba-9109c653-03 inode 1335600，backup-sha.json SHA-256 bf92690f1d3eb1be4257b77662d2520ce3a5c6b7a72c2f9c75934630b872d9dc。另有数据盘副本、已停止的演练容器、/opt/quantlab/.stage-filter-6a7984ba-9109c653-03 inode 146172 和未生效的 /var/www/quantlab/releases/filter-6a7984ba-9109c653-03 inode 2628027。未覆盖生产库，未删除失败现场。

#### 三项上线验收的实际进度

| 条件 | 已验证 | 尚缺 |
|---|---|---|
| 跨年日历 | 2026-12-31 至 2027-12-31 共 366 日、244 个开市日，重复同步保持版本。[原包同源隔离预览](evidence/production03/preview-live.txt) 使用生产同步返回的交易日，首收盘 12 月 31 日 15:00、次开盘 1 月 4 日 09:30 | 每日 06:20 任务未启用，需验证下一次触发 |
| 指数报价 | 上证指数与沪深 300 各 292 条含 2025-09-25，收盘价、摘要、日末可见性逐条一致。305 个日期均有报价，原回测 242 日的 61 期窗口和模拟盘前 60 日齐全。缺首个报价的负例仍报 REFERENCE_WARMUP_GAP | 应用未切换，未做新版线上用户路径验收 |
| 单日停牌 | 688005.SH 在 2026-01-16 的投影和修订 31499 为全天。1 月 13 日收盘 37.35，19 日有成交且收盘 33.18 | 14、15、16 日均缺核验证据，250 根有效 K 线场景未通过 |

#### 03:23 诊断及第 04 批建议，未执行

[只读复核](evidence/production03/halt-readback.txt) 和 [分类追踪](evidence/production03/halt-trace.txt) 确认 1 月 15 日同一源修订 5514 同时有 R、S，通用校验器按歧义返回 CONFLICT。此前的写入预演覆盖了修订命令，未覆盖这一相邻日校验。第 03 批原方案只允许写入 16 日的证据。1 月 15 日的 [公司公告 2026-004](https://paper.cnstock.com/html/2026-01/15/content_2170059.htm) 和 [公司公告 2026-005](https://star.sse.com.cn/disclosure/listedinfo/announcement/c/new/2026-01-16/688005_20260116_ZIG4.pdf) 证实 14 至 16 日连续停牌。三天均无本地成交，独立行情显示均未交易、收盘延续 37.35。

[日历核查](evidence/production03/calendar-history-check.txt) 通过。2025-12-11 至 2026-12-25 涵盖 253 个开市日及 250 根日线，三个缺口均没有 HALT_MATCH。早先仅按停牌投影计数会误判。原测试样本预置了 14、15 日核验证据。[本次隔离对照](evidence/production03/coverage-rehearsal.log) 采用 BE6 原代码、生产日期、同样的双事件分布及合成价格。仅加入 16 日仍缺两天，再加入 14 日还缺 15 日，三日齐全后 ready=true，撤销目标修订后又拒绝通过。最初仅导入开市日的对照样本缺少日历证明，补全闭市日后重跑。未将演练记作生产验收。

[候选证据预览](evidence/production03/evidence-preview.log) 使用只读事务，按 5513、5514、31499 验证三日来源。建议在原目标上追加 14、15 日两条衍生证据，15 日保留原始两事件、冲突结论和两份公告依据，只对这一次已核实的连续停牌作明确处理，不改原始行情和通用规则。尚未取得新增范围和新批次授权。按 FLOW.md 重新规划，不能复用旧尝试。新批需重读包含兼容迁移、31499、指数和日历的实际基线，备份已有修订及受影响对象，按既有版本校验并跳过已完成写入，不能原样重跑第 03 批。只在授权后追加所需证据并验证覆盖、估值、不可成交及复牌。仍须执行新版程序和页面切换、日历定时器、worker 恢复与外部验证。原包、失败处置和验收标准保持不变。

### 2026-12-31 · 第 04 批联合重试授权

> 第 03 批已回滚到旧版程序。实测只补 1 月 16 日仍会缺 14、15 日两条停牌证据，公司公告和行情确认三天均未交易。是否授权第 04 批在 quantlab.wang 使用原前后端版本，追加生成容百科技 2026 年 1 月 14、15 日两条停牌核验证据，与原定 16 日一并验收？15 日保留停复牌两条原始记录并附公告依据，已提交日历、指数和停牌修订不重复写。项目 FLOW.md 要求失败重试新授权，新增两天也超出原单日范围。

> 授权第 04 批，按上述范围补齐三日证据并上线，沿用原验收及回滚方案

在 quantlab.wang 使用 filter-be-6a7984ba-04 和 filter-web-9109c653-04，备份和发布批次 filter-6a7984ba-9109c653-04。仅补充 AC-10 的三日衍生证据，保留 15 日源事件、冲突和公告，不变更业务规则、前后端、契约或历史源修订。原计划的程序、worker 和定时器切换及失败处置保持不变。新基线含第 03 批保留数据，复核后跳过已有写入。备份新增覆盖 5513、5514、31499、日历、收盘版本及审计。范围依据[原方案](evidence/production01/approved-plan.md)、[补充两条](evidence/production04/approved-supplement.json)和[本批决定](evidence/production04/retry-decision.json)。[两仓 dev](evidence/production04/post-fetch.log) 拉取前后一致，为原 BE6 和 FE4。原制品、[权限](evidence/production04/post-permission.log)、[生产旧版](evidence/production04/post-observed.txt)和[305 个交易日](evidence/production04/window61-dates.txt)已复核。前三批结果保持 failed，未重新合入。

## 2026-12-31 上海时间 · 第 04 批联合发布成功

[生产回执](evidence/production04/deployed.json) 03:36:29 生成，03:36:31 完成两仓记账。目标 https://quantlab.wang ，批次 filter-6a7984ba-9109c653-04。前三批的失败和恢复记录均保留。

| 目标 | 实际交付与操作 | 证据 |
|---|---|---|
| 后端 | 6a7984bae9a56a0b7970b8e7a9040eac5a837ff4 · filter-be-6a7984ba-04 | [BE6 结果](evidence/production04/BE6-recorded.json) |
| 前端 | 9109c653d279317d33b3bbbf22878471ad173993 · filter-web-9109c653-04 | [FE4 结果](evidence/production04/FE4-recorded.json) |

[发布过程](evidence/production04/live.jsonl) 从 03:28:54 持锁开始。等待 03:30 市场宽度任务退出。行情库先通过隔离恢复，03:33:51 进入停写，四个业务库于 03:35:15 前完成独立恢复核验。保留第 03 批已完成的 0007、0008 迁移、停牌源修订和日历、指数版本，未重复发布。03:35:38 后端健康，03:35:41 原子切换 Web，03:35:53 worker 及原任务已恢复。第 04 批未触发回切。不得让旧 worker 处理新口径任务。

### 三项上线验收通过

1. **跨年日历**。逐日覆盖 2026-12-31 至 2027-12-31 共 366 天，244 个开市日。版本仍均为 1，首末获取时间与第 03 批一致。[T02 隔离预览](evidence/production04/preview-live.txt) 使用生产日历和已验收代码，在 12 月 31 日早间时点验证首次收盘为 15:00，下一开盘为 2027-01-04 09:30。每日 06:20 上海时间定时器已启用，实测首次计划为当日 06:20。签收时该次调度尚未到点。
2. **指数**。上证指数和沪深 300 各 292 日，共 584 个日末版本，含 2025-09-25 两条。价格、摘要及日末可见时间逐条验证。原回测及预热取样 305 日均有报价，原区间 242 个交易日均满足 61 期，模拟盘前 60 日齐全。移除首日输入的负例仍按预期拒绝。未修改其他暂缓函数。
3. **容百科技 250 日窗口**。先经[断网恢复演练](evidence/production04/drill.log)，按新增授权只追加 2026-01-14、15、16 三条衍生证据，编号 169913、169914、169915，分别引用 5513、5514、31499。1 月 15 日原始 S 和 R 两条记录、冲突结果和两份公告依据全部保留。详见[公司 004 号公告](https://paper.cnstock.com/html/2026-01/15/content_2170059.htm)与[公司 005 号公告](https://star.sse.com.cn/disclosure/listedinfo/announcement/c/new/2026-01-16/688005_20260116_ZIG4.pdf)。三日不交易，估值前收 37.35，19 日恢复成交并收于 33.18。实际 253 个开市日有 250 根日线和 3 个核实的停牌日，缺口 0。[真实行情抽样复验](evidence/production04/coverage-actual.log) 在本地临时库用 BE6 直接运行覆盖检查，ready=true、missing=0。仅在该隔离库撤销 31499 的负例正确识别缺口。未对真实账户执行新建、删除或交易。

[运行复核](evidence/production04/post-check.txt) 确认六个服务内存与磁盘摘要一致，strategy、backtest 和 worker 开关已启用，11 个原定时器均已恢复，健康及工作台正常。账户和任务等六项计数仍为 10、24、56、38、10、372。未见活动告警。[公网复查](evidence/production04/web-checked.txt) 和[浏览器测试](evidence/production04/tab-smoke.log) 覆盖访客登录跳转、竞技场、深链、刷新和 83 次 JS/CSS 响应。旧标签页切换时未产生新分包请求，另核对[旧站 1582 个资源](evidence/production04/old-assets.txt)和[公网旧入口 JS](evidence/production04/old-entry.sha256)。未替用户登录或启动实际跟踪。

### 清理与归档交接

- [清理记录](evidence/production04/cleanup.log)。核实三把锁、实际回执、摘要、设备和引用后，删除第 04 批 /opt/quantlab/.stage-filter-6a7984ba-9109c653-04（64514/134990）及其上传和解包副本，临时链接、worker 暂停配置均已消失。系统盘可用 21562847232 → 21940580352 字节，异盘 20197167104 → 20197167104 字节。清理前后 current 仍指向本批目录 64514/2629720，入口和健康不变。无额外本地部署副本。[本地预览库](evidence/production04/local-maintenance.log)已停止，所在盘可用 24427212800 → 24426901504 字节。
- 保留正式资源、旧版本、受限备份 /opt/quantlab/backups/filter-6a7984ba-9109c653-04（64514/1337264）、/srv/quantlab-data 下的行情备份、已停止的恢复演练实例及数据卷、验收制品、Git 工作树和前三批失败现场。备份清单摘要 d65daa6c58dc31be5158147cc3ee14abaabf74fc5a3cc9f5c46b0ce1f13b7397。生产回执 SHA-256 d26d822be4c01bbe7422367ac280933e57d4bda42f53c333e7c06e58d704c792。
- [两仓远端验证](evidence/production04/post-publish-fetch.log) 已确认 dev 包含各自交付提交，跳过重复推送。后续逐仓封存，在规格主仓归档两项正式规格，从最新 dev 的独立工作树推送本次归档，复读成功后仅释放本变更的工作区登记。分页性能仍按用户决定单独优化。P2 不在本次范围。
