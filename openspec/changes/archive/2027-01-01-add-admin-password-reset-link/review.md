# 管理员重置密码链接 · 交接记录

- 当前阶段　2027-01-01，Deploy 生产交付成功。后端 d31ecca2、前端 7259c8c1 已合入各自 dev 并上线。
- 阻塞与下一步　发布无阻塞。按下方计划完成封存和归档同步。重置功能按方案关闭，开通前须另行授权并完成权限清单、密钥、socket、审计维护及性能核验。

| 决策 | 状态 | 日期、范围、依据 |
| --- | --- | --- |
| 发起人和交付方式 | 已选定 | 2027-01-01 用户提出“我们做一个管理员重置密码的连接吧”，随后选择“管理员核验本人身份后，一次性复制链接，通过已确认的私密渠道交给用户”和“仅指定的站点管理员 ID 1” |
| 需求 | 已确认 | 2027-01-01 用户原话“确认以上需求，进入技术设计阶段吧”，PRD v1，AC-16.1 至 AC-16.5 共 23 个场景 |
| 技术设计 | 已确认 | 2027-01-01 TD v1，见下方文档摘要 |
| 版本验收、生产 | 第三轮验收通过，已上线 | 仅限文末两份实际交付版本，未开通重置，见 [gates.json](gates.json) |

## 变更与回退历史

2027-01-01 新建管理员辅助恢复需求，保留独立的自助邮件找回变更及其暂缓决定。未生成任何真实链接。

## 证据索引

- [提案](proposal.md)、[需求与验收条件](prd.md)、[行为规格](specs/admin-password-reset-link/spec.md)。2027-01-01 OpenSpec 严格校验通过，5 条要求和 23 个场景名称一致。未执行产品测试。
- 规格主仓 QuantLab，目标 QuantLab 与 QuantLab-FE。两仓 inspect 与独立启动器 ../AiNativeDevFlow/bin/devflow inspect 均选择 retained-v2、6aff86d29d63b9fce0ba5d10b5f851d7bd053126 和 devflow-prd。未绑定工作树。开发前按 FLOW.md 复核基线和占用。
- 初次评审前两仓 check --action td 均仅缺 td，范围 9c5e3538d35f384d51de8630c4fff9a25264c3a1e6460aa71be452915107805f。当时仅有两项选择，未写入审批。

2027-01-01 重新核对上述范围未变，按用户对 PRD v1 的确认仅追加 td 审批。

- 决定索引　PRD v1 · AC-16.1 至 AC-16.5，用户原话“确认以上需求，进入技术设计阶段吧”

## 2027-01-01 · TD v1 交接

两仓 inspect 仍为 retained-v2，TD 选择 .agents/skills/devflow-td/SKILL.md。初次追加决定时索引引用与原话所在行不完全一致，补齐相同引用后双方 check --action td 放行，需求范围和三份上游文件未变。

| 评审文件 | SHA-256 |
| --- | --- |
| [技术方案](design.md) | a0279cfe2b743cf6b5987cd3d7e1bbb7599421427e8f5a5d2f557a699f65e672 |
| [开发任务](tasks.md) | 3d3813f456e1ef1c1ff25eef5d8c99b3d9000fab16077abb72c8e3e904e8fc86 |

- 严格校验通过。脚本对照 23 个规格场景、16 项未勾选任务和 49 个双向对应关系，依赖无环。仅检查设计文档，未做产品测试。
- 两仓 workspace status 均为 unbound，未见 isolation.json、开发代次、已保护提交或运行记录。Coding 预检均因未绑定而停止，尚无可登记的 Coding 范围。没有变更业务代码、权限或生产数据。
- 只读走查 origin/dev 后端 5a7f284e221a84f7d550ac9eaad7042bc234badd、前端 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。用户确认方案与任务后核对最新基线，在专属持久工作树重新 inspect 和 check，复核以上摘要后按实际 scope 记录决定。若设计或范围变化回相应阶段复审。
- 评审重点为 D1 的权限清单、D4 的逐次版本查询、D5 的限流和 90 天审计建议、D6 刷新后重开原消息及 D9 的兼容回退。部署前仍需验证现场与负载假设。

## 2027-01-01 · Coding

用户原话“确认以上技术方案和任务清单，进入 Coding 阶段吧”。上表文档摘要未变。两仓远端 dev 与 TD 记录一致，第一代专属工作树和基线见 [isolation.json](isolation.json)，未带入原目录编辑。按两仓相同的实际范围登记 coding。

### 2027-01-01 · Coding 交接

按 [开发记录](coding.md) 和 [负载数据](coding-load.csv) 复核第 1 代本地提交。两仓 workspace status 均为 persistent，无暂存、未暂存或非忽略未跟踪源码，无独立 protect 快照和运行记录。前端忽略的 dist、node_modules 未保护。保留两套工作树和原始分支。主仓其他在途内容未带入。未启动整版试合。

reviewed QuantLab 1 b5bc7adc6c21241e88352da4f9c04daae8d21b5c 51dfa6e889117ef4ae5abe3856d0e50b13380c0236752c2c7699559355d7e4d5 逐项核对基线至唯一提交的48个文件，覆盖User协议生成与会话版本、重置事务、受限代理、部署与隔离测试，无合并提交或无关文件。

