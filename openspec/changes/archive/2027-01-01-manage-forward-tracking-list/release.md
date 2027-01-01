# 策略跟踪列表与月赛发布记录

## 版本与目标环境

2027-01-01 北京时间，quantlab.wang，两个仓库均为 refs/heads/dev，manual。范围为本需求的 backtest、gateway、Web、0009_forward_tracking.sql 和月赛调度。旧版 [验收报告快照](evidence/deploy-01/accepted-report.md) SHA-256 25aea0c03abdb2f662f1a6393ce605ad8b2fcaa5554595241f11d6282fe3f06d，快照内相对路径以需求目录为准。[旧审批](evidence/deploy-01/gates.json)和[交接快照](evidence/deploy-01/review.md)保留。

## 发布步骤及回滚条件

1. 逐仓复核实际主干、运行文件、修订号、锁文件、制品及用户决定。按预期主干条件快进，合入和生产分开登记 begin、读回与 record。任何仓变化或未决结果均停止，先查原尝试。
2. 联合发布锁内复核远端、生产进程与旧 Web 链接，避开在途回测和结算。重新备份数据库、旧程序、配置、服务及定时任务，验证恢复。按验收原包核对摘要。停写窗口执行增量迁移，再切回测、网关，验证后切 Web、检查月赛开关和首次排程。重启期间相关请求可能短暂中断。
3. 验证健康、面板、旧数据、越权拒绝、跟踪列表和详情、名额、竞赛日期与金额、任务状态、策略走势及静态资源。关键项失败即停，先关闭新排期与受影响入口。在锁内核对本轮实装和水位。仅在尚未产生新数据并有回切授权时恢复旧链接、程序和配置，保留兼容新增列并复验。已有移除、报名或封榜时不得切回忽略新标记的旧版，保持相关读写关闭，转兼容修复。不得删赛、清空标记、覆盖期间新增数据或重置幂等结果。生产库恢复须单独授权。

## 授权记录

用户原话「验收通过，进入 Deploy 阶段，开始部署上线吧。」对应下列第一轮 H。已核实 [后端验收](evidence/deploy-01/b-approved.json)和[前端验收](evidence/deploy-01/f-approved.json)。旧意向不适用于后续新版本，未登记新版本验收或任何生产尝试授权。

## 执行结果与冒烟验证

第一轮 [同步检查](evidence/deploy-01/sync.log)通过。[预检](evidence/deploy-01/preflight.log)时生产后端实装 c4e49443290cf80222bcc446f8daaf26d8737269，修订 boards-c4e49443-0101-03，前端 web-boards-7d624ab0-0101-03。Nginx、健康及面板正常，11 个账户，无在途作业、赛季或派发，日历 59 日中 34 个开市日。

[备份与恢复演练](evidence/deploy-01/backup.log)在源站 /opt/quantlab/backups/tracking-e22d0059-0101-01 保留旧版快照。数据库备份 368590678 字节，SHA-256 5fda8cf9057fe16aefda57a2d9424fb8b3f2cf94c8dd8280b47b31cf1f035152。隔离恢复 9 条运行、2 条停止，超限、孤儿和重复均为 0。仅在恢复库执行两次迁移，通过。不能用此备份代替新版本切换前备份。

Git 推送预演首次缺交互凭据，使用 gh 临时凭据助手后发现主干已前进。[21:26 复核](evidence/deploy-01/changed.log)确认双仓新增策略走势。未执行本项合入、生产迁移、切换或上线冒烟，未发起 begin，旧制品停止使用。

## 整版交付记录（retained-v2 生产交付）

第一轮只含 manage-forward-tracking-list。按 [制品与范围](evidence/deploy-01/accepted-report.md) 留存，以下均已过期。

