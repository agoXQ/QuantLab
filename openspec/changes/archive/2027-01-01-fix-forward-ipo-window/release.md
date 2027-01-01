# 301698 模拟盘窗口修复发布记录

## 2027-01-01 生产实绩

**已上线，9 条原跟踪全部自动恢复。** 上海时间 15:41:08 远端 dev 快进至 e675dc23ce49dedb517b32cf23cb884274a108ee。15:49:43 生产 forward-ipo-e675dc23-01 验证成功，[交付台账](evidence/production01/live.json)为 delivered。无回滚。下方保留当时的发布准备和应急方案。

- [远端读回](evidence/production01/merge-result.txt)、[合入回执](evidence/production01/merge-record.json)、[基线](evidence/production01/post-sync.txt)、[锁内授权](evidence/production01/locked-auth.json)及[完整执行日志](evidence/production01/operation.log)。首次本地登记受 Git 公共目录写入限制，检查无未决操作后以授权方式登记。只推送了一次代码，登记一次生产切换。三把生产锁从检查持续至清理复核。
- [控制器](evidence/production01/controller.py)与[执行脚本](evidence/production01/remote.py)只切换 quantlab@backtest。15:45:40 暂停旧 worker，9 条租约至 15:46:10 自然排空。备份 368,588,998 字节，隔离恢复后核实跟踪、事件、日结、快照、订单、成交、回测任务行数分别为 11、33、22、11、56、38、372。原程序及配置保存在 VM-0-11-ubuntu 的 /opt/quantlab/backups/forward-ipo-e675dc23-01（64514/1343921）。隔离恢复容器已停止，保留恢复卷。备份验证清单 SHA-256 为 ee01728a63bf1bc084ff314ffbd9fdc327338c1a4f096ae1087419042eb65939。
- 15:47:39 原子切换，15:47:52 新 worker 启用。15:48:52.891 至 15:49:12.288 写入 9 个不同跟踪的 9 次收盘和 9 条 2026-12-31 日结。[原组汇总](evidence/production01/postcheck.txt)显示 301698 等待为 0。[窗口分组](evidence/production01/monitor4.txt)为 60 日 2 条、61 日 5 条、120 日 1 条、270 日 1 条。快照摘要、此前日结均未变，修订各加一，等待及租约均清除。未重建、改写或手动推进任何跟踪。订单 51 → 55，成交 36 → 47，新增 11 笔均关联既有计划，各一条成交和费用记录。15:49:22 与 15:49:41 两次核对一致，未发现重复扣费。没有重新计算费用金额。
- 进程和磁盘均为验收制品，启动后无异常重启。8092、8093、网关、Nginx、首页指标和赛季接口正常，14 个定时器不变。新版窗口核验 9 条 eligible，普通候选缺口 1 条，worker 错误 0。暂停前的 7 条旧错误已按时间分开。一次补充统计因语句分隔错误未执行，已重新只读复查。验收以执行日志及成功复查为准。
- 15:49:43 已按身份清理 VM-0-11-ubuntu 上 /opt/quantlab/.stage-forward-ipo-e675dc23-01（64514/146223）及本次上传副本 backtest（64514/146241），系统盘可用字节 19,705,384,960 → 19,779,035,136。数据盘前后均 19,539,976,192。暂停文件和覆盖项均已移除，没有创建本地打包目录。清理后健康检查通过。生产 receipt.json SHA-256 为 1c4f30d0235adfae3e12c753f5b68dc902e432f4d0d7fb1f4f16279d3b5c64f7。见[发布回执](evidence/production01/recorded.json)。

## 发布准备阶段记录

2027-01-01，上海时间。已验收，准备检查通过。**未合入，未部署，未发起外部写入。** 只读查询与本地预演不代表上线成功。仅 fix-forward-ipo-window，协议 retained-v2，手动发布。

## 版本与证据

