## 20:10 生产基线变化，停止本组准备

资金榜分页在另一次已获授权的发布中上线。20:10:45 生产只读核对见 release-evidence/live3.txt。/var/www/quantlab/current 指向 fund-ranks-d7f5592-887c01c-01。站点 1125 文件清单摘要 80513719b1bd4bbb001bcb81db2eff00bf3b16b2e3ccbb88fd3f0669eea64446，首页 745ccd50ea3baf2be134e235009f092f73b57d16c1a841f4d0598161c09bf4bb。Market 文件和进程均为 6ba7d3eeec1d8cb5e8e67038b690326084a44af62a87a5f8b3c56a0ecbee4516，Gateway 文件为 352ea11e40641f0d60c9b36f413580dad032e2ce5effd48769c8273b2fdf0858。与 paginate-fund-rankings 的 verified-packages.txt、production.txt 及核验记录相符，分别映射后端 d7f55928af4c3ed70d684aaea8fdfe00de1f5730 与前端 887c01c172367b43256f29e4f1cdbd106b032ba6。健康响应 ok。

本需求从未在生产写入。下述制品、回退点与计划均为历史，仅作追溯。原后端 7abda71 与原前端 0a6b344 各自缺少资金榜分页。两者均已退出发布流程，不得复用。前端 MarketFunds.tsx 有三处合并冲突，须按当前线上分页交互复核。未使用或申请该批次生产授权。

- 运行 3、5、6 使用同一提交在 PostgreSQL 16.16 复测，日期专项通过。另有 TestCombinedChartWindow 250 日图表 500 ms 门槛失败，P95 分别为 507.34、5248.71 和 909.14 ms。单独对照 9b496c3 的 P95 为 1640.60 ms。图表逻辑和测试无差异，本机负载较高，根因未确认。三次整包均记失败。运行 7 已导出，因实测环境变化不继续测试该版。
- 独立诊断补测通过 76 项，TestCoverageScanScale 需额外开启，未执行。8 个看板的本地 Chromium 核对均通过，测试样本响应与第一代逐字节一致。前端原包和旧标签页回切演练通过。仅作诊断，不替代新基线的候选验证。
- 后续须重做导出、测试和构建，所有新验收按真实生效的提交和工作树核对。

# 历史记录（已作废）

## 版本与目标环境

2026-12-29，quantlab.wang 生产环境。仅准备，不发布、不推送。首轮日期提交 QuantLab 8c7ac1a 与 QuantLab-FE 0a6b344 已验收。两仓 dev 实测分别为 6fc66de95d705173606399f49cf39a1001117cee 与 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a。4 个目录的拉取均无历史变动。

生产读数为 19:48–19:49 CST。站点 current 指向 /var/www/quantlab/releases/web-market-date-7e7b1b1-01。113 个原包文件吻合，含保留资源的 1064 项清单为 0b4ca943cb47f27682d53cbadd7d664eb14e21342f018a5c17a521c9c6642e62。Nginx、网关、行情运行正常，8082 监听正常，磁盘可用约 9.3 GiB。当时没有在跑的同步作业，下一次市场同步预计 20:32 后。

### 后端基线实测与例外

- 生产按组件分次交付。回测与 MCP 对应 3172430，之后到 6fc66de 只有规格归档。Gateway、两份监控配置及交付回执与 e8a86ea 一致。整仓以 6fc66de 加四个已交付监控提交映射为 9b496c389adbfc652bd3bed47db53b5ca7a160d4，两组监控差异 git diff --binary 摘要均为 6e8113b08e4c51813c5b16d122ad404389440eaa9899c92b4bb3502be31c406d。只用于整仓源码基线。
- 单独核验市场服务。实际进程与磁盘摘要均为 3d477297be6ecdb7a5001107eac88d96bc1ac459d3c854113991b4e5b1e02f8f，匹配 0b6b70a958ab2d209e1f43dfacfb0d52448cbee7 的交付回执及保留原包。该服务上次上线后 dev 另有共用覆盖率和回测读路径改动，故此次补测。运行文件独立检查，禁止仅凭整仓映射替换。
- 现场对照见 release-evidence。上次回执分见 add-pattern-screening、reduce-backtest-recomputation、add-database-monitoring 和 show-market-overview-date。未涉及数据库迁移。原第一代后端为 Mac 构建，不能用于生产。

## 授权记录

用户“这 8 个看板的日期修改验收通过，继续准备上线吧。”。后续用户“确认更新后端基线并复测，继续准备上线”。首轮后端因已部署监控不在 dev 的问题需更新。仅迁移和准备，不含生产操作。