| 目标 | 原 P 与 M | R | H | 预演后主干 |
|---|---|---|---|---|
| prod/quantlab.wang/backend | 981c99bf189d4f48ce815e49e3636b642f35dac4 | a5a253a21bcfb54d2731d4324ae841adef66b38b248993b1b5895aff2694e1d2 | e22d0059df461601c1ad4e6ca3a92c6cfda3fb15 | c85d80021914a745384a5e5783bf53e70b70c6b0 |
| prod/quantlab.wang/web | 7d624ab0169e95398eae6de1acb94d8124d05836 | cfe3589195ada3e27c2f31d424a42e2d3f475ae527c6a0b091b241cbbf380318 | e5bc4e63e62432dfa48f2a7c9a0fc3b24fe6bceb | 7269807aa4487def04df58217e592728908dcd11 |

### 第二轮候选 · 复验完成，已获授权

2027-01-01 [验收报告](test-report.md) 42 个场景通过。[后端](evidence/test-03/b-review.out)和[前端](evidence/test-03/f-review.out)验收检查仅缺新范围确认。未开始合入、生产迁移、授权或切换。原备份已过期，开工前须在锁内重新备份并验证。

策略走势 link-strategy-trend-to-backtests 已独立交付。21:33:37（北京时间）源站回执 SHA-256 0364196703ffa7e21449993a5f880199591c5103b8b7f5e3bf9cc048dad8fcba，对照[独立交付证明](../2027-01-01-link-strategy-trend-to-backtests/evidence/deploy-01/confirmed.log)、[实装复核](evidence/test-03/post-trend.log)与[最新基线](evidence/test-03/baseline.log)。后端实装 c85d80021914a745384a5e5783bf53e70b70c6b0，主干仅增加 OpenSpec 归档。排除 openspec 后两仓实装代码均与主干相同。新清单只含 manage-forward-tracking-list。原推送预演时两项组合的试合没有发布。

| 目标 | P 和 M | 生产修订 | R | H |
|---|---|---|---|---|
| prod/quantlab.wang/backend | 84a352908d3a7437745ba2ed6a74434a02cc881a | trend-c85d8002-0101-01 | d4342ee4e7b3a502b3a30a75e29709b8b8e853774fe874c437379477d8aa126c | 715083bed3a89bfcd1b4749dfe269f10043966bf |
| prod/quantlab.wang/web | 7269807aa4487def04df58217e592728908dcd11 | web-trend-7269807a-0101-01 | c9283eb2e43114d67487d95575b071c947d0cf3568d548d3052ea3df17090e91 | 5861ea01db05fdfa9d4bd283f2c9fda5e1c8b608 |

准备阶段仅在本机独立 build 导出内保存 tracking.tar.gz，权限 0600。设备、inode、字节和逐文件核验见[后端](evidence/test-03/b-pack.log)、[Web](evidence/test-03/f-pack.log)和[封装脚本](evidence/test-03/pack.py)。此时还未上传或切换。

- 后端 SHA-256 `5805a18af32b040ed4aecbb65be5b34178cc470b8c9de3296e49e3be6831c8e6`，仅 backtest、gateway 和 0009_forward_tracking.sql。
- Web SHA-256 `71cf21f31e86a6a60ec90738f0e5f06294a2c8e383a9ce4de5c15e9d8646d8d9`，共 133 个构建文件。复验构建与交付构建的[文件清单](evidence/test-03/dist.sha256)完全一致。
- 计划分别使用 tracking-715083be-0101-02 和 web-tracking-5861ea01-0101-02。计划时尚未申请 begin。生产执行须以启动时读取的实际修订、备份、锁及用户对本轮的决定为准。
- 保留现有 worker 配置并计划启用月赛调度。赛事管理采用独立授权表。用户在本轮选择「我提供要授权的用户 ID」，随后对 quantlab.wang 手动建赛授权名单明确答复「1」。[2027-01-01 21:51 只读核对](evidence/test-03/check-admin.log)显示该账号有效。仅在本轮获准上线后，锁内再次核验该用户状态，迁移后仅开启用户 1 的 forward_contest_admins.enabled，复读核对，不新增其他账号或权限。若回切，按变更前状态仅恢复本轮新增的权限，保留发布和审计记录。预检时尚未授予。

### 第二轮执行