|项目|核实值|
|---|---|
|目标|github.com/agoXQ/QuantLab，refs/heads/dev，prod/quantlab.wang/backend|
|实测生产等价基线 P 和远端 M|908bab73387871a15959639c89672a67305393ed|
|生产修订|sql-0b46dae-da55eb1-05，网关归档后的应用等价映射见[基线](evidence/integration3/baseline.md)|
|验收清单 R|729f3b870d3d54cf7e1818c0ee27d60c66c025140975380a9fe9a96f3e9980ab|
|候选 H|e675dc23ce49dedb517b32cf23cb884274a108ee|
|构建运行|3de36c3bd89a43dcaa3f4079f6189b73，/Users/agoxq/.devflow/test-runs/forward-ipo-7ef9b358-03-build/dist/backtest|
|新制品 SHA-256|e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420|
|当前运行文件 SHA-256|b24f3ce4847f86b12839f1103689d1a78353fa47bcaa69a4d255d71f05daf247|
|拟合入操作|merge-forward-ipo-e675dc23-01|
|拟生产批次|forward-ipo-e675dc23-01|

- [测试报告](test-report.md)、[验收原文](review.md)、[验收检查](evidence/release-prep/verified.json)和[状态](evidence/release-prep/status.json)已核对。验收登记初次检查因引用文字未逐字对应未通过，补齐相同 R、H 原文后通过，范围不变，无未决操作。
- [两处同步](evidence/release-prep/sync.txt)的旧、新 dev 均为 M，祖先和 check-baseline.sh 通过。规格主仓有其他未提交变更，专属工作树干净。H 是 M 的直接后继，全部 14 个路径均限 app/backtest，差异与已审来源一致。[分支权限](evidence/release-prep/permissions.txt)显示 dev 未保护，账户有推送权限，默认 HTTPS 缺少用户名，改用已登录 GitHub CLI 的凭据仅执行 dry-run，快进预演成功。
- [制品复查](evidence/release-prep/artifact.txt)确认构建实物为 73,638,072 字节 Linux amd64 静态 ELF，锁文件通过。只用已验收制品，禁止混入主工作区、重新打包全站或切换前端。无迁移、补行情、改策略、改库表、改长期配置、重启数据库或其他服务的步骤。
- [现网摘要](evidence/release-prep/observed.txt)与验收时一致。[服务预检](evidence/release-prep/preflight.txt)显示 x86_64，quantlab@backtest 运行正常，8092、8093 监听，内存上限 1 GiB，两个健康端点和赛季接口 HTTP 200。系统盘可用 21,462,401,024 字节，数据盘可用 19,539,976,192 字节，回测库约 785 MB。无活动回测和待派发任务，当时有 1 个等待重试的有效租约。生产切换须重新排空。
- [上次归档读检](evidence/release-prep/historical-check.txt)包括 6 张模拟盘表和 pg_restore 全量读取。上批切换前保存的程序 08ca9fa4 与本次 P 不同，禁止直接回切到该文件。上次正式构建 ~/.devflow/test-runs/filter-1231-01/BE6-build/bundle/bin/backtest 与现网程序、磁盘逐字节摘要一致。新备份须在本批授权后做。

## 操作顺序与停止条件

