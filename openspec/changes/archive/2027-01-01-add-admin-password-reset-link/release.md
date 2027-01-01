# 管理员重置密码链接 · 联合发布准备

## 版本与目标环境

**最新状态 · 2027-01-01 19:55 两仓合入及生产发布成功。重置入口保持关闭。** 进度见文末。最终验证、回执和归档计划见文末，早期状态仅作历史留存。

| 目标 | 线上基线及修订 | 发布前 dev | 已交付 H 与清单 R |
| --- | --- | --- | --- |
| prod/quantlab.wang/backend | forward-ipo-e675dc23-01，原回执 e675dc23，至 61fd2330 仅规格归档，实际代码等价 | 61fd2330dc190168ce0483348cd9be65402c3ac7 | d31ecca24af1397c0425de6a2261efa48165fc79 · [5cd3b3c061ec9b04887444518ef7de2cb3b0d55e3fcfa82070b3da0d2f3db5ff](evidence/deploy-prep-01/b-frozen.json) |
| prod/quantlab.wang/web | web-picker-a7b5752c-0101-01，生产已含策略详情与版本对比 | a7b5752cbf8bdbe68dd1aa161491dacf356ace7f | 7259c8c1469c9649bce7efe3b765df0f7748489b · [3fa2648cc897871930699f058acd6d445f575bffd17ef1cee09c2367bf021491](evidence/deploy-prep-01/new-frozen.json) |

[19:34 复查](evidence/deploy-prep-01/confirm.log) · [双仓同步](evidence/deploy-prep-01/confirm-sync.log) · [分支权限](evidence/deploy-prep-01/permissions.log) · [只读预检](evidence/deploy-prep-01/preflight.log)。两仓 dev 查询时均无分支保护，账号具备 push 权限。该读数不代表用户已授权合入。仓内未发现这两份候选有合入触发生产的 GitHub 工作流，执行前复核外部触发器。主机 x86_64，User 与 Gateway 分别以 quantlab 和 quantlab-gateway 运行，状态 running，重启计数均为 0。内外健康均为 ok，预检根卷可用 19613630464 字节。timer 名单见预检。待核实专用权限组、密钥可见性与数据库角色隔离。

### 首次核验历史 · 以下旧组合已停用

2027-01-01，retained-v2。规格主仓为 QuantLab。仅准备，未合入本项，未改生产，未签发真实链接。两个目标均使用 GitHub agoXQ 下同名仓库的 refs/heads/dev，触发方式 manual。[目标登记](releases/targets.json) · [测试报告](test-report.md) · [本轮实测](evidence/deploy-prep-01/base.log)。

| 目标 | 拉取前后 origin/dev | 生产实测 | 旧版候选验收后复查 |
| --- | --- | --- | --- |
| QuantLab · prod/quantlab.wang/backend | 6cb652c93dddaa8dc10d6587426e2d5a6fa9976a，未变 | forward-ipo-e675dc23-01，回执 e675dc23ce49dedb517b32cf23cb884274a108ee 至 6cb652c9 只差规格归档，排除 openspec 完整差异为空 | [同步](evidence/deploy-prep-01/b-sync.log)通过，[准入](evidence/deploy-prep-01/b-gate.json)通过 |
| QuantLab-FE · prod/quantlab.wang/web | a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，未变 | 19:21 为 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24，修订 web-panels-19773991-0101-01 | [同步](evidence/deploy-prep-01/f-sync.log)退出 3，[准入](evidence/deploy-prep-01/f-gate.json)为 stale。72e25dc3 不含策略详情改动，整组停用 |

部署目标按既有回执和本次只读观测定位到 quantlab.wang 的 HTTPS 站点及 SSH 22 源站。实际执行须显式核对主机、端口、域名、服务单元、架构与授权。两个共享目录有无关改动，未从中打包。保留首两轮开发、试合和导出现场。

## 发布步骤及回滚条件

