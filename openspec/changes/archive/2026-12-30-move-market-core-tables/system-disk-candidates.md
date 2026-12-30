# 系统盘腾挪候选清单

2026-12-30 11:28–11:31，北京时间。生产只读盘点。**全部待确认，未执行任何清理或迁移。** 本清单与行情表迁移、演练和生产发布分别确认。

## 建议组合

按 1 GiB = 1,073,741,824 字节计算。以 11:31:29 的两盘空间为基准，以下 54 个普通文件均为单硬链接，按设备与 inode 去重后共占 5,710,999,552 字节。分配块口径下可回收约 **5.32 GiB**。目录和新链接、目标文件实际分配、并发业务写入会影响最终读数。

| 组 | 内容 | 文件数 | 系统盘可释放 | 处置 |
|---|---|---:|---:|---|
| M1 | 12 月 15 日凌晨较早的行情转储 | 1 | 1.872 GiB | 仅跨盘迁移 |
| M2 | 分页、MCP、配额、设置、管理、监控界面、公式的历史发布文件 | 27 | 1.621 GiB | 仅跨盘迁移 |
| M3 | 模拟盘、回放、图表、研究删除功能的历史发布文件 | 19 | 1.465 GiB | 仅跨盘迁移 |
| C1 | 研究删除功能已解包的四个程序 | 4 | 0.250 GiB | 仅清理解包副本，保留原包 |
| C2 | 图表功能已解包的三个程序 | 3 | 0.110 GiB | 仅清理解包副本，保留原包 |

| 可选范围 | 可释放 | 系统盘预计剩余 | 数据盘预计剩余 |
|---|---:|---:|---:|
| 当前，无操作 | 0 | 10.82 GiB | 40.33 GiB |
| 仅 C1、C2 | 0.36 GiB | 11.18 GiB | 40.33 GiB |
| 仅 M1～M3 | 4.96 GiB | 15.78 GiB | 35.38 GiB |
| M1～M3 加 C1 | 5.21 GiB | 16.03 GiB | 35.38 GiB |
| M1～M3 加 C1、C2 | 5.32 GiB | 16.14 GiB | 35.38 GiB |

只选 M2、M3、C1、C2，保留两份 12 月 15 日行情转储原位，可腾出 3.45 GiB。全选后若将来另行批准再迁移 15.67 GiB 的三张行情表和索引，数据盘静态可用量约为 19.70 GiB。实际峰值、备份及增长仍须单独核实。释放系统盘空间不会自动放行数据库迁移。

## 迁移明细

[逐文件 CSV 清单](system-disk-candidates.csv)是精确范围，包含源、目标、字节、文件身份和已核验的摘要。下表所有路径均相对 `/opt/quantlab/backups/`，只选列明文件。目标按同一相对路径放在 `/srv/quantlab-data/release-backups/`，原文件位置保留链接。各自目录中的其他备份、配置、日志、凭据、回执及校验文件留在原位。

| 组 | 历史批次目录 | 文件 | MiB |
|---|---|---|---:|
| M1 | `panes-7c069fb-0de0924-01` | `market_data.dump` | 1916.80 |
| M2 | `mcp-1802450-749021e-01` | `saved/backtest`、`saved/gateway`、`saved/market`、`saved/strategy` | 310.57 |
| M2 | `pages-ed08f03-81d0431-01` | `previous.tar`、`saved/gateway`、`saved/market`、`services-ed08f03.tar.gz` | 222.56 |
| M2 | `mcp-coverage-7f20c6b-01` | `release.tgz`、`saved/backtest`、`saved/mcp` | 178.88 |
| M2 | `mcp-research-5702596-01` | `release.tgz`、`saved/backtest`、`saved/mcp` | 178.86 |
| M2 | `settings-cb25427-3f8b9b6-01` | `saved/gateway`、`saved/mcp` | 111.20 |
| M2 | `quota-1b85da5-99e7a08-01` | `saved/gateway`、`saved/mcp`、`saved/user` | 177.27 |
| M2 | `admin-8066671-8516a16-01` | `backend-linux.tgz`、`gateway`、`old-gateway` | 166.66 |
| M2 | `grafana-90a856d-fb1c35c-01` | `gateway`、`gateway.old`、`gateway.tgz` | 179.93 |
| M2 | `screen-date-32b2676-3f12288-01` | `formula`、`previous` | 134.32 |
| M3 | `forward-c359d99-9b3528a-01` | `bin/backtest`、`bin/gateway`、`forward.tgz`、`previous/backtest`、`previous/gateway` | 442.50 |
| M3 | `deletion-03f25c8-688a6b4-01` | `bin/backtest`、`bin/gateway`、`bin/portfolio`、`bin/strategy` | 337.93 |
| M3 | `forward-f98e382-01` | `forward.tar.gz`、`new/backtest`、`new/gateway`、`old/backtest`、`old/gateway` | 322.04 |
| M3 | `chart-51a8b11-5df1e93-01` | `market` | 94.15 |
| M3 | `replay-7b60ec0-e876e07-01` | `backtest`、`gateway`、`market`、`mcp` | 303.80 |

