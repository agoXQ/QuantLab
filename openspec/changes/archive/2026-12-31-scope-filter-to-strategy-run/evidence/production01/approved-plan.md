# 策略回测与模拟盘 · 联合发布方案 01

**2026-12-31 上海时间，Deploy 准备完成，待合入与生产授权。** 用户已验收两个候选。未向远端推送，未上传或切换，未改生产配置、行情或用户账户。首次现场检查时行情历史和宽度任务均在执行。下面的操作为计划，备份和恢复验证尚未执行。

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
