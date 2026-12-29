# K 线训练页独立前端发布准备

## 版本与目标环境

2026-12-29，21:03:56 北京时间切换成功，21:04:14 线上验证通过，未触发回切。只更新 https://quantlab.wang 的 Web 静态站点。目标与上次交付回执、已知 SSH 主机和本次 HTTPS 实测相符。候选限定为下表中的原包。无后端服务、数据库、定时任务、账户数据、Nginx 配置或接口变更。

| 核对项 | 结果 |
| --- | --- |
| 站点 | production · `QUANTLAB_URL=https://quantlab.wang` · VM-0-11-ubuntu · `QUANTLAB_SERVER=root@43.139.151.228` · `QUANTLAB_SSH_PORT=22`。执行时须显式指定 |
| QuantLab | 仅规格主仓。远端 agoXQ/QuantLab 的 dev 为 `aa036e76fca6d45c96132a775e932aebd0a2df6d`，不从本地有其他修改的主目录构建 |
| QuantLab-FE | 远端 agoXQ/QuantLab-FE 的 dev 和现网为 `887c01c172367b43256f29e4f1cdbd106b032ba6`。第 2 代隔离分支 `codex/compact-training-workspace-2`，候选 `fc4f1eaf40161d151210ff0f26e128734a96cbf8` |
| 交付来源 | 运行 5 测试，运行 6 构建，均为树 `0697c7d12cab6d41c413956fcbdaeadd57d6beaa`。详见 [isolation.json](isolation.json) 和[本轮复测](test-report.md) |
| 唯一制品 | `/private/tmp/QuantLab-FE-compact-training-workspace-fc4f1ea-1229-build-6/training-fc4f1ea.tar.gz`，1,365,260 字节，SHA-256 为 `b7925ab3257b4efe675dc786e8ce8f9b04a0f51dea35b557972c7b42b4b566b3` |
| 发布批次 | `web-training-fc4f1ea-01`。互斥方式为 mutex |
| 回退点 | `/var/www/quantlab/releases/fund-ranks-d7f5592-887c01c-01`，旧入口 SHA-256 为 `745ccd50ea3baf2be134e235009f092f73b57d16c1a841f4d0598161c09bf4bb` |

### 发布前核对

- 初次同步两仓 dev 前后均为表内值，历史连续。旧候选 be46aaf 基线为 7e7b1b1，未含已上线的资金榜分页，基线与发布准备检查均返回 3。该包停用。按项目指引以 887c01c 创建新一代，保留原目录，顺序迁入 8ea0137 和 be46aaf，补丁未变。无新依赖，生产构建沿用市场宽度开关 `VITE_MARKET_BREADTH=true`。
- 导出前两仓一度因 GitHub TLS 连接中断返回 4。暂停导出，重新 fetch 两仓并执行 check-baseline.sh 均成功，dev 仍为表内版本才重新导出。20:48 复测后再次同步，两仓 old、dev、reviewed 均为各自表内版本，规格仅以远端 dev 核验，前端候选为 fc4f1ea，两份脚本都退出 0。未在主工作树合并、推送或改动并行工作。
- 20:42 已知主机及站点健康核对，Nginx 运行，训练入口 HTTP 200，健康 JSON 为 ok。20:44 和 20:48:52 的生产 current 目标、HTTPS 训练入口及服务器首页摘要相符。旧站 1,125 个文件，无符号链接，清单 SHA-256 为 `80513719b1bd4bbb001bcb81db2eff00bf3b16b2e3ccbb88fd3f0669eea64446`，与上次交付 paginate-fund-rankings 的归档回执相符。20:48:52 文件系统可用 9,194,643,456 字节。生产备份和锁内复核留待授权执行。
- 运行 6 制品及两份 dist 逐文件相符。[包校验](release-evidence/fc4f1ea/package.txt)含 [114 个新文件](release-evidence/fc4f1ea/web.sha256)，增补 1,083 个旧资源后应为 [1,197 项](release-evidence/fc4f1ea/merged.sha256)，清单摘要 `8cbb9c7d3e4cae07315501432a4daae37dd0b65f901aa6ded1eb16b361966257`。同名内容仅 index.html 不同。新入口摘要 `a53b7cc18acdb628663c90fd16d2198f675db32499adfceb92c904fe9ebcbf63`。旧版本本地构建的 113 个文件也逐项核对了历史回执。
- 本机保留运行 5、6，设备 16777234，目录 inode 分别为 36870647、36871152，原包 inode 为 36935551。验收证据和制品保留至归档。无远端临时文件。
- 前端部署与验证脚本均通过 bash -n。sync-web.sh 会重新构建，不保证原包一致，也未实现本批次锁内核验。生产执行限使用同等的原包发布步骤，不能直接运行自动重建脚本。禁止全量部署。

