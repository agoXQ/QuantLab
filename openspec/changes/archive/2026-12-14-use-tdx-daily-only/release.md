# 通达信单口径 Deploy v1 发布准备

2026-12-14，上海时间。用户确认 [Test v1](test-report.md) 和 [前端验收](test-report-frontend.md)，同意保留 6 条失败回测并标明无法重算原因。**未授权生产发布，未切换或迁移生产。** 本次仅准备定向联合包。生产内只读复核、创建私有备份和隔离演练已完成。

## 两仓共同制品

| 仓库 | Git 基线 | 在基线上叠加的 Test v1 输入 |
|---|---|---|
| QuantLab | 39087a2f6c3a6c6482e6b69c84cd0521c2e985ab | [67 项](test-evidence/QuantLab.sha256)，清单 SHA-256 前缀 f321296843c42e6c |
| QuantLab-FE | 2b4e3bf78eb15ec74cc23586cfb1a9eb6f1718fa | [23 项](test-evidence/QuantLab-FE.sha256)，清单 SHA-256 前缀 832b09b051693e98 |

两仓含未提交内容，已对工作区及隔离构建目录逐项复核含删除项。单独检出 HEAD 不能复现，排除并行形态选股变更。联合包位于主仓本机 Git 忽略目录 `bin/tdx-only-v1-9fdd4c98.tar.gz`，权限 600，87,655,674 字节。SHA-256 为 `9fdd4c98b8aa1fcfb0954aab5b9fd690ead493e24f83c81af2d72d11e205c5d3`。[包内清单](release-evidence/SHA256SUMS) SHA-256 为 `4e7f44be878c231da66cabfdac435714274a5f7f9b5407d0f94a9d014a7834a7`。另目录解包逐项核验 75/75，目录比较一致。完整包未上传。

- Go 1.25.0，linux/amd64，CGO_ENABLED=0，-trimpath，-ldflags '-s -w'。formula、strategy、backtest、gateway 四服务及独立 formula-profile-migrate。SQL 取自两库启动迁移的 SET DEFAULT 和 backtest/migrations/0002_daily_replay.sql。无配置、令牌、行情同步命令或其他服务。
- Node 24.11.1 / npm 11.6.2。隔离 npm ci --offline、lint、test:formula 3/3、build、两发布脚本语法检查通过。web 全目录与 Test v1 dist 一致。入口引用齐全，同源 /api/v1，未检出所查本机 API 地址或私钥模式。index.html SHA-256 为 1261450fae69429f7da9d540d371b7bafacbd643e4d968da729622955dd2fea8。

## 原环境复核

沿用上次的 QUANTLAB_SERVER=43.139.151.228、QUANTLAB_SSH_PORT=22、QUANTLAB_URL=http://43.139.151.228，Ubuntu x86_64。12:20 至 12:23 复核，备份后可用磁盘约 20 GiB，内存约 2.4 GiB。12 个 quantlab@ 服务运行，7 个定时器，nginx -t 通过，80、8000 和站点 healthz 均 200，dashboard/metrics 返回成功且含 today_backtests。/var/www/quantlab/current 仍指向 /var/www/quantlab/releases/release-formula-tdx-v2-12ac23bc。

使用[只读查询](release-evidence/check.sql)，逐库只读事务，语句限时 8 秒，锁等待 1 秒。在原机内存中将相同输入分别交给旧基线默认口径和候选默认口径的[编译器](release-evidence/compare.go.txt)，低权限执行，按[规则位置汇总](release-evidence/tally.py)，仅返回计数。[工具校验](release-evidence/check.sha)。旧基线为源码重建，未调用线上写接口。逐条各规则错误码差异 0，编译成功不代表数据可用或计算结果一致。

| 旧口径对象 | 两版通过 | 两版相同的失败 | 隔离迁移后 |
|---|---:|---|---|
| 保存公式 | 6/6 | 无 | 6 条单口径，错误 0 |
| 当前策略版本 | 1/4 | 主公式未知变量 1001 两条、类型错误 1004 一条 | 4 条单口径，3 条有 validation_error，保留原文，修正前不能执行 |
| 历史失败回测 | 1/6 | 主公式 1001 两条、1004 三条 | 6 条原任务保留，6 条 snapshot_unverifiable，0 个目标任务 |

六个可选规则均无额外编译失败。按[原盘点](production-inventory.md)，全部失败任务缺乏可验证原快照，含编译成功的 1 条。重算比例 0/6，成功报告总数为零。禁止用当前数据补造归档。12:22 生产三表仍为 6、4、6 条旧口径，无新迁移账本。

## 备份与实测