1. 只接受作用于最终 H 的显式合入权限。复核分支保护和发布触发方式，查两目标未决操作。逐仓登记 begin 后按预期 dev 条件快进，读回等于 H 再 record。若 dev 或生产目标变化，停下重算。断线先查原操作和实际落点。生产与启用另行授权。
2. 限定 User、Gateway、quantlab_user 增量迁移及最小授权、现有 HTTPS 站点重置路径和静态前端。使用验明摘要的同包，禁用会重建或覆盖其他服务的全量脚本和独立重建脚本。窗口含短暂认证服务中断，安排低峰，提前核定超时和可接受延迟。执行端按现行顺序持有 install、release 和 formula-release 联合锁至验证结束，锁内复拉、重跑双仓基线检查，验证主干均等于候选、生产提交和修订未变。逐次绑定 operationId、包摘要、回退目标及授权，通过 production 和 begin 后才能执行对应变更。
3. 生产写入前需在获准的备份步骤保全运行二进制、配置、权限、systemd 单元、timer、Nginx 站点和证书引用、Web 链接身份和资源清单。对 User 主库、角色和权限做一致性备份，校验摘要，在隔离环境恢复并检查结构与读写。比对线上 User 19460ae8…、Gateway 206c1cea… 与运行进程，按实物回退。测试中旧 User 源码重编字节不同。当前 Web 回切目标 /var/www/quantlab/releases/web-picker-a7b5752c-0101-01，入口 SHA-256 为 98a1977377a51b708d911b2196c2010d37ea4369ee718147a5beba451bb9ae34，切换前重验完整目录。备份缺失或恢复未验证禁止切换。
4. 按候选 deploy/production/PASSWORD_RESET.md 操作。先关闭重置，禁用运行时 AutoMigrate。迁移角色在短锁等待事务中执行 reset.sql，核对旧账号两版本为零和默认关闭。用独立非所有者运行角色执行 reset_grants.sql，确认审计只追加、控制台不可读、普通业务权限正常。核对日志采集不记录凭据、参数和请求体，落实受限维护和 90 天保留。先 User 后所有 Gateway，逐步排空旧实例。核对会话版本、旧令牌、刷新、匿名及登录路径。
5. 仅将专用路径合并到实际 HTTPS 配置，保留 TLS 和其他路由。禁缓存和转发重试，校验响应头与 Nginx 配置。前端在新正式目录逐文件核验，保留缺少的旧分包，复查 current 身份后同目录原子切换。记录所有临时路径、主机、用途、设备号和 inode。
6. 默认关闭。开通前核验站点 ID 1 和 MCP、运维、Grafana、SQL 全部有效管理员与读者来源，缺项停办。两服务加载相同清单，固定 HTTPS 源，专用运行目录和 0660 socket，只有 User 可读独立 32 字节密钥。残留 socket 先查占用。库内仍关闭时验证进程入口，另获开通授权后才可用完整清单和实测 revision 条件执行 reset_activate.sql，复读修订及受保护集合。管理员核验身份后一次性交付，禁止存储链接。
7. 任一关键冒烟、权限隔离、日志、错误率、延迟或连接池异常立即停止。按授权条件关闭库内策略，确认仅更新一行、待用链接全失效，关闭进程入口。Web 仍指本次版本且旧目录完整时可原子回切，第三方已切换则停止。首次重置前仅在兼容性和无成功记录确证后按授权回退服务。首笔成功后禁止降回仅验签版本或恢复旧密码快照，保留会话版本校验、字段级写入、审计与新数据，向前修复。数据库恢复另行授权。逐项复验并记录恢复实测值。

## 授权记录

2027-01-01 用户原文“确认验收后端 d31ecca2、前端 7259c8c1，继续 Deploy 发布准备吧”。仅覆盖上表两份完整 H、R 和第三轮报告 SHA-256 7844f4816c7bcd8f6debfee37db2cf354a417bc34a859d7a5406bbb1ec21d0fd。生产、回滚、启用和主干写入均未授权。以下为最新准入记录，第二轮旧版验收仅作历史保留。