## 执行结果与冒烟验证

未执行生产上线，无生产验证或回退事件。

## 第二代交付范围

两仓绑定目录均使用 v1.0.0 aec43e9 及项目 deploy 指引。按用户决定使用 9b496c389adbfc652bd3bed47db53b5ca7a160d4 更新后端起点。前后端主目录存在其他工作，未合入。重新拉取后端和前端 dev 并检查历史及两份 check-baseline.sh，均未前进。本计划已因基线变化撤销。

| 范围 | 交付及回切依据 |
| --- | --- |
| QuantLab | 7abda71574665ad2d179a42c4634ee5b498acfea、树 fb067ef02be365ff7448fbfbaba61a5921523039。第 2 代运行 4 的 market-linux-amd64.tar.gz，SHA-256 7ad5b4151e3f4dfcfeb840ab5bd90732f7d2283d302eb32c18424ae9037cc050。只含静态 Linux amd64 market，解包摘要 d8f311d7bddcf4a6007c5ae49a93b81074cc25a485dbeef6e316c7ade7c37bf6 |
| QuantLab-FE | 0a6b3445eca86abdda095b40e28c0bb430159b60，第 1 代运行 2 的 web.tar.gz，SHA-256 bd2ad7bc7d8e2213b23446cb6a89462b758d07256501609c7c4ab80d58bf7bee。原包 113 项，文件清单 f800761f91120c17809d7204517627f32d6dc7dfae51835538730742596941b6 |
| 生产回退 | 行情 0b6b70a 和页面 7e7b1b1。当前 market 已与之前留存的原文件摘要比对，页面原包 5ef157e17649243dbf1f359f614f5e25c1bebe6f1f431810c4b731caea8b485a 与 113 个在线文件逐项一致。正式发布前另存现场备份并验读 |
| 旧标签页 | 新包需合入旧 assets 缺少的 1011 项。预计 1124 项清单 8485c20231b0e19235f1f3ca52a6b6d5bcaec39604cb9f05be99cbfd4d1d20e1。已在本地 Chromium 用新旧原包演练旧标签懒加载、切换、刷新及回切后刷新，无页面异常 |

## 发布步骤及回滚条件

仅在获得本次生产与回退授权后执行。目标为量化站点 https://quantlab.wang ，主机和 SSH 端口沿用已实测的 web-market-date-7e7b1b1-01 生产记录。准备编号 market-dates-7abda71-0a6b344-01。保留 market 接口与已有数据，仅切换 market 和静态站点。无数据库迁移、批量同步、定时器调整、网关重启或其他服务变更。避免全量和行情补录脚本，避免重新构建网页覆盖原包。预留行情短时不可用窗口，过往行情启动约 5 到 30 秒，实际以就绪检查为准。

1. 刷新远端并复核两仓历史、工作区、实测交付基线与生产门禁。按顺序持有 /run/quantlab-install.lock、/run/quantlab-release.lock，直至验证或恢复结束。锁内首次写入前重跑两份 check-baseline.sh、prepare-release 与 production，实测行情文件和进程、Gateway、回测、MCP、监控、站点路径和全清单。与本记录不符或其他变更已上线即停止。复核 8082、nginx -t、空间、健康、现有定时器及任务，避开行情同步、补录、历史任务和活跃回测。
2. 独占新备份目录，保护权限，记录当前软链接、静态清单、market 文件、配置、systemd 单元及状态，逐项校验可恢复。只传两个核定的包，复核包内路径与摘要，暂存新二进制与静态目录。补齐旧 assets 并验证合并清单。未通过不切换。
3. 同盘原子替换 /opt/quantlab/bin/market，仅重启 quantlab@market。核验进程文件、监听与缓存就绪，若启动、日志、回测预检读取或网关健康异常，先恢复行情。确认 overview、funds、sectors、板块详情、turnover、quotes、etfs 与 ETF 历史可用，按该页实际行情日期核对。确认后原子切换 /var/www/quantlab/current。验证首页、深链接、旧标签加载、MIME、移动和桌面日期、切页、手选和清空、市场宽度及原有路由。保留不含凭据的回执。
4. 任一关键检查失败即停止扩展。在锁内仅对仍属本次的版本逆序回切，网页回原链接，行情回旧文件并重启，重新核实摘要、8082、健康、原有页面和接口。出现第三版、SSH 结果不明或备份异常时先查明状态，不覆盖其他发布。未授权不操作生产，未成功不归档。
