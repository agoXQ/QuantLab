# 个股行情第三代发布准备

## 版本与目标环境

2026-12-29，北京时间。**第三代已复验，待验收和对应生产授权。旧批次已停止。**

拟定站点为 [quantlab.wang 个股页](https://quantlab.wang/markets/600693)，既有 VM-0-11-ubuntu，Linux x86_64，SSH 22。依据[站点交付](../archive/2026-12-29-show-market-overview-date/release.md)、[资金排行交付](../archive/2026-12-29-paginate-fund-rankings/release.md)和本次经已知主机密钥校验的 SSH 与 HTTPS 读数交叉确认。限定 Market、Gateway 和 Web。无数据迁移、回补、配置、账户、数据源或定时器变更，不重启其他服务。

| 仓库 | 最新 origin/dev 与实测等价源码 | 候选 | 测试 / 构建 |
| --- | --- | --- | --- |
| QuantLab | 9103ef29cbb51d0c8e44284610381a4f00a84fad | cc63a9fc446f4af03e186c57512642f207a8da0e | 5 / 6 |
| QuantLab-FE | fc4f1eaf40161d151210ff0f26e128734a96cbf8 | 178f07f96ea647edf7193d0dc87fe8195ea7504b | 9 / 10 |

### 基线与窗口

- [第二代发布及停止记录](release-v2.md)及[原交付记录](evidence/r2/accepted-gates.json)。21:25 生产准备时发现训练版已经上线，两个旧候选不含最新 dev。旧批两个基线脚本和 prepare-release 均退出 3。未进入生产执行。第三代在专属树顺序迁入已复核的个股提交，保留训练页、资金排行和市场宽度。见[来源复核](coding.md)、[测试报告](test-report.md)和[训练交互结果](evidence/r3/training/commands.txt)。
- 本轮再次拉取前后，两仓 dev 分别等于上表版本，历史连续。导出前、准备时两仓各运行一次 check-baseline.sh，均退出 0。[实测及准入证据](evidence/r3/prepare-checks.json)记录实测的映射、两次检查、提交、范围和退出码。prepare-release 两仓均退出 3，仅缺这组新版的产品验收。旧审批仅为历史。
- [现场初验](evidence/r3/earlier-observations.txt)与[21:33:47 至 21:33:55 核对](evidence/r3/observations.txt)。Market 进程及磁盘 SHA-256 均为 6ba7d3eeec1d8cb5e8e67038b690326084a44af62a87a5f8b3c56a0ecbee4516，Gateway 均为 352ea11e40641f0d60c9b36f413580dad032e2ce5effd48769c8273b2fdf0858。旧资金榜的部署回执、日期首批的恢复标记可读。d7f5592 至 9103ef2 排除 OpenSpec 后没有变更。Web 对应[已归档训练页](../archive/2026-12-29-compact-training-workspace/release.md)，实际目录 /var/www/quantlab/releases/web-training-fc4f1ea-01，1197 项，无符号链接。清单 8cbb9c7d3e4cae07315501432a4daae37dd0b65f901aa6ded1eb16b361966257，HTTPS 与磁盘入口 a53b7cc18acdb628663c90fd16d2198f675db32499adfceb92c904fe9ebcbf63。
- 当时可用空间 8,709,246,976 字节，两个服务和 Nginx 活跃，直连及公网健康正常。工作台统计三次 HTTP 200，字段有效，耗时 636、345、596 ms。并行日期发布此前出现过 504，需关注回测负荷和接口延迟。现场回补处于 activating，下一市场宽度定时为 21:45，图表 daily/history/repair、行情 history 已处于 failed，均未操作。待核实任务状态和重试窗口，不得抢占锁、停止回补或覆盖第三方交付。并行行情日期第三批已单独获授权，若其先切换或基线变化，停止本批并重新准备。

### 精确制品

本批拟定为 stock-quote-cc63a9f-178f07f-01，guard 为 mutex。双仓均从已复核提交另行导出构建。见[独立验包](evidence/r3/packages/results.json)。

| 目标 | 原包路径 | SHA-256 |
| --- | --- | --- |
| Market、Gateway | `/private/tmp/qlq-redesign-be-cc63a9fc44-build-01/dist/quote-services-linux-amd64.tar.gz` | 8e1c1137ffbfb51980ad72e9d75322b66be888f1187ae315eb4da6bf8587065e |
| Web | `/private/tmp/qlq-redesign-fe-178f07f96e-build-01/quote-web.tar.gz` | 170a876d32407420c6b713c3f2d2229740b297496c60cc7e2ef93a5b6dc31d2f |

Linux amd64、Go 1.25.0，CGO 关闭。新包内 Market 为 27e12d0e05071837cd986fb28a44dada8f5647e6b4687606875b098b2692e9b3，Gateway 为 368a85af7e6a5d85406121559cf4f5a2df3f66a2ca623f5284d8efd609cb3225，均逐字节匹配第二代二进制。Web 设置 VITE_MARKET_BREADTH=true。新站 114 项，清单 8e5d3b120080f35c14145fccbf93f4b6c5ac2920e4b5d659bfc21a09b1826874，新首页 3e0a8dd066345245ffc755f43337a7d2f154451de8b5f88dfdca29554f51bb60。补齐 1155 项旧资产后预期 1269 项，清单 a122deab1b3098b2d270513fcdda06ed906ff290fed2c2644d6e71138b75d898，仅 index.html 同名内容变化。旧标签、新开页、刷新及原站回切已在本机验证。不得用历史清单代替现场重读。

Mac 本地设备 16777234。后端测试 /private/tmp/qlq-redesign-be-cc63a9fc44-test-01 inode 37442229，构建目录 inode 37448723。前端测试 /private/tmp/qlq-redesign-fe-178f07f96e-test-01 inode 37441207，构建目录 inode 37441718。/private/tmp/qlq-r3-package-check 验包目录 inode 37526263、/private/tmp/qlq-r3-live 联调目录 inode 37515584、/private/tmp/qlq-r3-chart 大库回归目录 inode 37515102、/private/tmp/qlq-r3-training 训练验证目录 inode 37522343、/private/tmp/qlq-shots-178f07f 截图目录 inode 37512787。专用 RPC 和数据库已停止，已清理临时连接文件。未创建生产临时目录或本批备份。

## 发布步骤及回滚条件

以下仅为待审方案。全量脚本会重建站点并改基础设施，行情专项涉及社区和定时器，单独同步 Web 也会重建。沿用资金排行的精确制品交付范围，避免扩大变更。

1. 取得本版验收并通过 prepare-release，生产前另核实目标、两个版本、执行窗口和回切授权，绑定唯一批次号及 mutex。重新拉取两仓 dev，检查历史连续及候选包含关系。避开同步、宽度、回补、历史与图表任务，评估回测负载。单实例重启可能短时中断行情与网关，选择低流量窗口，不主动停止业务任务。
2. 依次持有 /run/quantlab-install.lock 和 /run/quantlab-release.lock 至验证或回切完成。锁内首次写入前重跑两仓基线脚本，重读目标、服务进程、回执、网页清单、配置、磁盘及 Nginx 校验。以实测基线分别检查 prepare-release 和 production。任一非零或发现第三方版本即止。复核系统单元、RPC 端口、错误率、延迟和任务基线。
3. 创建专用受限备份，校验旧二进制与权限、配置与单元、旧链接、完整站点副本及恢复路径。核实数据库备份时点、可用性和恢复验证记录。本次不变更数据库，不执行数据恢复。历史回执不能替代本批备份。实际回切材料待授权后制作和核验。
4. 仅上传上述原包，唯一目录记录身份，核对包及文件摘要。先原子替换 Market，单独重启并检查进程、8082 和旧 RPC 兼容性。随后替换 Gateway，核验健康与新旧路由。最后创建 Web 版本，补齐旧分包，确认 current 未变再原子切换一次。
5. 验证直连与公网健康内容、JS/CSS MIME 和摘要、旧标签、个股深链刷新、相邻股跨页、指标、周期与复权，复核训练页、宽度及资金榜。按可用权限与额度验证分钟数据，未经授权不发计费及业务写请求。监测服务日志、工作台统计与告警。本次不继承并行变更对 504 的任何例外。
6. 关键项异常立即停止扩大。获回退授权且当前状态仍属本批时，按 Web、Gateway、Market 逆序仅恢复已切项并复验。断联先只读查明结果。第三方版本、备份不符或恢复失败时停止，禁止重试覆盖或擅自恢复数据库。
7. 只有生产验证成功才登记回执，核实临时目录身份及引用，逐仓封存、推送核验与归档。

## 授权记录

- 第一代与第二代验收、第二代原批生产授权原文及停止原因见[上一批记录](release-v2.md)和[交接历史](review.md)。两份旧提交均未由本变更上线。
- 第三代验收与生产授权待确认。此前决定不适用于 cc63a9f、178f07f 和上述新包。未经对应决定不得实施写入。

## 执行结果与冒烟验证

已完成本地测试、独立构建、切换演练及生产基线只读核对。未取生产锁，未进行本批备份、上传、部署、生产冒烟、回滚、推送、封存或归档。


### 第三代用户验收、生产授权与停止记录

2026-12-29，用户原文「ok，新版验收通过，授权后端 cc63a9f、前端 178f07f 发布到生产环境，避开并行任务，核实基线和备份后上线，出现异常按方案回滚」。只针对 quantlab.wang 的第三代 cc63a9fc446f4af03e186c57512642f207a8da0e、178f07f96ea647edf7193d0dc87fe8195ea7504b 和本批异常回切。核实报告、来源、树、两个包及原有准备检查，按绑定版本的计算方法保留[原版验收与授权范围](evidence/r3/stopped-at-production.json)。

[22:00 现场复核](evidence/r3/production-preflight.txt)确认日期修正已发布，见[并行发布回执](../archive/2026-12-29-unify-market-dashboard-dates/release.md)。Market 已换为 2afd82e，至 f0a2f09 仅有归档，Gateway 未变。Web 为 558b844，1257 项。后端与前端 dev 拉取前后分别均为 f0a2f09dd72f2a81de79eb29b2b5648e5d5a41c1、558b8443d1810e6655c8e32cad8d31e96229b074。两仓基线脚本和 prepare-release 都退出 3。原批次未进入 production，未备份、上传、切换或回滚。原批准仅作历史，禁止复用。

迁移决定　第三代确认时行情中心日期修正已经上线，原批次停止。按项目发布流程换到已上线的最新 dev 并逐条迁移个股改动，重新验证和核实审批。