| 目标 | 复核输入 | 未决操作 | prepare-release |
| --- | --- | --- | --- |
| 后端 | [输入](evidence/deploy-prep-02/b-input.json) | [无](evidence/deploy-prep-02/b-state.json) | [通过](evidence/deploy-prep-02/b-approved.json) |
| 前端 | [输入](evidence/deploy-prep-02/f-input.json) | [无](evidence/deploy-prep-02/f-state.json) | [通过](evidence/deploy-prep-02/f-approved.json) |

### 本轮发布准备 · 19:38–19:40

- [双仓拉取](evidence/deploy-prep-02/sync.log)与[生产复读](evidence/deploy-prep-02/base.log)和验收版本一致。两份候选第一父提交均为对应 dev，第二父提交分别是已复核的 5cd8575d、a2dfe8e9。保留原工作树和构建目录。对[同一批包](evidence/deploy-prep-02/verify.log)重新计算 SHA-256，后端 9 份文件、前端 128 份文件逐项通过，未重建。
- [回切材料复查](evidence/deploy-prep-02/rollback-web.log)确认 current 仍指向 web-picker-a7b5752c-0101-01，链接设备 64514、inode 655892、ctime 1798802738。按上一版发布清单复读 123 个原始文件均一致，未据此断言额外历史分包已备份。User 和 Gateway 均 active，内网与[公网健康](evidence/deploy-prep-02/health.log)均为 ok。运行二进制和磁盘摘要逐一一致。此处仅验证当前版本，尚未部署候选。
- [分支核查](evidence/deploy-prep-02/permissions.log)显示两仓 dev 均无分支保护，当前账号可推送。两目标为 manual。计划先将 QuantLab 的 dev 从 61fd2330 条件快进到 d31ecca2，再将 QuantLab-FE 的 dev 从 a7b5752c 条件快进到 7259c8c1，完整值以首表为准。仅在明确授权后登记各自意图。每步核对前置版本和外部触发方式，使用精确预期旧值并确认祖先关系，禁止改写历史。任一落点未确认即停，保留已完成仓的回执，禁止跨仓自动回退或重发。
- 合入与生产分开。待合入后再核实实际远端落点、执行侧互斥、备份恢复证明、运行角色与密钥隔离、低峰窗口和延迟预算，按实际版本和尝试取得生产及回退授权。默认关闭重置功能。当前未创建任何操作意图。

### 第二轮决定

2027-01-01 用户原文“确认验收以上两个候选版本，进入 Deploy 发布准备阶段吧”。验收仅覆盖第二轮报告 5cdf94b1e3ecba0f4507c4f1fee730c2a05590e9264812624fb75e3fa1f4aa90 和下列两个原始版本，见 [交接](review.md) 及 [逐仓审批](gates.json)。无合入、生产、开通、回滚或业务数据授权。

## 准备阶段的冒烟计划与限制

仅本地复核与只读查询。未取得实际生产备份、恢复证明、切换前指标及锁内状态。测试中 30 并发 P95 中位数 43.523 → 89.739 ms，需核定生产预算，监测主库、连接池等待和鉴权耗时。历史凭据日志留存情况未查。生产冒烟全部待执行。

核对进程、RPC、内外健康正文、仪表盘、登录刷新和退出、权限拒绝、策略默认关闭、日志脱敏。验证首页、训练、策略、回测、管理页和设密深链刷新、分包 MIME、旧标签、手机布局、策略版本与公式对比。真实重置只在另获授权的专用测试账号验证。异常保留失败和恢复证据，未知先查，禁止重发。成功验证后仅清理本批身份明确的临时项，复核空间与健康，再逐仓封存及归档。

## 整版交付记录（retained-v2 生产交付）

### 定版时的候选与制品

单成员均为 add-admin-password-reset-link。[第三轮复验](test-report.md) 与[制品逐项核验](evidence/deploy-prep-01/verify.log)通过。制品位于本机 /Users/agoxq/.devflow/test-runs/ 下的对应独立导出。验收前两仓 prepare-release 均因缺少决定退出 3。按用户原文登记第三轮决定后，两仓复查均退出 0。策略项已完成独立交付和归档，其旧尝试不属于本项。定版当时无本项操作号、合入落点、生产授权、备份回读、生产回执、恢复或封存。