原机私有目录 `/opt/quantlab/backups/tdx-only-20261214.JhwGC0zV`，700，以下文件 600。11:48:39 开始，11:52:34 校验完成，12:20 再次逐项校验通过。SHA256SUMS 的 SHA-256 为 54e37ea2a46e97fe62f63028ee350fcab26f81510fe6330049069fb3a5966240。初次 runtime.tar.gz 漏收 systemd 文件，作废，保留错误记录。仅使用下表的修正版，其中包含旧程序、配置、环境密钥、单元、Nginx 与 Web。另有 web.path、services、units、timers。备份仅在原机，严禁提交。

| 文件 | SHA-256 |
|---|---|
| rollback.tar.gz | d9e23eb206441bb93146220051315cb8946cce022b5e41d566374d5d68d4de0f |
| formula.dump | bcdc6046d7cb6ca96e91f6656fd000432394fb3393262e98d34324c6c5e57b0f |
| strategy.dump | 4fe619e1cc842dc5cfd9bf8eafb47439a5077cdf46d7de380581f575408f39b7 |
| backtest.dump | c0047e4179e5b3e70399ec06cdbfc92d5268e6a1a8d7e62fd2e52fa5cd1067eb |
| market_data.dump | 62bbf0368712f189f7a237567787c0d66ad1294fee2f3bfbe580f17201761610 |

四库 pg_dump 自定义格式，pg_restore 列目录并全量解码，行情库未整库恢复，本次不写该库。三业务库实还原至原机同镜像 PostgreSQL 16 临时容器，无网络、内存盘、384 MiB、0.6 CPU。使用包内 SQL 和同摘要工具两轮执行。首轮结果见表，重跑无重复关联，三表扣除口径后全字段摘要不变。另起副本再次还原、迁移、按账本回退，三表按 id 排序的整行摘要和原默认值全部一致，增量空表保留。容器均已销毁。校验工具留在原机私有目录 /opt/quantlab/.tdx-check.Lf1bcezU，未安装至服务目录。一次校验结束时相对路径权限收尾报错，已用绝对路径恢复并核对两个目录权限 700。

## 获授权后执行的顺序

1. 等待明确两仓同包摘要、原环境、切换时间和上述三条策略现状的生产决定。建议预约 30 分钟维护窗口，预留末 10 分钟回切，实际以冻结复核和授权为准。重查两仓 production 门禁、输入清单、旧版本、空间、健康与并行任务。只传同一精确包，远端私有目录验包及逐文件校验。禁止使用会重建或改写基础设施的全量脚本，禁止二次切换 Web。
2. 维护页阻断外部写入和旧标签请求，暂停相关调度、试算与认领，排空在途工作，记录队列、消费位置、主键边界、原默认值和账本状态。停止相关旧服务。重新核对状态分布、编译、快照和三库计数。逐库准备阶段备份无跨库一致性保证，冻结后另存三库和运行态最终备份并验证。任何新增记录、积压、备份异常或范围漂移均先暂停。
3. 仅在冻结后，按 formula、strategy、backtest 顺序对各自 quantlab_ 同名库事务执行 sql/同名.sql。前两项设置默认值，第三项增量建表并设置默认值。每库独立注入 QUANTLAB_PROFILE_MIGRATION_DSN，先只读核数，再调用 bin/formula-profile-migrate，-entity 依次为 saved_formula、strategy_version、backtest_job，-batch-size 200 -apply。不得传入替代归档。逐批检查事务时长、锁等待、账本、原文、权限、任务关联和队列。只允许上表分布，重跑应无新增，重算并发上限 1，本批应无重算。
4. 保留旧文件，按原属主及服务可执行权限原子安装四个程序，工具不作为服务。依次启动 formula、strategy、backtest、gateway，检查单元、RPC、健康、日志、metrics、159 函数目录、旧显式口径拒绝、试算、权限和历史详情。核验 3 条诊断、6 条原记录和无法重算原因。失败即停，禁止混跑。
5. Web 新目录 /var/www/quantlab/releases/tdx-only-v1-9fdd4c98，设置 Nginx 可读权限，保留旧哈希资源，原子替换 current。按前端 verify-web.sh 核对入口、静态内容类型、深链、旧标签刷新、搜索补全与保存。写入验证需在授权的测试账户范围内。通过后恢复调度和流量，复查错误率、内存、队列和服务状态。观察至少 10 分钟并记录实际证据。

## 停止与回切

任一校验失败、超窗风险、意外重算或健康异常立即停止扩大范围。放流前在回滚授权内冻结消费者，以本次源 ID 和冻结前账本差集为界，逆序撤回本批无目标的回测关联，再从 strategy、formula 账本 original_profile 恢复原字段并撤回本批账本，逐库恢复原默认 quantlab_v1。核对整行摘要、数量、队列与默认值。保留兼容增量结构。恢复已核验的四个旧程序、旧链接及原调度状态，按依赖顺序启动并重复健康检查。出现新写入、目标任务或无法匹配的记录时禁止机械逆转，保留数据并评估前向修复。任何覆盖式恢复均须另获授权。发布后方可记录实际状态及逐仓归档。

