# 所有股票 · 联合发布预检

## 版本与目标环境

**2026-12-30，待第二代产品验收。** 旧候选已停止发布准备。本文按发布模板保留预检结果，未获得新版验收或生产授权，未执行任何线上变更。拟在 [quantlab.wang](https://quantlab.wang/markets/stocks) 的既有 Ubuntu x86_64 站点更新 Market、Gateway 与 Web。拟定首批标识为 stock-directory-921a0dd1-2958332f-01，尚未占用或启动。

| 仓库 | 拉取前、拉取后、导出前复核的 dev 与实测等价基线 | 第二代候选 | 测试 / 构建 |
| --- | --- | --- | --- |
| QuantLab | fef8283593d897fbf327042850d03415f945a758 | 921a0dd167cb8b65a88a8e9e3cb6e142b192c1cf | 3 / 4 |
| QuantLab-FE | 926455abf8874c4606466f4b774c7cb6608ce57d | 2958332f07acf0ffa26971f2553e660bfcb77f7b | 8 / 9 |

- 后端目录为 /private/tmp/ql-asd2-QuantLab-align-stock-directory-921a0dd1-build-4。包 `dist/stock-directory-services-linux-amd64.tar.gz`，SHA-256 为 `52f25b2cccd6db83a281b300e6f37c426d01efcedde6a5d846aed213720f2666`，40,600,370 字节。包含两份 Linux amd64 静态可执行文件，权限 755。
- 前端目录为 /private/tmp/ql-asd2-QuantLab-FE-align-stock-directory-2958332f-build-9。包 `quantlab-fe.tar.gz`，SHA-256 为 `0a391f705459bed264772b0f06403e18f37bc62f2597ffe7acc62d145583d91d`，1,383,818 字节。以 dist 为根，116 个文件，入口引用的 4 个 JS/CSS 资源齐全，API 前缀为 /api/v1。检查未发现开发端 API 基址或常见私钥、令牌标记。
- [制品与本机导出目录身份](evidence/release/packages.txt) · [服务哈希](evidence/release/services.sha256) · [网站文件](evidence/release/web.sha256) · [测试报告](test-report.md)。本机导出分开保留，不将旧包当作新包，不上传仓库或依赖目录。

### 基线变化及验证依据

两仓执行 git fetch origin refs/heads/dev:refs/remotes/origin/dev，旧引用仍在历史中。第一代均未包含新 dev，check-baseline.sh 退出 3，原包停止使用。保留第一代工作树后，在第二代工作树分别 cherry-pick -x，并复核 range-diff 与完整候选。后端补丁与原版一致，前端保留自选刷新、登录回跳、ETF 日期及个股重试。最终候选均包含最新 dev，双仓基线脚本在最终导出前返回 0。各次校验无远端引用变化。

20:10 至 20:21 上海时间只读核对[生产现场](evidence/release/baseline.txt)，匹配批次 core-web-d6fe46c-926455a-02。主机 VM-0-11-ubuntu、端口 22、回执 SHA-256 `fb1122e841af6df27e3c9baed25fcae3d956197ac6aa0c5f021e688dbf41686d` 均与[上次生产回执](../2026-12-30-fix-core-web-workflows/evidence/release/deployed.json)对应。后端线上 d6fe46c78845f964f252b2305978d3b06daacee7 至 fef82835 仅增加 openspec 归档，排除 openspec 后文件差异为空。Market 仍沿用上次个股看板的程序，Gateway、Community、Formula 的进程和磁盘均与新回执一致。Web 链接指向 /var/www/quantlab/releases/core-web-d6fe46c-926455a-02。

| 组件 | 现网进程与磁盘 SHA-256 | 候选 SHA-256 |
| --- | --- | --- |
| Market | a4cac640d7201b4ead58e4eea2ed1e62094a670fcfd6283640b2d6ff7cf0794d | d5b78bbc0b16af1aeed666ffac88d7ed2ac09f65c56da39131881617fc43c053 |
| Gateway | 29dd8cd0499b32101d16c4a05dba0922c9e67cd0cf2b1baa650f506215a382e7 | 5fdfc38414dadd109d0347b88d46b3e1136561fb16a2120d4a93c142ecfbab39 |

按相对路径排序的[旧站清单](evidence/release/current.sha256)有 1,401 个文件，复算结果与线上及回执一致。仅补齐对方缺少的 assets 文件，新旧同名资源无哈希冲突。已分别算出[新站含旧分包](evidence/release/merged.sha256)和[旧站含新分包](evidence/release/reverse.sha256)各 1,475 项，保留打开中的标签页。此处为本地比对，未创建远端目录。

## 发布步骤及回滚条件

以下均待授权。只允许按实测相同基线核对原包，现有全量脚本会重建并修改基础设施，行情专项脚本会涉及其他服务和定时器，前端独立脚本会重新构建。本次规划采用受限的原包分步交付，执行前复核当批脚本和权限。

1. 发布前重新取得两仓 dev、核实历史和提交包含关系，确认环境、授权版本、制品哈希及回滚范围。主仓严格校验，两仓分别在绑定目录用实测映射提交作为 --observed-base，通过 prepare-release 和 production 检查。任何漂移均停止并重新评估。
2. 在非交易时段避开同步、回补、宽度和发布任务。20:10 的定时快照显示当晚 20:33 左右同步、20:45 回补与宽度，实际以执行前状态为准。确认回测和派发队列、长事务、锁等待为空。Market 和 Gateway 单独重启可能短时中断行情与网关请求，需预留维护窗口，处理不了在途请求则顺延。
3. 依次独占 /run/quantlab-install.lock、/run/quantlab-release.lock、/run/lock/quantlab-formula-release.lock。首笔写入前与切换前重复两仓 check-baseline.sh、回执与进程、配置、当前链接、整站清单及健康检查。持锁直至验证或回切结束。
4. 建立本批专用受限备份，保留旧二进制、配置、systemd 单元与覆盖、Nginx 配置及 Web 旧目标。确认备份可读且校验值相符。本次代码无数据迁移，但 Market 的 AutoMigrate 为 true，启动会检查结构。已确认 12 月 20 日的历史 market.dump 目标可读，3,823,262,635 字节，权限 600。该证据不能证明本批恢复能力。执行前须确认可接受的备份时点、完整性及隔离恢复结果。实际生产备份与恢复演练未执行，未经另行授权不恢复数据。
5. 只向独占暂存目录传原包，核实目标路径、设备号、inode、权限、包和文件摘要。先原子替换 Market，验证进程、8082 和旧查询兼容性。再替换 Gateway，验证 8000、直连及反向代理、查询和定位生效范围。最后核对 Web 双向资源清单后原子切换 current 一次。不更改定时器、数据源或其他服务。
6. 任一服务、接口、数据、页面或旧分包检查失败立即停下。断联先查实当前状态。若已获回切授权且仍属于本批，按 Web、Gateway、Market 逆序仅恢复已切项，核对原摘要再复验。第三方已切换、备份不符、数据库不兼容或回切失败时停止，禁止强制覆盖。

## 授权记录

用户原文「ok，前端 a17aa812 和后端 9d14be00 验收通过，开始准备发布吧」。该决定仅覆盖第一代 [验收记录](history/gen1/gates.json)。第二代准入预检在实测基线下均仅缺新版验收。没有生产授权或切换记录。执行前必须重新确认本版与目标环境。

## 执行结果与冒烟验证

当前为预检。实测 12 个服务活跃，Market 和 Gateway 重启计数 0，网关及公网健康正常。20:17 快照中回测、派发、长事务、锁等待均为 0。最初用单数 market 路径返回 404，核对客户端后改用正式 /api/v1/markets/securities，直连与公网均为 200，直连第一页返回 1 条、总数 5,851。以上均是旧版本现场记录。

候选正式上线后需验证首页、训练、策略、回测、公式、社区、工作台和行情深链，核实健康正文、入口及懒加载资源哈希与 MIME、控制台和旧标签。重点检查默认首只、沪深北过滤、空页标记、分页定位和跨页前后切股、旧入口保留日期、登录返回、手动筛选原图不变。观察系统日志、错误率和重启次数。仅执行业务只读检查。验证成功后再记回执、审查临时目录、封存、推送和归档。

本次没有上传、重启、切换、生产冒烟、推送或归档。临时联调服务均已关闭，[本地 Docker 清理遗留](evidence/release/shutdown.txt)单独记录。