| 目标 | 构建目录和包 | SHA-256 | 检查 |
| --- | --- | --- | --- |
| 后端 | admin-reset-0101-03-b-final/release/reset-d31ecca2.tar.gz | b0bcc27382c79201900977d41ab3a7382312a9525918d59dceba82463a27c7e7 | [范围](evidence/deploy-prep-01/b-final-check.json) |
| 前端 | admin-reset-0101-03-f-build/web-7259c8c1.tar.gz | 45d017f529087b80f6d90dc6f6f813a128fdf4c2b990e178397f74df31253bfc | [范围](evidence/deploy-prep-01/f-final-check.json) |

### 第二轮历史 · 原组合禁止发布

- 后端 H abfdaf0a3f734cb3a38ae0085b2acb0967fce8bc，R 1fc41818c501cc406313a3dae55c4c150716156aaedadc5d8ebcafddd788d95b，单成员本项。release/reset-abfdaf0a.tar.gz 的 SHA-256 为 08b4fdbb9fabeb5a98780591a2b4b2594f0838effed6c46adee932e28776df5d。
- 原前端 H 72e25dc3ee0fec581de718e9aac0566884a21e1c，R 05e5cdea71896f2fff8eaea898e699a1af999352e14d28b217956aa6f6ad2301，单成员本项。web-72e25dc3.tar.gz 的 SHA-256 为 165b9a74df0176d6e837f89aae237fe951a30a6a5e9898f7bfaff06d2c8ed300。仅留证，禁止发布。[原包复查](evidence/deploy-prep-01/recheck.log)。
- 本项无合入落点、operationId、生产尝试、回执、恢复或封存。19:21 [后端无待发](evidence/deploy-prep-01/b-state.json)，[前端策略项已合入待发](evidence/deploy-prep-01/f-state.json)。


## 2027-01-01 · 合入及上线授权

用户原文“确认授权将后端 d31ecca2、前端 7259c8c1 合入各自的 dev 分支，并且在合并后上线”。对应第三轮批准的两个完整候选、清单和同一批制品，目标 prod/quantlab.wang/backend、prod/quantlab.wang/web。先以 merge-reset-d31ecca2-0101-01 和 merge-reset-7259c8c1-0101-01 按期望旧值分别快进 dev。复读两个落点后再按已确认的默认关闭方案执行生产准入。未授权开通、签发真实链接或恢复历史密码数据。

### 2027-01-01 · 已合入待部署

后端前两次尝试分别因本地 refspec 展开及默认凭据助手失败，查询远端均未更新，已记[未执行 1](evidence/deploy-01/b-not-executed.json)和[未执行 2](evidence/deploy-01/b-not-executed2.json)。按认证账号走普通 Git 快进，临时 pre-push 同时核对旧值、新值和祖先。merge-reset-d31ecca2-0101-03 [后端回执](evidence/deploy-01/b-merged.json)、merge-reset-7259c8c1-0101-01 [前端回执](evidence/deploy-01/f-merged.json)均为验收的原始完整提交。[重新拉取](evidence/deploy-01/post-sync.log)及[实测基线](evidence/deploy-01/post-base.log)一致。

生产尝试仅限 [reset-d31ecca2-0101-01](evidence/deploy-01/b-prod.json) 和 [web-reset-7259c8c1-0101-01](evidence/deploy-01/f-prod.json)。按上方授权绑定本次同包、原始目标和默认关闭的交付方案。使用远端三把互斥锁。备份路径 /opt/quantlab/backups/reset-d31ecca2-0101-01，清单 SHA-256 12aab7232f2c5c0035520b7b88eec860d4e908870a5688f49be6e2c285f2cf85。备份及角色定义留在受限主机，未导出角色口令。首次隔离恢复缺角色，补齐后发现监控库依赖，按实测加载 monitor 后完整恢复、读写、增量迁移及角色验证[通过](evidence/deploy-01/restore4.log)。保留旧二进制、13 个原文件及 Web 2052 文件清单。未授权恢复历史业务数据。运行角色由原超级用户切换至专用受限角色，关闭运行时自动迁移，进程与库内开关均保持关闭。