reviewed QuantLab-FE 1 a2dfe8e9da1cfe406882021ed9c649252891792c 19bf0bd2507134d5a54eecc472999fd716e24114cd5162ae5ec8bb27d600d123 核对80c2bda及a2dfe8e两笔提交的11个文件，覆盖入口拆分、管理与设密页面、跨标签身份修复及浏览器脚本，无依赖或构建产物。

后续测试重点为主干兼容、真实 bcrypt 成本及连接池余量、旧实例排空和完整 HTTPS 代理日志链。30 并发定速读的三轮 P95 中位数由 13.487 ms 增至 22.450 ms。无生产性能预算或现场验证。无 Test 验收或生产授权。

### 2027-01-01 · 首轮 Test

用户原话“确认以上开发结果，进入 Test 阶段吧”，覆盖 b5bc7adc 与 a2dfe8e 的开发交接，不含版本验收。两仓 test 准入通过，首轮冻结 412872c7 与 72e25dc3。[隔离 HTTPS 验证](evidence/test-01/tls_accept-01.log) 发现 User RPC 默认统计日志记录测试口令及刷新凭据。保留失败计数与复现程序，不保存敏感正文。回开发任务 5.1 修复，首轮不得验收。历史需求及 TD 范围不变。

首轮试合目录和导出保留。修复过程见 [Coding 追加记录](coding.md)。前端开发源未变，后端追加一笔，不重写历史。

reviewed QuantLab 1 5cd8575d0c732c4527418aacf3564579655da6dd 04bccc608472da9e175575c6ca381180e085d2e1779362300698f855ac934830 完整差异含 b5bc7adc 和 5cd8575d 共 51 个文件，后一次仅在 User 和 Gateway 装配中加入登录凭据日志保护、共享策略和测试，复现脚本及两次结果保留在主仓。

### 2027-01-01 · Test 第二轮交接

[测试报告](test-report-02.md) SHA-256 5cdf94b1e3ecba0f4507c4f1fee730c2a05590e9264812624fb75e3fa1f4aa90。两仓主干、实际生产修订与冻结前读数一致，候选父提交已核对。未决操作为空。两份清单成员均只有本项。首轮日志缺陷复验通过。30 并发 P95 三轮中位数从 43.523 ms 升至 89.739 ms，存在连接池压力，见报告逐轮数据与测试边界。

| 目标 | 清单 | 候选 | 验收检查 |
| --- | --- | --- | --- |
| prod/quantlab.wang/backend | 1fc41818c501cc406313a3dae55c4c150716156aaedadc5d8ebcafddd788d95b | abfdaf0a3f734cb3a38ae0085b2acb0967fce8bc | [输入](evidence/test-02/b-prepare.json) · [范围](evidence/test-02/b-scope.json) |
| prod/quantlab.wang/web | 05e5cdea71896f2fff8eaea898e699a1af999352e14d28b217956aa6f6ad2301 | 72e25dc3ee0fec581de718e9aac0566884a21e1c | [输入](evidence/test-02/f-prepare.json) · [范围](evidence/test-02/f-scope.json) |

两次预检均以缺 prepare-release 决定退出，未跨越验收门禁。收到明确决定后须复核报告、主干、生产基线、清单和逐仓 scope，再记录实际授权。Test 开始时的确认仅覆盖开发结果。

两仓第 1 代开发树均无未提交源码，前端仅 dist 和 node_modules 为忽略项。没有独立 protect 快照。保留两轮整合现场、测试目录、构建目录及唯一制品，不释放工作树。隔离容器已关闭，未操作生产业务数据。


### 2027-01-01 · Deploy 发布准备与基线复查

用户原文“确认验收以上两个候选版本，进入 Deploy 发布准备阶段吧”。仅登记上表两个 H、清单及第二轮报告的实际验收，逐目标 group 和 scope 见原始预检与 gates.json。未授权合入、生产、开通或对真实账号操作。

[同步前后](evidence/deploy-prep-01/f-sync.log) 前端 dev 已到 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，旧候选不含策略详情与版本对比，基线检查退出 3。19:21 生产仍在 19773991。原前端验收仅作历史保留，停止旧组合发布。依据 retained-v2 和项目约定，正常主干前进保留第 1 代开发树，最新主干上独立试合，禁止将旧批准转给新候选。后端版本和报告未改变，独立核对决定。保留全部原目录。


### 2027-01-01 · 主干与生产前进后的联合复验

策略项已独立上线 a7b5752c，随后后端远端新增归档 61fd2330。两仓原批准只对第二轮版本有效，不再用作本次准入。未修改原决定，没有移用策略项授权。保留第一代工作树、既有报告原件、原制品及全部试合现场。第三轮没有业务实现变更。

[最新报告](test-report.md) SHA-256 7844f4816c7bcd8f6debfee37db2cf354a417bc34a859d7a5406bbb1ec21d0fd。两个目标均为单成员 add-admin-password-reset-link。本次复验交接时尚待用户确认，后续决定见下方。[发布准备及回滚](release.md) 已随实测基线更新。

