# 统一公式管理 · 02 批次上线记录

**2026-12-31 北京时间 00:41:46 主站前端切至 `d7c0a1dd`，00:57:09 验证完成，未回滚。** [公网公式库](https://quantlab.wang/formulas) · [生产回执](evidence/production02/deployed.json) · [服务器复核](evidence/production02/readback.txt) · [交付台账](evidence/production02/delivered.json)

## 发布与回滚边界

- 用户原话“确认授权 02 批次重新上线 d7c0a1dd 版本，出现异常按原方案回滚。”对应[审批记录](review.md)、[02 批次计划](release-before-02.md)与[生产输入](evidence/production02/deploy.json)。操作号和尝试均为 `personal-formulas-d7c0a1dd-02`，主站 prod/quantlab.wang/web，唯一成员 unify-personal-formulas。已按原验收清单 868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6 交付原包，SHA-256 为 `0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586`。
- [初次核对](evidence/production02/baseline.txt)发现一次等待请求时的 SSL 读取错误。公网证书校验通过，等到[连续 15 分钟无错误](evidence/production02/window.txt)后再进入生产。[最后复核](evidence/production02/last.txt)主仓 dev 保持 c7dd3e316db78b1d10e28fb6546c3c2764d2ac55，前端 dev 保持 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267，未重复合入。生产仍为 246c95518a66d9568f3b8a589d6cc3a20efabb9e 的 web-feedback-246c9551-01@64514-2524947，离下一次行情维护还有 2,024 秒。无并发操作、数据库阻塞或告警。
- [本机演练](evidence/production02/sim.txt)和[生产检查](evidence/production02/production-ok.json)通过。[执行日志](evidence/production02/run.jsonl)中锁内两次核对主干、授权与原站。00:41:40 完成独立备份并验证 1,541 项，00:41:41 校验原包与新旧两份各 1,603 项清单，00:41:46 原子替换入口，无需额外等待。无后端部署、配置变更、数据库迁移或真实用户数据操作。
- 现网修订 personal-formulas-d7c0a1dd-02@64514-2621441，清单 `67bd5eee8b1816b8b8ff1f9839a01849bfa1adfc2a3d69c7434ec4617ba37a37`。独立备份 /opt/quantlab/backups/personal-formulas-d7c0a1dd-02/web。回切目录 /var/www/quantlab/releases/personal-formulas-d7c0a1dd-02-back，清单 `777d7bf2fae6884c039a15943f2ad9240f3b12849a5e3d2f0fee5a2f9613e0e8`。旧站与新分包均保留。观察期未触发回切，后续操作须再核实实际修订与授权。静态备份不含浏览器数据，无法恢复用户主动确认的删除。

## 实际验证

|切换后|路由、网关及游客访问|隔离公式样本|
|---|---|---|
|首轮|[通过](evidence/production02/at0-routes.txt)|[通过](evidence/production02/at0-formula.txt)|
|5 分钟|[通过](evidence/production02/at5-routes.txt)|[通过](evidence/production02/at5-formula.txt)|
|15 分钟|[通过](evidence/production02/at15-routes.txt)|[通过](evidence/production02/at15-formula.txt)|

三轮均使用生产静态资源及合成账号与数据，业务接口在浏览器内拦截。5 条云端加 2 条本地共 7 条。本地筛选、同名选择、试算和训练请求、策略预览均通过。取消删除零写入，确认仅更新本机共享存储一次，刷新未复现，个人暂存原文不变，同名云端仍可使用。未调用真实训练或生产公式写接口。旧页可继续加载旧选股与策略分包，重新访问个人库后可见共享记录。用户应保存未完成的编辑并刷新其他标签页，同一浏览器下本机共享项仍跨账号可见。

观察共 923 秒。源站和公网入口均为 `9532f1d0b89d67e334b0857e93f44beecedcc54cf8f5b8b24884dd1b78a423ab`，关键 API、资源响应类型与摘要通过。回执计数 936 次请求，资源 404、5xx、Nginx 错误及告警均为零。回执 SHA-256 为 `ddda6fead3bce0bb52c0788947baaf5b21cc9be7847d1d2695d21ffa3ff720d2`。原测试报告披露的 3 项既有脚本失败保留，未计作本次通过。

## 清理和交接

- 服务器锁内仅移除 /opt/quantlab/.stage-personal-formulas-d7c0a1dd-02 及其中的上传包。设备 64514，目录 inode 142985，包 inode 146140。站点和备份所在文件系统可用字节从 29,528,694,784 到 29,530,087,424。临时链接与暂存目录均已消失，复验通过。
- [本地清理](evidence/production02/cleanup.txt)仅移除 02 的两份独立模拟目录，设备 16777234，可用字节从 29,187,952,640 到 29,280,452,608。原始验收制品、工作树、01 批次备份与排障材料保留。
- [最终远端核对](evidence/production02/finish-baseline.txt)前端 dev 已是交付提交。台账和变更副本已核对。规格主仓仅提交本项归档与 personal-formula-sources 正式规格，推送验证后释放本项绑定。

---

# 以下为 01 批次及 02 授权前的历史记录

**2026-12-31 00:14 CST · 01 批次失败，入口未切换。前端 dev 已合入 d7c0a1dd，主站仍为 246c9551。** [批准时的原文](release-v1.md) SHA-256 为 05c03f3640ad819e1d247ebb9155837d06fd0986c5c18004ef6f2fbc6c6d5baf。以下先列实际结果，再保留 12 月 30 日的历史方案及准备状态。

## 01 批次执行结果

- 2026-12-31 用户明确“确认 d7c0a1dd 版本的发布和回滚方案，上线。”对应原方案的主站前端、原包、合入及失败回切。唯一清单和生产范围见 [review.md](review.md) 与 [准入检查](evidence/production/production-ok.json)。
- [行情任务结束](evidence/production/window.txt)后主仓基线保持 c7dd3e31，前端远端仍为 246c9551。首次合入操作 HTTPS 认证失败，Git 和 GitHub 均确认未写入，已按[未执行](evidence/production/merge-none-result.json)结案。改用 GitHub CLI，预演后[再次复核](evidence/production/premerge2.txt)，通过 pre-push 校验服务端旧值，仅快进一次。[读回](evidence/production/merged.txt)为 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267，已 [record](evidence/production/merge-outcome.json)。[合入后复核](evidence/production/postmerge.txt)确认生产仍为原修订。
- [本机演练](evidence/production/sim.txt)验证正常发布和回切控制逻辑。旧页预检首次读取到的分包名对应的摘要缺失，检查脚本已改为直接读取批次清单，[复测通过](evidence/production/tabs-formula-before.txt)。本机试算按钮改用包含图标的可访问名称匹配后通过。均未修改验收包。
- [锁内记录](evidence/production/run.jsonl)显示 00:13:24 取得三把锁，备份前与切换前分别核对两仓基线。00:13:30 独立备份 1,541 项并回读。00:13:31 原包摘要、新站和回切站各 1,603 项清单均通过，实际路径和文件身份见 BACKUP、STAGED。
- 00:13:39 最后一次窗口检查发现行情或回测数据库有 1 个活跃或事务中的客户端会话。脚本要求该计数为零，执行在替换 current 之前停止。没有待执行回测、锁等待或告警。汇总计数不能确定该会话来源，也没有证据表明存在故障。00:15 [补查](evidence/production/aggregate.txt)看到行情库仍有活动。没有干预业务连接或服务。
- 00:13:51 [路由和网关](evidence/production/recovery-routes.txt)及[旧版隔离样本](evidence/production/recovery-formula.txt)复验通过。00:14:18 [再次读回](evidence/production/after-stop.txt)确认 current 链接 64514/674250、旧目录 64514/2524947、全站清单及公网入口相同。最近 15 分钟 586 次请求，资源 404、5xx、Nginx 错误均为零。原站未更换，切换和回切均为 0 次。**新版线上专项与 15 分钟观察未执行。**
- 原主机 /opt/quantlab/backups/personal-formulas-d7c0a1dd-01/recovery.json 的 SHA-256 为 c7fb16f7430fc8d4283979f263f33d0cec7476173f3abd5ae5caabea40c04c65，无成功回执。已登记[失败](evidence/production/failed-result.json)和[原站复验通过](evidence/production/recovered-result.json)，[状态](evidence/production/status-result.json)为已合入待发。按失败流程保留本批备份、暂存包、两个静态目录、演练材料和工作树，不清理、不封存、不归档。

## 02 批次建议，待单独授权

- [拟用输入](evidence/production/next.json)仅适用于同一清单、原版本修订、目标及已验收原包。跳过已完成的合入。新操作号和尝试均为 `personal-formulas-d7c0a1dd-02`，计划将原方案所有本批新建路径的末尾 01 改成 02，保留上一尝试的材料。原站目录及其回执不变。新路径在 00:14 核对时未占用，执行前重新确认。
- 先重新核验无待处理操作、主干、实际生产修订、权限、原件、30 分钟维护窗口和告警。避开行情维护和每刻钟的广度计算。锁内仅当唯一未满足条件为短时数据库活动时允许等待最多 60 秒，重新检查全部条件，仍忙则在切换前停止。其余停止条件和校验标准不变。不得中止业务会话。另建独立备份，使用原包和相同清单。切换后 0、5、15 分钟验证以及异常回切均沿用原方案。
- [等待逻辑草案](evidence/production/wait-window.py)的[本机模拟](evidence/production/wait-test.txt)通过 9 个场景，包括活动消退、超时、告警、锁等待和回测占用。尚未用于生产。FLOW.md 要求新尝试取得新授权。01 的授权不覆盖 02。不得重复合入、重发原尝试或将旧审批移作新批次使用。

---

## 以下为 2026-12-30 的准备记录，非当前状态

**建议只更新主站前端。** 在非交易时段安排至少 30 分钟无并发发布的窗口，切换后观察 15 分钟。使用已验收的原包，提前准备好正反两个静态目录，原子切换入口。预计无计划停机。后端、数据库、网关配置和定时任务均保持不变。

**用户数据边界。** 页面直接读取原有两种本地存储，不批量迁移、清空或自动上传。原来的本机共享公式仍由同一浏览器配置下的账号共用，个人暂存继续按原账号可见。回滚后旧版“我的公式”可能再次看不到共享项，存储原文仍在。**前端回滚无法恢复用户已确认删除的本地公式，也不会撤销用户主动创建的云端副本。** 服务器静态备份不含用户浏览器数据。

## 版本与目标环境

|核对项|结果|
|---|---|
|主站|[QuantLab](https://quantlab.wang) · prod/quantlab.wang/web · QuantLab-FE · 手工发布。执行时显式指定已核实的 QUANTLAB_SERVER 对应 VM-0-11-ubuntu、QUANTLAB_SSH_PORT=22、QUANTLAB_URL=https://quantlab.wang，复核主机密钥|
|当前版本 P 与前端 dev|均为 `246c95518a66d9568f3b8a589d6cc3a20efabb9e`，本轮拉取前后不变。线上修订 `web-feedback-246c9551-01@64514-2524947`。源站和公网入口一致，健康检查 ok|
|当前目录|/var/www/quantlab/current 指向 /var/www/quantlab/releases/web-feedback-246c9551-01。现网 1,541 个静态文件，无符号链接。准备时站点与备份所在文件系统可用约 29.8 GB|
|候选 H|[整版清单](evidence/test/out-freeze.json) `d7c0a1dd87a2839f6e50d3b40f1e49118a73f267`，第一父提交为 P。只涉及个人公式库、选股、试算、训练、策略编辑和原有社区公式回退|
|规格主仓|QuantLab dev 拉取前后均为 `c7dd3e316db78b1d10e28fb6546c3c2764d2ac55`，仅存规格与证据，不交付后端|
|唯一交付包|[构建运行](evidence/test/runs.json) `8f147d868944479c8e5442b40576497e` 根目录下的 `quantlab-fe-d7c0a1dd.tar.gz`，1,386,944 字节。SHA-256 为 `0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586`|
|准备验证|[验收报告](test-report.md)中四项要求通过，三项既有脚本失败及独立复测结论保留。[本次预检](evidence/release/methods.md)两个 shell 脚本语法、Lint、公式检查 3/3、构建检查 4/4 通过，复建结果与原包 117 个静态文件一致|

### 核对切换和回切目标

以 `/var/www/quantlab/releases/` 为根。拟用批次 `personal-formulas-d7c0a1dd-01`。以下新目录、回切目录和备份位置在准备时均未占用，尚未在生产创建。

|状态|目录和文件数|逐文件清单 SHA-256|
|---|---|---|
|[当前](evidence/release/live.sha256)|web-feedback-246c9551-01，1,541 项|`8cc0590083a7b8b382307ca6b36cee8bcc3221a6a6b06e1a67118b6d5165baef`|
|[拟上线](evidence/release/publish.sha256)|personal-formulas-d7c0a1dd-01，原包 117 项加历史资源 1,486 项，共 1,603 项|`67bd5eee8b1816b8b8ff1f9839a01849bfa1adfc2a3d69c7434ec4617ba37a37`|
|[拟回切](evidence/release/rollback.sha256)|personal-formulas-d7c0a1dd-01-back，原站 1,541 项加新版资源 62 项，共 1,603 项|`777d7bf2fae6884c039a15943f2ad9240f3b12849a5e3d2f0fee5a2f9613e0e8`|

[本地演练](evidence/release/rehearsal.txt)中，新旧标签页在两个方向都能加载对应版本的选股分包。旧版、新版、回切旧版、再次进入新版分别显示 2、3、2、3 条同名样本，两种本地存储均无写入。回切后仍运行的新版标签页需刷新才会使用旧版。建议切换或回切时提示用户先保留未保存的编辑，刷新其他同站标签页后再编辑或删除，减少旧页并发覆盖风险。

## 发布步骤及回滚条件

### 1. 合入与上线分别确认

1. 先审本方案。另获明确合入许可后，复读两仓 dev、现网、目标台账、候选及分支保护。当前前端 dev 无分支保护，当前凭据有推送能力，未使用写权限。若主干或线上修订变化，停止沿用本计划，先核对新基线和整版范围，必要时重新试合、测试与验收。
2. 按 retained-v2 为合入单独登记 begin，拟用操作号 `merge-personal-formulas-d7c0a1dd-01`。仅允许从精确 P 条件快进到 H，禁止强推。读回远端落点等于 H 后 record 为 merged，保留“已合入待发布”。合入不会自动切换主站。落点不符或结果不明先查原操作。
3. 合入后复核 dev 仍为 H、生产仍为 P 和原修订。按实际生产、原包与回滚边界获取生产审批范围，另行取得明确授权，覆盖指定批次和失败时的回滚。production 检查通过后才登记 deploy 意图。生产 operationId 与 attempt 均拟为 `personal-formulas-d7c0a1dd-01`。任何未决尝试先查询，不重复发起。

### 2. 锁内复核和备份

- 再次拉取并核对两个仓库，锁定本轮基线。核实非交易窗口、主站无发布或行情维护冲突、无异常告警。执行端依次取得安装、发布和公式发布互斥锁，沿用上版锁路径 `/run/quantlab-install.lock`、`/run/quantlab-release.lock`、`/run/lock/quantlab-formula-release.lock`。锁内再次核对两仓 check-baseline.sh、操作号、权限、主站真实链接、设备号和 inode、静态摘要、Nginx 配置、nginx -t、磁盘空间和各批次路径。任一不符暂停。
- 在 `/opt/quantlab/backups/personal-formulas-d7c0a1dd-01/` 创建受限的独立备份，保存旧链接目标、完整 web 副本、旧回执、配置及清单。逐文件核对备份内容与当前站点相同，核实备份独立可读，可从中还原旧入口。校验失败不得切换。操作期间记录本批临时路径、主机和设备号、inode。

### 3. 原包切换

- 仓库默认 sync-web.sh 会重新构建，且只按两个路由判断自动回切。**采用上次独立前端发布的原包校验及原子切换方式。** 执行前须审核针对本批的执行脚本、互斥和回切条件。不得直接重跑上批脚本或拿重建包替换验收包。无法保证同包时暂停。
- 原包上传至本批专属 `/opt/quantlab/.stage-personal-formulas-d7c0a1dd-01`，解包前后核对大小、摘要、路径及文件类型。新目录仅补入缺少的旧 assets。回切目录从备份生成，仅补入缺少的新版 assets。逐项比对两份预期清单，拒绝同名异内容资源。复读 current 仍是 P 后，在同目录创建临时软链接并用 `mv -Tf` 原子替换 current。保留原始旧目录，保持互斥直至验证或恢复完成。

### 4. 冒烟与观察

切换后立即、5 分钟、15 分钟分别核对。建议由同一发布执行方全程记录结果。

|范围|成功标准|
|---|---|
|主站与网关|确认源站和公网的新入口 SHA-256 为 `9532f1d0b89d67e334b0857e93f44beecedcc54cf8f5b8b24884dd1b78a423ab`。执行 verify-web.sh 并检查 /healthz 的 JSON、关键 API、JS/CSS 类型和分包，无白屏、异常跳转或新增资源 404|
|公式与训练|使用隔离浏览器和测试样本直达并刷新 /formulas、/formulas/screener、/formulas/sandbox、/trainings、/strategies/new。5 云端加 2 本地应显示 7 条，筛选本地可见 2 条。核对同名原文、选择、试算和训练请求，不启动真实训练|
|删除与保留|拦截所有业务写请求，只操作合成的本地记录，验证取消零写入、确认只删目标、刷新不复现、同名云端仍可使用，公式服务写请求为零。禁止用真实用户公式测试删除或另存|
|旧页与运行状态|发布前已打开的标签页可继续加载旧分包，刷新进入新版本。核对控制台、资源失败、5xx、响应时间和现有告警。保留观测数据、实际版本和操作回执|

### 5. 停止条件与回滚

- **尚未切换**时，任一版本、权限、锁、备份或清单检查失败直接停止，保持原站。**切换后**若出现原件改写、误删、意外云端写入、账号内容泄露、同名选错、关键路径不可用、白屏、资源缺失、健康异常或新增持续性错误，立即停止后续发布并按授权回切，无需等满观察期。
- SSH 中断或结果不明时先核对原操作和 current。若已回切则只复验。若指向第三方版本则停止，不覆盖。仅在确认当前仍指向本批新版且回滚授权有效时，在互斥保护下验证备份和 -back 清单，原子切至回切目录，恢复旧版入口并保留新版分包。
- 恢复后验证旧入口 SHA-256 为 `4034da7bafacca61699d70760a10d8daaad85db3a0bc71949ed2b0149b406909`，整站符合回切清单。重复路由、网关和双向标签页检查，记录新修订、恢复时间及用户影响。若有疑似数据问题，提示暂停编辑并刷新页面，保留脱敏证据，不清空浏览器、不回写旧快照、不自动改动云端。
- 回切成功仍记此次发布失败。用 record 和 recover 保留原结果及授权恢复依据，不归档，不自动重试。主干落点与线上版本分别记录。成功批次才按流程清理核实过身份的临时文件，保留正式资源、备份和回执，再封存归档。

## 授权记录

2026-12-30 用户原话“确认验收 d7c0a1dd 版本，进入发布准备阶段，整理一下发布和回滚方案给我确认，暂不上线。” [整版验收依据](review.md)已登记，[发布准备检查](evidence/release/prepare.json)通过。当前只待确认方案。尚无主干合入、生产部署或生产回切授权。

## 执行结果与冒烟验证

**合入 0 次，生产发布 0 次，生产回切 0 次。** 已完成远端和现网只读核对、原包检查、独立复建和本机模拟。未执行 begin、推送、申请生产锁、生产备份、上传、切换或生产发布后冒烟。本次没有新生产回执。

## 整版交付记录

唯一成员 `unify-personal-formulas`，清单 `868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6`。开发提交 `6a05fdbb14df03fb0bf5e129f9d3648b10f75f8f`，试合树 `9073cec5ceca254ac850f70a98b7940147c4ef54`。无其他待发成员或跨仓发布依赖。生产执行端的权限、操作号、实际落点、备份回读、切换与各轮验证需在后续授权后另行登记。

[基线与权限](evidence/release/baseline.txt) · [主机与备份位置](evidence/release/host.txt) · [原包检查](evidence/release/package.txt) · [演练脚本](evidence/release/rehearse.mjs) · [测试结论](test-report.md)