## 发布步骤及回滚条件

1. 取得用户针对本次提交、原包、站点和异常回切的明确授权。与在途的行情日期发布错开。重新 inspect、严格校验并同步两个 dev，验证已核对的版本和原包。按顺序持有 `/run/quantlab-install.lock`、`/run/quantlab-release.lock`，到验证或回切结束再释放。写入前锁内再次执行两仓 check-baseline.sh，核实生产 current、整站清单、入口、空间、nginx -t 和健康。目标工作树以实测映射的完整提交执行 prepare-release 和 production。任一版本前进、门禁未通过或回退点不一致就停止，不能覆盖并行发布。
2. 只在锁内创建本批次独占的受限备份，记录旧链接目标、旧入口、旧站资源清单与可回切副本，核实可读性和摘要。保留旧发布目录。保留旧标签页供验证。将同一原包暂存至独立非公开路径，记录主机、路径、设备号、inode，核对原包 SHA-256，检查路径安全、权限与文件类型。不得重新打包或从预览服务复制。
3. 在同一文件系统的新版本目录按清单展开，逐项验证 114 个文件，保留旧 assets 中缺少的文件，核验合并清单、文件可读性和目录遍历权限。重读 current，仍指向核准的旧版本时以同目录临时软链接和 mv -Tf 原子替换一次。预期无服务重启或计划停机。
4. 先查本机与 HTTPS 首页、训练页和健康 JSON。以显式站点运行 deploy/verify-web.sh，验证策略、回测、访客跳转和公开赛。检查入口、懒加载 JS/CSS 的 HTTP 状态、MIME 和摘要。浏览器验证旧标签页切换、训练深链刷新、控制台、资金分页、日期与市场宽度。用受控数据验证训练双图、四图滚动、读价恢复和交易价隔离，禁止对真实账户下单。
5. 任一关键检查失败立即停下，先重读 current。仍指向本批次且已获回切授权时，复验旧目录、备份和入口，以同目录软链接原子恢复旧目标，复测入口、旧资源、深链、健康和业务。已回切只复查。发现第三版本、连接中断结果未知或备份失效时先查清，禁止盲目重切。保留失败证据，不归档。
6. 生产验证通过后再记录回执、当前链接、制品及验证结果，按项目流程处理临时文件与封存、归档、远端 dev 核验。只处理本批次已识别的临时副本，保留构建、版本、回切材料、证据和工作树。

## 授权记录

- 用户对原版 be46aaf 回复「这版可以，验收通过，继续准备上线吧。」原版仅留作历史。
- 用户对 fc4f1ea 明确回复「验收整合版，完成上线准备」。授权范围为验收和准备，未授权生产切换或回切。验收与检查索引见 [gates.json](gates.json)。

## 执行结果与冒烟验证

### 准备阶段

20:51:20 最后只读复核。current 仍为资金榜版本，入口与 1,125 项清单摘要保持一致。站点所在文件系统可用 8,896,925,696 字节。本次不占用发布锁，执行时仍须锁内重读。