| 仓库 | 整版清单 | 候选 | 决定范围 |
| --- | --- | --- | --- |
| QuantLab | 5cd3b3c061ec9b04887444518ef7de2cb3b0d55e3fcfa82070b3da0d2f3db5ff | d31ecca24af1397c0425de6a2261efa48165fc79 | [输入](evidence/deploy-prep-01/b-final-input.json) · [范围](evidence/deploy-prep-01/b-final-check.json) |
| QuantLab-FE | 3fa2648cc897871930699f058acd6d445f575bffd17ef1cee09c2367bf021491 | 7259c8c1469c9649bce7efe3b765df0f7748489b | [输入](evidence/deploy-prep-01/f-final-input.json) · [范围](evidence/deploy-prep-01/f-final-check.json) |

两次 prepare-release 均退出 3，仅缺上述版本验收。复核用户原话与 scope 后才能登记，合入权限和生产授权单独核实。未执行 begin、合入、生产操作或封存。


### 2027-01-01 · 第三轮验收与 Deploy 发布准备

用户原文“确认验收后端 d31ecca2、前端 7259c8c1，继续 Deploy 发布准备吧”。对应上表完整提交、清单和第三轮报告。复查报告 SHA-256、两仓父提交、生产修订、测试导出和构建导出均一致。逐仓比较原始预检与本次[后端](evidence/deploy-prep-02/b-before.json)、[前端](evidence/deploy-prep-02/f-before.json)复查结果，group 和 scope 完全一致。保留历史审批，仅追加两个目标的 prepare-release 决定。未取得主干写入、生产执行、回滚或功能启用授权。

[后端检查](evidence/deploy-prep-02/b-approved.json)和[前端检查](evidence/deploy-prep-02/f-approved.json)均退出 0，未决尝试为空。两仓[后端绑定](evidence/deploy-prep-02/b-workspace.json)和[前端绑定](evidence/deploy-prep-02/f-workspace.json)仍为第一代，保留现有全部现场。见[发布准备与合入顺序](release.md)。下一步仅在取得授权后按预期旧值条件合入两仓 dev，复读实际落点并保留回执。生产备份与恢复验证尚未执行，不进入生产或封存。


## 2027-01-01 · 合入及上线授权

用户原文“确认授权将后端 d31ecca2、前端 7259c8c1 合入各自的 dev 分支，并且在合并后上线”。对应第三轮批准的两个完整候选、清单和同一批制品，目标 prod/quantlab.wang/backend、prod/quantlab.wang/web。先以 merge-reset-d31ecca2-0101-01 和 merge-reset-7259c8c1-0101-01 按期望旧值分别快进 dev。复读两个落点后再按已确认的默认关闭方案执行生产准入。未授权开通、签发真实链接或恢复历史密码数据。

### 2027-01-01 · 已合入待部署

后端前两次尝试分别因本地 refspec 展开及默认凭据助手失败，查询远端均未更新，已记[未执行 1](evidence/deploy-01/b-not-executed.json)和[未执行 2](evidence/deploy-01/b-not-executed2.json)。按认证账号走普通 Git 快进，临时 pre-push 同时核对旧值、新值和祖先。merge-reset-d31ecca2-0101-03 [后端回执](evidence/deploy-01/b-merged.json)、merge-reset-7259c8c1-0101-01 [前端回执](evidence/deploy-01/f-merged.json)均为验收的原始完整提交。[重新拉取](evidence/deploy-01/post-sync.log)及[实测基线](evidence/deploy-01/post-base.log)一致。

生产尝试仅限 [reset-d31ecca2-0101-01](evidence/deploy-01/b-prod.json) 和 [web-reset-7259c8c1-0101-01](evidence/deploy-01/f-prod.json)。按上方授权绑定本次同包、原始目标和默认关闭的交付方案。使用远端三把互斥锁。备份路径 /opt/quantlab/backups/reset-d31ecca2-0101-01，清单 SHA-256 12aab7232f2c5c0035520b7b88eec860d4e908870a5688f49be6e2c285f2cf85。备份及角色定义留在受限主机，未导出角色口令。首次隔离恢复缺角色，补齐后发现监控库依赖，按实测加载 monitor 后完整恢复、读写、增量迁移及角色验证[通过](evidence/deploy-01/restore4.log)。保留旧二进制、13 个原文件及 Web 2052 文件清单。未授权恢复历史业务数据。运行角色由原超级用户切换至专用受限角色，关闭运行时自动迁移，进程与库内开关均保持关闭。

### 2027-01-01 · 生产交付完成

北京时间 19:55 完成 quantlab.wang 双仓上线。见[发布记录](release.md)、[后端回执](evidence/deploy-01/b-delivered.json)和[前端回执](evidence/deploy-01/f-delivered.json)。执行端验证成功，客户端未正确解析带时间戳的成功行，按原始回执复查并补记，未重发。没有签发实际链接或执行账号重置。功能开关按计划保持关闭，认证会话校验已部署。封存结果以 archive-seals.json 为准，远端规格提交另以归档目录所在提交核实。保留第一代工作树及历史材料。
