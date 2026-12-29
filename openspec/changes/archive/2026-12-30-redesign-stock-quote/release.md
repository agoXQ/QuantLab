# 个股行情第四代发布记录

## 版本与目标环境

**2026-12-30 01:33:10 北京时间，第 03 批已上线并验证通过，未回滚。** 第 01、02 批均因原版工作台 504 在切换前停止，记录按时间保留。

发布站点为 [quantlab.wang 个股页](https://quantlab.wang/markets/600693)，既有 VM-0-11-ubuntu，Linux x86_64，SSH 22。依据[站点交付](../archive/2026-12-29-show-market-overview-date/release.md)、[资金排行交付](../archive/2026-12-29-paginate-fund-rankings/release.md)和本次经已知主机密钥校验的 SSH 与 HTTPS 读数交叉确认。限定 Market、Gateway 和 Web。无数据迁移、回补、配置、账户、数据源或定时器变更，不重启其他服务。

| 仓库 | 最新 origin/dev 与实测等价源码 | 候选 | 测试 / 构建 |
| --- | --- | --- | --- |
| QuantLab | f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1 | 41287977803a758fad1d9b28837e0d93ef4be2c6 | 7 / 8 |
| QuantLab-FE | 558b8443d1810e6655c8e32cad8d31e96229b074 | bef2999a20b5646ee35e5cf50785052e6db23e89 | 11 / 12 |

### 基线与窗口

- [第三代发布及停止记录](release-v3.md)及[原交付记录](evidence/r3/accepted-gates.json)。22:00 读到[并行日期修正](../archive/2026-12-29-unify-market-dashboard-dates/release.md)于 21:47 完成。旧包基线检查和 prepare-release 全部退出 3，未进入 production。第四代从最新 dev 逐条迁入第三代个股补丁。前后端各 37 个文件补丁与上轮完全一致，已验证并行变更的五个文件无差异。见[逐笔来源](coding.md)及[本次测试](test-report.md)。
- 本轮拉取前后，dev 分别与上表一致。导出前和再准备时两仓各运行一次 check-baseline.sh，均退出 0。见[基线及准入证据](evidence/r4/prepare-checks.json)。两仓 prepare-release 均退出 3，仅缺第四代验收。报告 SHA-256 为 0ffacffe896b7a11727edadb628a91d4893f3d6ca4e1f2ccc2be81ca6ba5cccf。
- [22:04 只读检查](evidence/r4/earlier-observations.txt)及[22:06 复核](evidence/r4/observations.txt)。Market 的进程与磁盘 SHA-256 均为 e8d6f37b8afe4b6b10a1bb2ee5d254a82be74b5efe71dcf712b1e6f930304a2e，Gateway 均为 352ea11e40641f0d60c9b36f413580dad032e2ce5effd48769c8273b2fdf0858。日期交付 deployed.json 摘要 ed3bd835ee303aedca2f043b4aeccc3d2f872a5b318a9f81ba76ac128a7b2704 与归档回执一致。2afd82e 至 f0a2f09 排除 OpenSpec 后无差异。Web 为 /var/www/quantlab/releases/market-dates-2afd82e-558b844-03，1257 项，无符号链接，清单 c655814c37c1289c4b25e4ab65c58fad512741d7ce84e21f4ff9a6f7e7a56a57。磁盘和公网首页 d283f7d729405d63863a141e80245f3c6efedb7a58f9d2c378644076c0ce7b94。
- 22:06 生产可用空间 8,599,740,416 字节，Market、Gateway、Nginx 活跃，公网和直连健康均正常。22:04 工作台统计首次 504 后两次 200，22:06 再验三次 200，字段有效，耗时 356、254、318 ms。属于切换前已存在的波动，执行前须连续验证。任何异常停止，不沿用其他任务的 504 例外。上次观测没有行情和图表任务运行。回补、行情历史、图表 daily/history/repair 已有 failed，均未更改。下一市场宽度定时 22:15。执行前重新确认任务、重试及剩余窗口，不中断业务进程。
- 只读核对旧批次备份元数据，含程序、配置、单元、旧链接、清单和回执。只看到了部分数据库转储的元数据，尚不能确认行情库恢复验证记录。历史备份不能代替本批新备份。未取锁，不对备份有效性或窗口可用性预先放行。

### 精确制品

拟定批次 stock-quote-4128797-bef2999-01，guard 为 mutex。双仓分别独立导出测试和构建。见[校验结果](evidence/r4/packages/results.json)。

| 目标 | 原包路径 | SHA-256 |
| --- | --- | --- |
| Market、Gateway | `/private/tmp/qlq-redesign-be-4128797780-build-01/dist/quote-services-linux-amd64.tar.gz` | 32b53c75f6ac8304db896ae10eab1c9e278db82c8f8ab29b40f113087502f874 |
| Web | `/private/tmp/qlq-redesign-fe-bef2999a20-build-01/quote-web.tar.gz` | 2c322d9e0321da2c683f33098ef7163abe2ecfe836977aadacbdbe1ae7ad90d9 |

Go 1.25.0，Linux amd64，CGO 关闭。Market 为 a4cac640d7201b4ead58e4eea2ed1e62094a670fcfd6283640b2d6ff7cf0794d，Gateway 为 368a85af7e6a5d85406121559cf4f5a2df3f66a2ca623f5284d8efd609cb3225。Gateway 与第三代候选程序一致，Market 和 Web 保留了新日期逻辑。Web 使用 VITE_MARKET_BREADTH=true，新站 114 项，清单 f2920db00d45af16a08f6510e8940c43d3f42f685d2d9f8069274d25c6e84ce4，新首页 b0064f1cf351d0b1fb350b4bb699c75f370e46c11ea18ed1c5621bd2a5f236fe。补齐 1215 项旧资产后预计 1329 项，清单 6ce8e9da2b491f81b4ca470b344557971f4a18fbe9d7eed8ce3c42bc20e70c73。仅 index.html 同名内容替换。已按上线后的实际资金日规则验证旧标签、刷新和回切。

Mac 本地设备 16777234。后端测试 /private/tmp/qlq-redesign-be-4128797780-test-01 inode 37547626，构建目录 inode 37554325。前端测试 /private/tmp/qlq-redesign-fe-bef2999a20-test-01 inode 37546598，构建目录 inode 37547109。/private/tmp/qlq-r4-package-check 验包资料 inode 37631426、/private/tmp/qlq-r4-live 联调目录 inode 37624394、/private/tmp/qlq-r4-chart 大库回归目录 inode 37621645、/private/tmp/qlq-r4-training 训练验证目录 inode 37626979、/private/tmp/qlq-shots-bef2999 截图目录 inode 37619072。已停止专用 RPC 和数据库并清理连接文件。未创建生产暂存或本批备份。

## 发布步骤及回滚条件

以下为已确认方案。全量脚本会重建站点并改基础设施，行情专项涉及社区和定时器，单独同步 Web 也会重建。沿用资金排行的精确制品交付范围，避免扩大变更。

1. 取得本版验收并通过 prepare-release，生产前另核实目标、两个版本、执行窗口和回切授权，绑定唯一批次号及 mutex。重新拉取两仓 dev，检查历史连续及候选包含关系。避开同步、宽度、回补、历史与图表任务，评估回测负载。单实例重启可能短时中断行情与网关，选择低流量窗口，不主动停止业务任务。
2. 依次持有 /run/quantlab-install.lock 和 /run/quantlab-release.lock 至验证或回切完成。锁内首次写入前重跑两仓基线脚本，重读目标、服务进程、回执、网页清单、配置、磁盘及 Nginx 校验。以实测基线分别检查 prepare-release 和 production。任一非零或发现第三方版本即止。复核系统单元、RPC 端口、错误率、延迟和任务基线。
3. 创建专用受限备份，校验旧二进制与权限、配置与单元、旧链接、完整站点副本及恢复路径。核实数据库备份时点、可用性和恢复验证记录。本次不变更数据库，不执行数据恢复。历史回执不能替代本批备份。实际回切材料待授权后制作和核验。
4. 仅上传上述原包，唯一目录记录身份，核对包及文件摘要。先原子替换 Market，单独重启并检查进程、8082 和旧 RPC 兼容性。随后替换 Gateway，核验健康与新旧路由。最后创建 Web 版本，补齐旧分包，确认 current 未变再原子切换一次。
5. 验证直连与公网健康内容、JS/CSS MIME 和摘要、旧标签、个股深链刷新、相邻股跨页、指标、周期与复权，复核训练页、8 个看板的独立交易日、宽度及资金榜。按可用权限与额度验证分钟数据，未经授权不发计费及业务写请求。监测服务日志、工作台统计与告警。本次不继承并行变更对 504 的任何例外。
6. 关键项异常立即停止扩大。获回退授权且当前状态仍属本批时，按 Web、Gateway、Market 逆序仅恢复已切项并复验。断联先只读查明结果。第三方版本、备份不符或恢复失败时停止，禁止重试覆盖或擅自恢复数据库。
7. 只有生产验证成功才登记回执，核实临时目录身份及引用，逐仓封存、推送核验与归档。

## 授权记录

- 第三代用户对 cc63a9f 和 178f07f 的原始验收、生产授权及停止原因见[上一批记录](release-v3.md)和[交接历史](review.md)。旧决定不适用于新提交和制品。
- 第四代验收及对应生产授权原文见下文。

## 执行结果与冒烟验证

授权前状态为本机测试、构建、验包、切换演练及只读线上复核完成。授权后的实际结果见下文。


### 第四代验收及生产授权

2026-12-29 用户原文「ok，新版验收通过，授权后端 4128797、前端 bef2999 发布到生产环境，避开并行任务，核实基线和备份后上线，出现异常按方案回滚」。对应 41287977803a758fad1d9b28837e0d93ef4be2c6 与 bef2999a20b5646ee35e5cf50785052e6db23e89，批次 stock-quote-4128797-bef2999-01，quantlab.wang 生产环境。仅限上述两个已验收原包、Market、Gateway、Web 和本批异常逆序回切。原测试报告及包摘要一致，通过实测重新核实范围。两仓 dev 在 22:20 拉取前后分别为 f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1 和 558b8443d1810e6655c8e32cad8d31e96229b074，两仓基线脚本均通过，程序与站点对应日期发布回执。[执行前检查](evidence/r4/production-before.txt)。避开其他发布、行情任务及其窗口，持锁核对基线及可回切备份再切换。

### 第四代第 01 批 · 预检停止，未上线

2026-12-29，以下均为北京时间。首次写入前即停止，未上传、切换、重启、回滚或更改线上数据、任务和配置。未执行新版生产冒烟。无生产成功回执，也未推送或归档。

1. [两仓准入](evidence/r4/production-01/checks.json)通过。[旧版检查及后续观察](evidence/r4/production-01/observations.txt)显示 22:30 宽度任务退出，下一次为 22:45。无行情或图表任务在执行。两项后台回测仍运行，一项排队，未干预。行情库缺失概览、启动锁及等待均为 0。22:32:45 工作台统计返回 504，之后连续六次 200。
2. [备份核验](evidence/r4/production-01/historical-backup.txt)复算 2026-12-20 22:29:02 的 market.dump，3,823,262,635 字节，SHA-256 a36d5f252a62c67058e454e1b827aecc8a592cc73c2df0ab1994dfd43aff3639 与[隔离还原记录](../archive/2026-12-20-release-integrated-replay/release.md)一致，pg_restore 目录可读，market_ingest 有 20 个表数据项。此为历史恢复点，本轮未执行库恢复。[原包本地演练](evidence/r4/production-01/offline.txt)模拟 Market、Gateway、浏览器和工作台失败以及成功路径，五项通过。本批尚未进入生产备份阶段。
3. [锁内记录](evidence/r4/production-01/precheck.txt)显示 22:33:50 取得两把锁，重读线上旧进程、RPC、网页和日期发布回执。锁前、锁内两仓脚本及两阶段检查均退出 0。QuantLab 旧、新 dev 都为 f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1，QuantLab-FE 旧、新 dev 都为 558b8443d1810e6655c8e32cad8d31e96229b074。22:34:03 首次写入前的 /api/v1/dashboard/metrics 返回 504，耗时 2.561 秒。控制程序退出 1 并释放锁。[两仓尝试记录](evidence/r4/production-01/attempt.json)引用原始日志。
4. 22:34:26 和 22:37:20 重新核实旧进程 Market 2031527、Gateway 1894149、磁盘程序、网页链接及完整清单与上文一致，健康及既有 RPC 正常。不存在第 01 批备份、新站点、暂存程序或临时链接，无需回滚。22:34:49 原版再次出现 504，随后截至 22:36:38 连续 16 次统计请求返回 200。原版网关在 22:32:45、22:34:03 和 22:34:49 均记录该接口 504。该接口依次请求回测与用户服务，回测日志另有超时，无法仅据时间确认根因。没有采用 504 例外。
5. [数据覆盖检查](evidence/r4/production-01/coverage.txt)中多次大范围只读查询超过自设 4 秒时限，分段核查后，600693 截至 12 月 27 日的五年原价窗口 1230 条，603092 自上市起 277 条日线和因子齐备。缓存已热时整段复读约 30、11 毫秒，不能据此保证冷读速度。12 月 28、29 日及 2022 年 12 月 15 日缺全市场因子，600693 最近 61 条日线只有 59 条有效因子。实际生产冒烟应分别验证 AC-3.5 的缺因子提示、保留原图与改选不复权，以及截至 12 月 27 日的真实日、周、月复权。五日分时先验证交易日历，不调用未经授权的计费接口。本轮未修改任何行情数据。

### 第四代第 02 批 · 授权前检查

自动审批拒绝再次启动发布程序，理由为第 01 批工作台 504 触发停止，原授权不涵盖失败后的重试。未执行第二次切换。按 FLOW.md 保留第 01 批完整记录，新批次 stock-quote-4128797-bef2999-02 仅作为计划。两仓[再拉取及基线检查](evidence/r4/production-01/refetch.txt)仍为上表原值，未修改代码、制品、验收范围与异常回切条件。目标为 quantlab.wang 的 Market、Gateway、Web。再次执行前须另获第 02 批授权，重新检查两仓远端与实测基线、并行任务、连续健康、双锁、备份和窗口余量。出现 504 或其他关键异常即停止，如有切换则仅逆序恢复已切项目。

22:38 对两个绑定工作树的[第 02 批流程检查](evidence/r4/planned-02-checks.json)中，prepare-release 均通过，production 均以 3 停止，仅缺第 02 批生产授权。检查只在本机读取文件，未运行新一批发布程序。

### 第四代第 02 批独立授权

2026-12-29 用户原文「ok，授权第 02 批重试，后端 4128797、前端 bef2999 发布到生产环境，避开并行任务，重新核实基线、健康状态和备份后上线，出现异常按原方案回滚」。仅第 02 批 stock-quote-4128797-bef2999-02，目标为 quantlab.wang 生产环境的 Market、Gateway 与 Web。原验收报告与原包不变，后端 41287977803a758fad1d9b28837e0d93ef4be2c6，前端 bef2999a20b5646ee35e5cf50785052e6db23e89。本轮两仓远端、实测基线及 22:50 旧进程与原站点均未变，准备检查通过。仍须在双锁内重验，异常按原方案停止及回切。第 01 批失败记录保留。

### 第四代第 02 批 · 已暂存，切换前停止

**结果为未上线。** 2026-12-29 北京时间，22:53:39 原版工作台统计返回 504。按原方案停止，未替换运行文件、重启服务或切换站点。无已切项目，无需回切。没有执行新版生产冒烟、推送、封存或归档。仅产生本批备份、暂存和停止标记，无成功回执。

1. [发布前复核](evidence/r4/production-02/baseline.txt)及[两仓检查](evidence/r4/production-02/checks.json)。两仓原包、测试报告和候选未变。QuantLab 旧、新 dev 均为 f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1，QuantLab-FE 均为 558b8443d1810e6655c8e32cad8d31e96229b074。22:50 的 Market、Gateway、旧站及前次回执与上文一致。工作台四次 200。22:45 宽度任务已退出，下次在 23:00，外部因子任务在 23:01 后。无运行中的行情、图表任务或占用启动锁的事务。回测仍有两个活动工作进程，未暂停、重启或改动。行情日线到 12 月 29 日，复权因子到 25 日，本次未补采或改写。12 月 20 日行情库转储再次校验一致，目录可读，未做新的数据库转储或恢复。
2. [控制脚本摘要](evidence/r4/production-02/controller.sha256)和[本机故障演练](evidence/r4/production-02/offline.txt)保留。两仓切换前均使用原始包，演练五种路径通过。旧版浏览器标签[预载成功](evidence/r4/production-02/old-tab.txt)。[执行记录](evidence/r4/production-02/deploy.txt)显示 22:52:53 取得安装和发布两把锁。锁前、锁内写入前、激活前三轮基线脚本返回 0，双仓 prepare-release 和 production 检查均通过。锁内原版工作台三次返回 200，分别耗时 335、310 和 344 毫秒。
3. 22:53:14 完成本批备份，路径 /opt/quantlab/backups/stock-quote-4128797-bef2999-02，权限 0700，设备与 inode 为 64514 / 1310811。旧程序、配置、单元及覆盖文件、链接、整站副本完成核验，并记录任务和计时器。22:53:27 至 29 通过标准输入传送两原包，校验摘要及暂存文件。新站 114 项补入 1215 项旧资源共 1329 项，清单 6ce8e9da2b491f81b4ca470b344557971f4a18fbe9d7eed8ce3c42bc20e70c73。暂存身份见[现场复核](evidence/r4/production-02/verification.txt)。本机 /private/tmp/qlq-p4-control-02 为设备 16777234、inode 37918774。按失败交接保留现场，不清理、不复用此次暂存。可用空间从 8,599,236,608 字节到 8,218,193,920 字节。
4. 22:53:35 至 36 再次验证原进程、历史覆盖、配置和备份，22:53:39 最后一次切换前检查 /api/v1/dashboard/metrics 返回 HTTP 504，耗时 2.984 秒。控制程序写入 stopped.txt 后退出 1，释放双锁，详见[两仓停止记录](evidence/r4/production-02/attempt.json)。没有 deployed.json、verified.txt 或 restored.txt。22:53:50 与 22:54:03 核实 Market 2031527、Gateway 1894149 启动时间及程序摘要未变，current 仍为 /var/www/quantlab/releases/market-dates-2afd82e-558b844-03，清单与基线相同。工作台后续三次 200。22:54:59 公网 /markets/600693 入口摘要仍为 d283f7d729405d63863a141e80245f3c6efedb7a58f9d2c378644076c0ce7b94，/healthz 返回 ok。
5. [只读诊断](evidence/r4/production-02/dashboard.txt)显示 22:32:45、22:34:03、22:34:49、22:53:39 四次 504 均与回测 GetDashboardMetrics 超过 2 秒的慢调用同秒，最新一次为 2498.1 毫秒。该接口先读回测再读用户数据，无行情依赖。本批没有改动回测服务或工作台统计处理器。22:54:32 单独检查同一统计 SQL 的执行耗时为 0.823 毫秒。10 秒采样期间回测服务内存高水位事件增加 962 次，主缺页增加 17,051 次，存在明显内存及 I/O 压力。尚不能断定根因，未修改阈值或配置。建议待回测负载下降后重新评估。若再发布，须单独授权新批次，重核远端和实际基线、任务、健康、制品及回切备份，不复用本次生产授权。

### 第四代第 03 批 · 2026-12-30 独立授权

用户原文「ok，授权第 03 批重试，等回测负载下降后，后端 4128797、前端 bef2999 发布到生产环境，避开并行任务，重新核实基线、健康状态和备份后上线，出现异常按原方案回滚」。目标 stock-quote-4128797-bef2999-03，quantlab.wang 的 Market、Gateway 与 Web，仅两个原包和本批异常回切。第 02 批结果保留在 isolation.json 及[尝试记录](evidence/r4/production-02/attempt.json)。01:27 第一次复核时原基线未变，回测任务、待派发、活动工作进程均为零，工作台连续三次约 4 毫秒返回 200。并行公式发布处于准备阶段，涉及相同服务。须以执行端互斥、实测基线、制品和健康检查为准，严禁覆盖并行版本。

### 第 03 批 · 生产验证通过

2026-12-30 北京时间 01:33:10，[个股行情](https://quantlab.wang/markets/600693)发布完成。后端 41287977803a758fad1d9b28837e0d93ef4be2c6、前端 bef2999a20b5646ee35e5cf50785052e6db23e89 使用上表两份验收原包，未重建、未回滚。[生产回执](evidence/r4/production-03/receipt.json)位于 /opt/quantlab/backups/stock-quote-4128797-bef2999-03/deployed.json，SHA-256 5861966367ced62af2af355ed841315564905082c70959179fe450b5f33cbf20。两次独立回读一致。[两仓交付明细](evidence/r4/production-03/attempt.json)。

1. [发布前核查](evidence/r4/production-03/before.txt)。回测任务、待派发、活动工作进程均为 0，60 秒内存与 I/O 等待降至 0。工作台三次 200，各 4 毫秒。12 月 20 日行情库转储重新验算与此前隔离还原记录一致，pg_restore 目录可读。未变更表结构、恢复数据库或补采数据。双仓[流程检查](evidence/r4/production-03/checks.json)及[本机故障演练](evidence/r4/production-03/offline.txt)通过。
2. [窗口及解锁后复核](evidence/r4/production-03/verified.txt)。01:30 宽度任务退出，下一次 01:45。无行情、图表、外部同步或其他发布占用。01:30:41 至 01:33:10 同时持有 install、release 两把锁。锁前、锁内写入前、切换前三轮两仓基线脚本、prepare-release 和 production 均通过。后端旧、新 dev 均为 f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1，前端均为 558b8443d1810e6655c8e32cad8d31e96229b074。全程观测到的回测在途为 0。未停用调度，未操作并行发布。
3. [执行记录](evidence/r4/production-03/deploy.txt)。01:30:58 完成第 03 批专用备份，目录 /opt/quantlab/backups/stock-quote-4128797-bef2999-03，权限 0700，设备 64514、inode 1313732。核对旧程序、配置、服务单元和覆盖文件、原链接、全站副本和清单，保存任务和定时器。原包通过内存传输，程序、站点与合并清单逐项校验。01:31:25 Market 2321875 就绪，重启至检查通过 2.34 秒，原网关 RPC 兼容。01:31:26 Gateway 2322087 就绪，0.17 秒。01:31:31 原子切换 current 到 /var/www/quantlab/releases/stock-quote-4128797-bef2999-03，1329 个文件，保留 1215 个旧分包，清单 6ce8e9da2b491f81b4ca470b344557971f4a18fbe9d7eed8ce3c42bc20e70c73。无启动错误、自动重启或 504，结束前工作台三次 200，耗时 4、5、4 毫秒。
4. [个股验证](evidence/r4/production-03/stock.txt)覆盖[桌面](evidence/r4/production-03/stock/1366-stock.png)和[手机](evidence/r4/production-03/stock/390-stock.png)。核对每端 10 项资产、业务入口、均线参数取消及应用、股票往返。真实名单 12 行分页验证 002345 → 000560 → 002345，对应第 12、13、12 项。603092 截至 12 月 27 日的日周月 K 三种口径、看板收盘与接口一致。600693 的 60 根原价月 K 正常。最新日线为 12 月 29 日，因子仅到 25 日，复权查询返回约定的 422 FACTOR_UNAVAILABLE，确认[提示](evidence/r4/production-03/stock/390-gap.png)、原图保留和恢复不复权。12 月 23、24、25、28、29 日五日交易日历通过。未在生产发起计费分钟请求、投票或账户写入，分钟绘制及交互见本轮测试报告。
5. [浏览器回归](evidence/r4/production-03/browser.txt)核验旧标签懒加载、刷新、深链、日期切换、资金翻页及第 13 名返回，1366 和 360 宽度浏览器无错误或警告。八个看板日期为 12 月 29 日，宽度子项仍为 24 日。训练、回测、策略、访客跳转、公开赛及 HTTPS 首页与资产摘要通过。解锁后进程、旧站和备份、健康与回执再次核验，工作台三次 200。
6. [清理核验](evidence/r4/production-03/cleanup.txt)。远端临时程序和链接经原子替换后已不存在，无上传副本。生产可用字节由 8,443,691,008 到 8,249,376,768。MacBook-Air.local 的 /private/tmp/qlq-p4-control-03 设备 16777234、inode 38113867。第一次检查未识别本进程持锁描述符，未执行删除。核准进程与描述符并逐项核对 32 份文件、容器挂载与服务引用后，仅移除上述已存证的临时目录。可用字节由 11,329,953,792 到 11,332,087,808。01:34:50 复核当前版本与备份未变、健康正常。保留原制品、隔离工作树、生产版本、备份、前两批排障材料和流程证据。

### 封存及远端同步计划

[上线后再拉取](evidence/r4/production-03/refetch.txt)两仓基线一致。逐仓封存后，将上述已交付提交仅快进推送至对应 origin/dev，再拉取验证祖先关系。两仓代码均验证后，在规格主仓归档，复核 stock-sidebar、stock-quote-series、stock-quote-workspace 三份正式规格。归档单独基于最新 dev 提交，仅纳入本变更，验证远端后仅释放本变更绑定，保留工作树和分支。