## 2026-12-14 生产执行记录

用户已在本次对话明确授权原环境立即发布两仓联合包 9fdd4c98…c5d3，异常策略与失败回测按上表处理。两仓 production 检查均通过。下列实绩更新前面的准备状态。

- 12:27:12 原机收到同一包，整包和包内清单校验通过，旧目录和四服务均与预期相符。旧默认目录 38。只读预检 6、4、6，历史任务全部 FAILED，未发现运行中的专项维护服务。无待认领任务，无队列游标调整，7 个无关 timer 保持原状。
- 12:28:00 Nginx 对外临时返回 503，停止网关及三个业务服务。冻结目录 /opt/quantlab/backups/tdx-9fdd4c98-final 下 prev、nginx.orig、runtime.sha、三库 boundary、before 和自定义格式 dump 已保存。首次远程脚本在逐库备份后输出提前结束，单独复核维护状态、三个文件和 db.sha，编译计数与准备阶段一致。最终备份 SHA-256 如下。
  - formula.dump 8a4cfb0d79a509b3319a82e049dddcb55df2e119b04ed49da273f4ec6d885dab
  - strategy.dump 3a75f69b09ace3b583f5f7fe162d4f3270e2c689a04439e66c5aac7b3146643f
  - backtest.dump c78a552c5a7e6a84c2cc6b8b806bb3293645f6449342565e9be4d3466c27d4d1
- 三库按方案先后执行同包 SQL 和迁移工具。公式 6 条错误 0，策略版本 4 条错误 3，锁定及查询分别 2.54、3.00 ms，事务分别 35.07、11.62 ms。回测 6 条耗时 23.25 ms，目标 0，原因 snapshot_unverifiable 共 6。三表除口径外全字段摘要一致。无覆盖恢复，无新建回测。
- 12:28:40 四服务启动健康，逐一比较在用程序与包内文件相同。默认目录 tdx_daily_v1 共 159，MA 校验通过，旧显式请求返回 FORMULA_PROFILE_RETIRED，REFX 返回 1006。metrics 正常。原子切换至 /var/www/quantlab/releases/tdx-only-v1-9fdd4c98，保留旧静态分包。四个路由入口与候选逐字节一致，入口 JS/CSS 内容及 MIME 通过。
- 12:29:11 已恢复原 Nginx 配置和访问，维护约 71 秒。外部 healthz 正常，12 个服务运行，7 个定时器。指定原 IP 运行 verify-web.sh 五项通过。试算 C>MA(C,5) 返回 tdx_daily_v1、FILTER，未对交易结果作额外断言。Chrome 阻止直接导航 HTTP IP，核验生产 HTTPS 域名 quantlab.wang 的入口摘要相同后通过该域名复验。刷新策略路由成功，回测与训练路由按未登录状态转登录页，无页面异常或静态资源 HTTP 错误。未用真实账户编辑保存、查看私有历史详情，未持有切换前已打开的标签页，未实测旧标签跳转。搜索、补全和保存沿用同包 Test v1 证据。
- 12:29:21 至 12:39:23 共 11 轮观察全部通过。四服务 active，健康、metrics、首页和 159 项目录均正常，非终态回测 0，可用内存 2364–2415 MiB。journalctl 初次不接受 ISO 时间，改用相同起点的 Unix 时间戳复查至 12:39:31，四服务 err 及以上 0 条。两仓发布成功，无回切。

## Git 提交与生产包对账

2026-12-14 发布后将验收清单固化为以下 dev 提交。上文 Git 基线仅表示构建时的父提交。两仓提交消息均记录联合包 SHA-256，本节所在的后续文档提交只补充对应关系，不改变制品。

| 仓库 | 实际发布源码提交 | 独立重建核对 |
|---|---|---|
| QuantLab | `048f09f34eba1517af7a1c9a0e72e54d74b4ade8` | 67 项源码变更及 45 个归档文件、2 份正式规格。4 个服务、1 个迁移工具和 3 份 SQL 逐字节一致 |
| QuantLab-FE | `0dd75c104d227f1405ca983d0887a247cca9368a` | 23 项变更，含口径选择器删除。重建 dist 与候选 web 的 67 个文件及目录结构一致 |

从上述提交分别执行 git archive 后按前述参数重建。与原候选包解包内容比对 75/75 一致，未重新打包替代生产归档。12:41:24 只读复查原机 candidate.tgz 和 SHA256SUMS，摘要与本记录相同。四个服务安装文件及运行进程映像和当前 Web 对应文件均与包内一致。站点额外保留的旧分包不计入候选。二进制、生产数据及密钥不进入 Git。