2027-01-01 用户原文「新版验收通过，授权后端 715083be、前端 5861ea01 合入并部署上线，按发布方案执行，必要时安全回切。」适用于上表 Test v2 版本及上述两次生产尝试。按已确认计划启用月赛，仅开通用户 1 手动建赛权限。[同步](evidence/deploy-02/sync.log)与[实装](evidence/deploy-02/preflight.log)核对无漂移。

[权限与预演](evidence/deploy-02/rights.log)通过，manual 模式，两个目标均已按先 begin 后快进再读回登记。见[后端](evidence/deploy-02/b-merged.json)、[前端](evidence/deploy-02/f-merged.json)、[合入后复查](evidence/deploy-02/postmerge.log)。
- [prod/quantlab.wang/backend](evidence/deploy-02/b-prod.json) 尝试 tracking-715083be-0101-02，[检查](evidence/deploy-02/b-prod-scope.json) group `dd26d8c27a5767f2a0f8ba482a577af8e11c265a1341a7de2396f6d8e9d9c4f0`，scope `4b62f9290b2a5e3446035293867fd2e68e7f87f62f3a9d2c54cef8dfee6fb179`。
- [prod/quantlab.wang/web](evidence/deploy-02/f-prod.json) 尝试 web-tracking-5861ea01-0101-02，[检查](evidence/deploy-02/f-prod-scope.json) group `8eea58ee66189b922cd8dfbc38735e7465aa5512bc39ba85bc1621fdae7d3b7d`，scope `087ef29f3bbb51550f110daa65572e7fe5dc9ab3842b8b816ef8b30971792ca6`。

### 第二轮执行结果 · 已上线

2027-01-01 上海时间 22:16:29 通过，未回切。生产后端 715083bed3a89bfcd1b4749dfe269f10043966bf，Web 5861ea01db05fdfa9d4bd283f2c9fda5e1c8b608。[后端回执](evidence/deploy-02/b-delivered.json)、[Web 回执](evidence/deploy-02/f-delivered.json)与[封存前复核](evidence/deploy-02/preseal.log)。源站 /opt/quantlab/backups/tracking-715083be-0101-02/receipt.json SHA-256 `8eaeebe6140b3e2ce30ba2c725154bba565726c8d24b6cbf3851325a695f6b7f`。

- [执行日志](evidence/deploy-02/execute.log)记录安装、发布和公式三锁内再次核实主干、生产修订、审批与字节摘要。备份目录同回执，backtest.dump 共 368590679 字节，SHA-256 d56d2eddd33888a5c16e1483b3c0cd5618a68f377c76663e9607e18487c52f07。禁网隔离容器恢复、对账、重复迁移、读写回滚通过。22 个文件和 2288 个 Web 文件校验完成。
- 排空旧写入和 worker，停网关、回测服务后执行 0009 与用户 1 授权，按依赖顺序启动，RPC 端口、进程和健康检查通过。原子切换 Web 并验证后启用 FORWARD_MONTHLY_ENABLED，保留旧分包。22:14:58 创建 1 月 4 日至 29 日、2 月 1 日至 26 日两期，初始资金均为 100 万元。首期提前 59.25 小时。实际首日结算仍待开市。
- [浏览器](evidence/deploy-02/live-ui.md)和[独立复查](evidence/deploy-02/confirmed.log)通过。健康、面板、静态摘要、匿名访问拒绝、公开赛程、登录列表与详情、管理员页面正常。原 9 条运行、2 条停止不变，仅用户 1 具备赛事权限。心跳再次推进且无缺日，相关服务 active，自动重启计数均为 0。未发送外部告警，月赛专属预置规则与接收人仍需后续运维确认。
- 远端内存校验原包，无落盘上传副本或临时解包目录。临时程序、worker 配置和链接的设备号、inode 见日志，均已原子改名，旧临时路径不存在。隔离恢复容器自动移除。源站同盘可用字节 17989652480 → 17420148736，独立复核 17419964416。保留正式资源、配置、备份、验收制品与工作树。后续仅从最新 dev 提交本项归档与两份正式规格。