`openspec validate compact-training-workspace --strict` 和前端带实测基线的 `prepare-release` 通过。[本机演练](release-evidence/fc4f1ea/switch.txt)验证旧标签页能加载旧训练分包、刷新使用新版、回退后恢复旧版。此阶段仅完成准备与演练。

### 生产授权与执行前复核

2026-12-29，用户「确认，授权将前端整合版 fc4f1ea 发布到 quantlab.wang 生产环境，按方案完成上线验证，如有异常及时回滚。」生产授权仅限本次站点和原包，范围 `c6491cf189e7e8d22bdbeb8b7208f60d0b2c9d09f4415a36e5bace5be53601c7`。

21:00:21 首次复核。两个远端 dev 及其历史与准备阶段相符，两份基线检查通过。另一批行情日期切换已回退，生产目录、1,125 个文件和 HTTPS 入口仍与 887c01c 一致。再次确认本批次只涉及 Web 资源。

### 第 01 次发布成功

- 2026-12-29 21:03:47–21:04:14 北京时间，全程按序持有安装锁、发布锁，操作退出 0。详见[执行日志](release-evidence/production-01/run-01.txt)。实测回退点与准备时一致。两仓锁内重拉 dev，QuantLab 保持 aa036e7，QuantLab-FE 保持 887c01c。Nginx 配置、服务健康、工作台统计、严格校验及带实测基线的 prepare-release、production 均通过。
- 21:03:54 创建受限备份 `/opt/quantlab/backups/web-training-fc4f1ea-01`，设备 64514，inode 1311910。保存旧链接、完整旧站副本、两版清单。回切副本 1,125 个文件与旧清单一致。只在内存接收原包，验证 SHA-256 后按文件类型和路径白名单展开。新建 `/var/www/quantlab/releases/web-training-fc4f1ea-01`，设备 64514，inode 2503889。新包及保留旧资源后的完整清单均与预期一致。
- 21:03:56 再次确认旧链接后原子替换 current。回环与公网首页及训练入口摘要一致，前端入口、访客登录跳转、公开赛、策略、回测、健康及工作台接口通过。未重启服务或更改后端。实际公网 48 个 HTML/JS/CSS 路径核对了摘要和 MIME 类型，无浏览器报错。原标签进入训练可载入旧分包，深链刷新载入新分包。
- 线上静态资源配合浏览器拦截的模拟训练响应。[656 双图](release-evidence/production-01/dual.png)主图 193 px，[历史光标](release-evidence/production-01/cursor.png)由 17.82 变 18.59，移出恢复 17.82。读价 18.30 时委托草稿仍是限价 20、2 手。无真实账户或委托。[手机](release-evidence/production-01/mobile.png)与[滚到第四张副图](release-evidence/production-01/four.png)通过。
- 真实匿名行情读取核对 12 月 29 日全景及资金榜、12 月 24 日市场宽度四行数据。流入 229 页、流出 321 页，独立翻到第 2 页并核对第 13 名链接。21:04:14 工作台统计再次成功。未触发回滚。
- 21:04:31 独立复核 current、HTTPS 入口、健康、整站 1,197 个文件及回切副本。无临时上传目录、上传包或解包目录，原子切换用临时链接已消失。站点文件系统发布前可用 8,617,324,544 字节，完成时 8,689,545,216 字节，复查为 8,689,487,872 字节。保留正式资源、备份、测试构建和证据。
- 回执为 release-evidence/production-01/run-01.txt SHA-256 ee2f97f48d487e4032c92cec48cc33475edf36f0f8e6f0a9a3b07cc4fcd608d0，/opt/quantlab/backups/web-training-fc4f1ea-01/verified.txt SHA-256 3955808bf0e001b106664d1c0e0596a30db9065a29a8d7b12f12e596f9a77c22。发布后再次 fetch，两仓 dev 仍与执行前一致。封存后按顺序仅推送前端 fc4f1ea 到 dev，确认远端包含该提交，再以最新规格仓 dev 单独归档本次记录与两份正式规格并核验。工作树与分支保留。