M1 原备份摘要清单存在。此次未读取整份转储重新计算摘要，也未还原数据库。[历史备份记录](../archive/2026-12-15-add-chart-subpanes/release.md#L10)显示曾完整解码并抽查恢复。建议保留稍晚的 `history-294b18a-01/market.dump` 在系统盘上，约 1.95 GiB，避免三份已知行情转储全部集中到数据盘。旧转储不能代替最新独立恢复点。12 月 20 日的 `replay-7b60ec0-e876e07-01/market.dump` 已在数据盘，未重复计算。

**迁移风险**　目标盘未挂载时旧链接不可用，某些恢复或归档工具可能只处理链接本身。应先核实旧恢复流程兼容性，保持原权限、所有者、名称和时间戳，宿主机受限目录不得扩大读取权限。目标盘与生产行情明细同盘，迁移不增加备份冗余。

## 清理明细

只涉及下列 7 个普通文件，均位于 `/opt/quantlab/` 下。原包 SHA-256 已对照[研究功能发布记录](../archive/2026-12-25-add-research-deletion/release.md#L8)与[图表发布记录](../archive/2026-12-24-fix-chart-timeouts-and-coverage/release.md)。从原包流式读取对应成员并与已解包文件逐一核对 SHA-256，全部一致。无需移除整个目录。

| 组 | 相对路径 | MiB |
|---|---|---:|
| C1 | `deletion-03f25c8-688a6b4-01.upload/bin/backtest` | 69.30 |
| C1 | `deletion-03f25c8-688a6b4-01.upload/bin/gateway` | 59.23 |
| C1 | `deletion-03f25c8-688a6b4-01.upload/bin/portfolio` | 60.92 |
| C1 | `deletion-03f25c8-688a6b4-01.upload/bin/strategy` | 66.71 |
| C2 | `chart-51a8b11-5df1e93-01/stock-chart/chart-refresh` | 8.38 |
| C2 | `chart-51a8b11-5df1e93-01/stock-chart/market` | 94.16 |
| C2 | `chart-51a8b11-5df1e93-01/stock-chart/market-backfill` | 10.25 |

C1 保留 `deletion-03f25c8-688a6b4-01.upload/services.tar.gz`，C2 保留 `chart-51a8b11-5df1e93-01/chart-linux-amd64.tar.gz`。保留两个目录的配置、日志、网页、脚本及其他内容。删除解包副本后若需再用，从保留包按成员提取并校验。

## 排除项

- PostgreSQL 活动卷约 28.22 GiB、其他容器卷、WAL、4 GiB 的在用交换文件、在线程序、当前网页和静态资源不处理。Docker 统计可回收镜像仅 15.6 MB，卷和构建缓存可回收为 0。
- 形态选股失败现场、个股行情第 02 批现场与第 03 批回退点、最新监控与回测备份、因子修复工具与回执保留。多硬链接文件、已迁往数据盘的文件不计收益。
- 归档日志中修改时间超过 7 天的单链接文件合计约 280 MiB，清理会损失排障记录。APT 两份缓存索引约 139 MiB，可能重建。Snap 缓存有硬链接，不能按目录大小计算净收益。均不纳入建议组合。

## 核验范围和确认后的保护措施

[只读核验摘要](evidence/space-1131.txt)。扫描时未发现候选文件的打开句柄、映射、运行进程、已查服务与部署脚本或有效链接直接引用。监控容器只读挂载整个根目录。抽查不能证明未来回滚或人工脚本不依赖这些路径。

若批准，在无并行发布时取得维护互斥，按清单重新核对设备、挂载、原路径、inode、链接数、占用、权限、目标冲突和空间。先校验 M 组源文件、复制到同名受限目录，逐文件核对散列。转储另核对原清单和 pg_restore 目录，源文件保留到原路径链接验证完成。C 组仅在原包和成员再次匹配时清理。任何变化先停止报告，不追加替代项，不以目录通配删除。结束后按两盘 df 实测净余量，复核原路径及服务健康。
