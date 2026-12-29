# 个股行情发布准备记录

## 版本与目标环境

2026-12-29，北京时间。**第二代产品验收与两仓 prepare-release 均已通过。尚无生产授权，未上线。**

拟定站点为 [quantlab.wang 个股页](https://quantlab.wang/markets/600693)，既有 VM-0-11-ubuntu，Linux x86_64，SSH 22。依据[站点交付](../archive/2026-12-29-show-market-overview-date/release.md)、[资金排行交付](../archive/2026-12-29-paginate-fund-rankings/release.md)和本次经已知主机密钥校验的 SSH 与 HTTPS 读数交叉确认。限定 Market、Gateway 和 Web。无数据迁移、回补、配置、账户、数据源或定时器变更，不重启其他服务。

| 仓库 | 实测等价源码及最新 origin/dev | 候选 | 测试 / 构建 |
| --- | --- | --- | --- |
| QuantLab | aa036e76fca6d45c96132a775e932aebd0a2df6d | 9d50e16c079cb68c9740c16cfba04108dd706d8f | 3 / 4 |
| QuantLab-FE | 887c01c172367b43256f29e4f1cdbd106b032ba6 | f7c4a245d678dac4980af7924fdfae338febda6d | 7 / 8 |

- [基线冲突及整合](evidence/r2/baseline.json)。第一代未包含已上线监控和资金排行。首次拉取前后如表。基线脚本再次联网遇到 TLS 连接错误，保留证书验证并用 HTTP/1.1 重试，历史连续，两仓返回 3。旧版 prepare-release 传入实测基线也返回 3，旧制品停用。第二代从各自 dev 重建并逐条迁移本变更，保留资金榜 RPC、行情 API 和市场宽度。见 [coding.md](coding.md)。
- [只读采样](evidence/r2/observations.txt)及 [20:53 复核](evidence/r2/observed-prerelease.txt)。进程和磁盘摘要相同，Market 为 6ba7d3eeec1d8cb5e8e67038b690326084a44af62a87a5f8b3c56a0ecbee4516，Gateway 为 352ea11e40641f0d60c9b36f413580dad032e2ce5effd48769c8273b2fdf0858。与资金榜回执相符，d7f5592 至 aa036e7 仅 OpenSpec 归档有差异。已核实单元、旧备份索引及 deployed.json 摘要。Market、Gateway 和 Nginx 运行，直连与 HTTPS 健康均为 ok。
- 旧站为 /var/www/quantlab/releases/fund-ranks-d7f5592-887c01c-01，1125 文件，零符号链接，整站摘要 80513719b1bd4bbb001bcb81db2eff00bf3b16b2e3ccbb88fd3f0669eea64446。HTTPS 个股入口与服务器磁盘首页摘要一致。可用空间 8,745,758,720 字节。20:53:46 回补正在运行，下一宽度定时点为 21:00。未停止任务。
- [第二代验收前的远端及准入复核](evidence/r2/prepare-checks.json)。重新拉取 dev，版本未变，两仓基线脚本均通过。以实测映射核对 prepare-release，两仓退出 3，仅缺新版验收。另有行情中心日期变更准备中，如有任一并行交付，须重新核对当前运行程序、网页、远端及已上线未合入改动。

### 第二代验收后的发布准备

2026-12-29 21:01 至 21:02，重新读取两仓 dev，历史连续，拉取前后提交均与上表一致。两仓基线脚本返回 0。已复算本地候选补丁、构建包和清单，未重建或更换验收版本。测试报告 SHA-256 为 26df5830943e157515273c53eb8720218c46ed79c9ebb73453c824948f9da91f。登记用户确认后，两仓 [prepare-release 检查](evidence/r2/accepted-prepare.json) 均为 0，范围与前次一致。拟定批次 `stock-quote-9d50e16-f7c4a24-01`，计划按 mutex 顺序持有两把锁。实际未取锁。

[21:01 只读核验](evidence/r2/accepted-observations.txt) 记录了运行文件、网页摘要、前一批回退标记和定时器。行情日期调整批次 market-dates-87a5adf-dce7d94-01 已回退，线上两服务、1125 文件清单和页面入口仍匹配本批基线。回退后 Market 进程号变更，Market 和 Gateway 的 NRestarts 均为 0。服务器可用 8,743,837,696 字节。同期该变更第 02 次上线已单独获授权，其授权与任何例外条件均不适用于本批。不得与其重叠执行。若该批先完成且应用版本变化，停用当前候选，按新基线重新整合、验证和确认。

工作台统计在另一批切换前后出现过 504，根因待查。与当前基线比对，工作台统计处理器、回测服务及用户服务无改动。本次只读复查三次均为 HTTP 200、业务码 0，包含 today_backtests，分别为 166、594、1312 ms。执行前须将统计检查与行情就绪检查分别进行。先确认统计连续三次正常，切换后异常即停，不沿用其他发布的重试豁免。

21:01:28 回补处于 auto-restart，三个图表任务及历史任务原为 failed。21:15 有宽度定时点。现状不代表可立即切换。执行前重新检查重试倒计时、任务进程、其他发布、负载及下一次定时点。前一批行情服务启动和回退就绪分别用时约 41 和 45 秒，曾短暂返回 503。须留出双服务切换、健康验证和完整回退余量。任务窗口不够则等待下一低负载窗口，不停止任务或调整定时器。

### 本地制品

[独立验包](evidence/r2/packages/results.json) · [服务清单](evidence/r2/packages/services.sha256) · [网页清单](evidence/r2/packages/web.sha256) · [预计资源并集](evidence/r2/packages/merged.sha256) · [测试报告](test-report.md)

| 范围 | 原包 | SHA-256 |
| --- | --- | --- |
| Market、Gateway | `/private/tmp/qlq-redesign-be-9d50e16c07-build-01/dist/quote-services-linux-amd64.tar.gz` | c1bd087ff3759dcb1dffb60ab14f3adc1ff9fe353c30d1df8bce37b627bb2d98 |
| Web | `/private/tmp/qlq-redesign-fe-f7c4a245d6-build-01/quote-web.tar.gz` | f97d4aa66ce7c9e9b23bcdf475bcef597061efdabbc6a9351b68da8bb4cc6678 |

两份静态 Linux amd64 程序，Go 1.25，CGO 关闭。Web 设置 VITE_MARKET_BREADTH=true，新站 113 项。新旧仅 index.html 同路径变化。按当前基线保留 1084 项旧资源后预计共 1197 项，摘要 3dea233393b6afb8110f03930578db24c99d2d984b7c4a5dac64a9c440bed99c。已本机验证新旧分包、刷新、回切及双榜。现场有变化须重算。

Mac 本地设备 16777234。后端测试 `/private/tmp/qlq-redesign-be-9d50e16c07-test-01` inode 36938007，构建目录 inode 36944423。前端测试 `/private/tmp/qlq-redesign-fe-f7c4a245d6-test-01` inode 36937004，构建目录 inode 36937505。另有 /private/tmp/qlq-r2-package-check 验包资料 inode 37014327，/private/tmp/qlq-r2-live 契约夹具 inode 37012023，/private/tmp/qlq-r2-chart 测试资料 inode 37013710。测试数据库和专用 RPC 已停止。无生产暂存、上传或本批次备份。

## 发布步骤及回滚条件

以下仅为待审方案。全量脚本会重建站点并改基础设施，行情专项涉及社区和定时器，单独同步 Web 也会重建。沿用资金排行的精确制品交付范围，避免扩大变更。

1. 第二代已通过 prepare-release。生产前另核实目标、两个版本、执行窗口和回切授权，绑定唯一批次号及 mutex。重新拉取两仓 dev，检查历史连续及候选包含关系。避开同步、宽度、回补、历史与图表任务，评估回测负载。单实例重启可能短时中断行情与网关，选择低流量窗口，不主动停止业务任务。
2. 依次持有 /run/quantlab-install.lock 和 /run/quantlab-release.lock 至验证或回切完成。锁内首次写入前重跑两仓基线脚本，重读目标、服务进程、回执、网页清单、配置、磁盘及 Nginx 校验。以实测基线分别检查 prepare-release 和 production。任一非零或发现第三方版本即止。复核系统单元、RPC 端口、错误率、延迟和任务基线。
3. 创建专用受限备份，校验旧二进制与权限、配置与单元、旧链接、完整站点副本及恢复路径。核实数据库备份时点、可用性和恢复验证记录。本次不变更数据库，不执行数据恢复。历史回执不能替代本批备份。实际回切材料待授权后制作和核验。
4. 仅上传上述原包，唯一目录记录身份，核对包及文件摘要。先原子替换 Market，单独重启并检查进程、8082 和旧 RPC 兼容性。随后替换 Gateway，核验健康与新旧路由。最后创建 Web 版本，补齐旧分包，确认 current 未变再原子切换一次。
5. 验证直连与公网健康内容、JS/CSS MIME 和摘要、旧标签、个股深链刷新、相邻股跨页、指标、周期与复权，复核宽度及资金榜。按可用权限与额度验证分钟数据，未经授权不发计费及业务写请求。监测服务日志与告警。
6. 关键项异常立即停止扩大。获回退授权且当前状态仍属本批时，按 Web、Gateway、Market 逆序仅恢复已切项并复验。断联先只读查明结果。第三方版本、备份不符或恢复失败时停止，禁止重试覆盖或擅自恢复数据库。
7. 只有生产验证成功才登记回执，核实临时目录身份及引用，逐仓封存、推送核验与归档。

## 授权记录

- 2026-12-29 用户原文「ok，这个版本产品验收通过，准备发布吧」。仅对应第一代后端 22eb83b 与前端 4888121。见 [原报告](test-report-v1.md)及[历史审批](evidence/v1/gates.json)。未重新绑定到新基线。
- 2026-12-29，用户原文「ok，新版验收通过，继续准备发布吧」。确认第二代后端 9d50e16 和前端 f7c4a24 同一组验收候选，授权继续准备。生产发布、执行窗口和异常回切尚未授权。

## 执行结果与冒烟验证

仅只读核对现网、在本机测试和构建。无上传、部署、新版生产冒烟、回滚、推送、封存或归档。


### 第二代生产授权与停止记录

2026-12-29，用户原文「ok，授权上述版本发布到生产环境，避开并行任务，核实基线和备份后上线，出现异常按方案回滚」。授权仅限 quantlab.wang 原批 stock-quote-9d50e16-f7c4a24-01 及其异常回切。复核原测试报告、工作树、导出及制品，通过绑定版本的计算方法还原原批授权范围，保留[停止记录](evidence/r2/stopped-at-production.json)和[现场只读记录](evidence/r2/production-preflight.txt)。

21:25 两仓拉取前后分别为 9103ef29cbb51d0c8e44284610381a4f00a84fad、fc4f1eaf40161d151210ff0f26e128734a96cbf8。线上 Market、Gateway 的进程与文件对应 d7f5592，至 9103ef2 仅 OpenSpec 变化。Web 已换为 fc4f1ea，1197 项及入口摘要与训练版相符。两仓基线脚本和 prepare-release 均退出 3。未进入 production，未制备生产备份、上传、切换或回滚。旧批整体停用，原决定只作历史保留。行情中心日期第三批也在准备，须重新核对。

迁移决定　第二代授权后训练页已上线，两仓基线变更，按发布指引换代合入已上线内容并重新复验，旧验收与授权不沿用。