1. 用户同意合入后重新检查两个根目录的 origin、dev 历史及最新 M、生产 P、修订、审批与未决状态。按 [合入草案](evidence/release-prep/merge-draft.json)逐项复核，先登记 release begin，按预期 M 条件仅快进 H 到 dev，不强推。远端读回实际提交再 record。结果未知先查原尝试。主干或线上变化立即停止并重新规划。
2. 远端已等于 H 后重新查询生产，将实际观测与[验证输入](evidence/release-prep/verification.json)及[执行草案](evidence/release-prep/execution-draft.json)组合，读取 production 范围。只按真实用户决定登记授权后复查。执行检查通过且已登记部署意图后才可写生产。合入不触发部署。
3. 按上次单服务切换流程（2026-12-28-reduce-backtest-recomputation/delivery-3172430/apply02.sh 的 stage_file、ready 及回切）和 2026-12-31-scope-filter-to-strategy-run/evidence/production04/remote.py 的三锁、worker 暂停及恢复方式裁剪。不得直接执行历史脚本。执行端全程持有 /run/quantlab-install.lock、/run/quantlab-release.lock、/run/lock/quantlab-formula-release.lock。锁内重查 dev=H，两个根目录以 H 和当前已复核 dev=H 运行 check-baseline.sh，确认从验收 M 到 H 恰好本次快进，生产仍为 P 和原修订，核对授权、未决意图、服务、开关、磁盘及运行文件。任何偏差或其他发布占用均停止。
4. 使用 /opt/quantlab/.stage-forward-ipo-e675dc23-01 临时目录及独立 /opt/quantlab/backups/forward-ipo-e675dc23-01 备份目录，均须全新且仅 root 可读。记录主机、用途、路径、设备号和 inode。上传同一文件，核 SHA-256。备份当前二进制、配置、单元和覆盖项并校验。只读检查回测、派发、锁等待和长事务。等业务空闲，按需通过本批 /run 临时单元覆盖暂停 forward worker，仅重启 backtest，核实已暂停后等旧租约自然到期。不得强清租约、杀业务事务或并行运行新旧 worker。
5. 排空后以 pg_dump -Fc 备份 quantlab_backtest，核摘要、pg_restore --list 和完整读取，再在隔离无网络、无生产卷的同版临时库还原核对核心表与记录。失败即停止，恢复原服务及开关。确认排空仍成立，在主机本地 psql 会话取下节基线。按原属主和 0755 在同文件系统原子替换 /opt/quantlab/bin/backtest，仅重启 quantlab@backtest，先保持 worker 暂停。短暂影响回测和模拟盘 RPC，建议预留 10 分钟低峰窗口，暂停期间不处理新日结。校验运行文件、端口、健康检查后移除本批暂停项，重载并重启该服务，确认两个开关为 true。不得把准备期观测当成执行期检查。

## 301698 与上线验收

- 准备时[只读演练](evidence/release-prep/cohort-precheck.txt)确认 9 条同日等待均尚未写入目标日结或收盘事件，当前恢复 0 条。三个相关代码的持仓、待成交和显式引用交集计数为 0。正式切换前在服务器本地会话运行 [before.sql](evidence/release-prep/before.sql) 一次，以同一会话执行 [check.sql](evidence/release-prep/check.sql) 多次。只输出汇总，不把账号、策略、明细或会话变量写入日志。样本变化先核实，不直接沿用准备时计数。
- 启用后每 15 秒观察，预留原租约和单步时限。目标为 9 条各推进一次，目标日日结和收盘事件各 1 条，原快照和此前日结不变，等待及租约清除。全部推进后再跨至少一次轮询复核。检查待成交、成交、费用的去重和保护规则。5 分钟仍有等待则区分 301698、其他必需数据和用户停止状态，未达标不得登记成功。不得通过重建跟踪、补写价格或人工改状态消除告警。
- 验证端口、进程及磁盘摘要、Nginx 和网关健康、dashboard/metrics、forward/seasons、定时器、内存、重启次数和脱敏错误计数。对照上线前清单确认其他服务未切换。只读验收，不冒充用户下单。

## 故障与回切

若制品、端口、服务健康、关键保护或账本检查异常，停止后续步骤。切换前失败恢复原开关。切换后在授权范围和原锁内暂停新领取，确认无未完成提交且旧版兼容，恢复本批备份的 b24f3ce4 文件并核摘要，撤销本批临时覆盖，重启同一服务并重做健康及账本核验。旧版可能再次等待，已提交交易及日结保留。数据异常或兼容性不明时停新领取并上报，禁止自动覆盖数据库。记录失败或未决状态，查明前禁止重试。

成功后留存实际回执、逐项冒烟与前后证据，按有效指引仅清理本批临时文件，保留正式制品、备份及过程证据。完成封存与归档前不得标记已交付。