## 执行结果与冒烟验证

2027-01-01 北京时间 19:55:28 生产成功，未回切。新版本已替代两个目标的原基线，默认关闭重置功能。两仓 dev 已分别读回 d31ecca24af1397c0425de6a2261efa48165fc79 和 7259c8c1469c9649bce7efe3b765df0f7748489b。本次合并未带入共享目录编辑。

| 目标 | 生产检查与意图 | 结果 |
| --- | --- | --- |
| 后端 | [锁内检查](evidence/deploy-01/b-locked-prod.json) · [reset-d31ecca2-0101-01](evidence/deploy-01/b-deploy-begin.json) | [成功](evidence/deploy-01/b-delivered.json)，User 与 Gateway 运行摘要和包内一致 |
| Web | [锁内检查](evidence/deploy-01/f-locked-prod.json) · [web-reset-7259c8c1-0101-01](evidence/deploy-01/f-deploy-begin.json) | [成功](evidence/deploy-01/f-delivered.json)，current 指向 /var/www/quantlab/releases/web-reset-7259c8c1-0101-01 |

- [锁内复拉](evidence/deploy-01/locked.log)和[切换前检查](evidence/deploy-01/pre-switch.log)确认两仓落点。生产持有安装、发布、公式三把互斥锁，复验旧生产修订与备份清单。流式收包在内存逐文件核对。事务迁移成功，角色登录和权限校验通过，User 运行连接不再使用超级用户，自动迁移关闭。仅增加专用代理路由。19:55:16 User 就绪，19:55:17 Gateway 就绪，19:55:18 Web 完成原子切换。无数据回退或历史口令恢复。
- [执行日志](evidence/deploy-01/execute.log)记录内部 CheckSession 合成无效身份被拒、首页指标、网关、HTTPS 管理与公开重置接口均按关闭预期返回 503。旧标签可加载懒加载路由，重置空链接在桌面与 320 宽移动端直达、刷新均无 API 调用，响应头、首页资源摘要、JS 和 CSS MIME、登录与深链、游客跳转和公开策略竞技场均通过。未使用真实账号验证签发或修改密码。重置私有通道、开通和日常清理任务仍需启用前单独核实。历史凭据日志与生产压测不在本次验证内。
- 本机 driver.py 最后按行首查找 SUCCESS，实际行以时间开头，因而整体退出 1。未重新部署。重新持锁[读回](evidence/deploy-01/confirmed.log)原服务器 /opt/quantlab/backups/reset-d31ecca2-0101-01/receipt.json，SHA-256 为 187d7e77b4841d95260c79901d42ec901ee5be4fe9154ea666e54a1f316f21a4。两个原始尝试、提交与包完全匹配，实际进程、受限连接、会话校验、关闭策略、Nginx、公开健康及站点再次通过。两服务自动重启次数为 0，本次检查期内无错误优先级日志或失败单元。按原操作号 recover 记录成功。后续操作不得原样重跑本批脚本。
- 清理复查在同一生产主机根文件系统完成。无落盘上传包或解压临时目录，正式 Web 目录含 2134 个文件，保留原目录 2052 个文件。本次产生的四个原子替换文件及一个临时链接的路径、设备与 inode 见执行日志，重命名后原临时路径均已消失。验证成功时可用 19417948160 字节，清理复查后 19417829376 字节。恢复演练用无网络临时容器自动移除，正式目录、受限备份和验收制品保留。无遗留临时项。
- [归档前同步](evidence/deploy-01/archive-fetch.log)两仓代码已在 dev，不重推。封存后仅在规格主仓归档，独立目录以最新后端 dev 为父提交，仅提交本项归档和 admin-password-reset-link 正式规格。推送并重新拉取验证后仅释放本项占用，保留工作树。远端归档提交以实际 Git 历史为准。
