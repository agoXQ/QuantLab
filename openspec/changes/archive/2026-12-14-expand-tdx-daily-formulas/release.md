# 通达信日线公式 v2 发布准备

## 版本与目标环境

2026-12-14，Asia/Shanghai。两仓的 Test v2 产品验收和发布准备准入已通过。本次按现有 Ubuntu x86_64 拓扑完成定向更新。用户确认沿用原生产环境并使用当前切换窗口。SSH 目标为 `root@43.139.151.228:22`，Web 为 `http://43.139.151.228`。[后端验收](./test-report.md) · [前端验收](./test-report-frontend.md)

| 仓库 | Git 基线 | 隔离源码叠加文件清单 SHA-256 |
|---|---|---|
| QuantLab | `e5d679de00586cb00d3e151e465d3521e041f3bd` | `aaf0373e94de16b91308b5d57ac5717d9a6115ec2a2cc1269a021b5de43b3c8d` |
| QuantLab-FE | `8de3996cb5b5127379e7521bb6e844da6d3e836e` | `b870bb73fd238f1493c7d25a67fcd70ed71a54d5c595a108ac556e09636f0025` |

候选源码由两仓 Git 基线叠加本次公式改动组成。独立形态选股的新增文件及共用文件中的入口、注册和配置均从隔离副本排除。源码清单、构建日志和候选包位于本机私有目录 `/private/tmp/quantlab-formula-tdx-v2.zDEsEOWt`。

| 制品 | 记录 |
|---|---|
| 本地归档 | `quantlab-formula-v2-linux-amd64.tar.gz` |
| 归档 SHA-256 | `12ac23bc51e6575f970c36a3f92e7780c8fa83fa91efd9381bfd04adc38da06d` |
| 逐文件清单 SHA-256 | `e140b357ebc73fb95ff1b26c587631eef99a17f411bdbbec0ed4e8ba370dc759` |
| 范围 | Gateway、Formula、Strategy、Backtest、Market、market-backfill 和 Web 静态资源 |
| 归档验证 | 新目录中解包并核验全部 72 个文件。归档权限 600，内容限二进制、静态资源及校验清单。 |

经授权执行时使用这一归档及经过审核的定向切换步骤。项目全量部署脚本会另行重建并更新其他服务、配置和基础设施，超出本候选准备的定向更新范围。

## 发布步骤及回滚条件

1. 在获授权环境进行只读预检。核对主机身份、架构、磁盘空间、现有服务和行情 timer、Nginx、Gateway 健康、Web 当前链接及回测队列。记录正在运行的维护任务和已发布数据快照。
2. 备份涉及的数据库、服务程序、真实配置、旧静态目录链接和调度状态。核对备份可读性与恢复路径。隔离演练已验证迁移前备份可恢复，生产备份在目标授权后验证。[4.5 回滚演练](./rehearsal-4.5.md)
3. 进入切换窗口，冻结新增回测及重试、策略与公式库写入，关闭兼容入口。等待已运行回测和维护进程退出，暂停相关 timer。暂存并核验同一归档。按 Market、Formula、Strategy、Backtest、Gateway 的依赖顺序部署，检查增量迁移、实际数据依赖和 Backtest `Formula.LibraryDSN`。确认目录、原口径读取、兼容试算和授权数据访问。
4. 后端冒烟通过后原子切换一次 Web 链接。核对首页、策略和回测深路径、静态资源与旧标签页分包，走通口径选择、DSL 搜索、补全、试算、选股及回测详情。核对已排队任务状态和 worker 日志，再解除冻结并恢复原有调度状态。
5. 关键检查失败时保持相关入口冻结。按前置备份恢复旧程序、配置和 Web 链接。旧 Backtest 以队列禁用状态启动，兼容任务保留到候选 worker 恢复后按原快照重入队。保留兼容列和发布修订。数据库恢复单独核对目标、时间点和授权。

## 授权记录

用户原话「沿用原生产环境，切换时间是现在」。目标和窗口已确认。用户已确认前端复验，并明确授权候选包 `12ac23bc…06d` 立即发布至原生产环境。两仓 production 通过，完整授权及范围记录见 gates.json。

## 执行结果与冒烟验证

- 六个 Linux amd64 程序构建通过，均为 x86-64 静态 ELF。前端隔离安装锁定依赖、TypeScript、Vite 构建与四个入口资源检查通过。
- 隔离源码通过 Formula、Gateway handler、Backtest、Strategy 和 market-backfill 五个 Go 测试包。隔离编译的本机服务、全新 PostgreSQL 16 和候选 Web 构建通过 Chrome 及前端单测共 6 项。真实联调覆盖旧口径、兼容口径、选股、回测和固定快照回放。
- 初次 `npm run lint` 因基线缺少 ESLint 失败。已增补锁定的开发依赖和 TypeScript 配置。干净 `npm ci` 后 lint、TypeScript、构建和两个公式用例均通过。不可达的 TypeScript 测试输入会触发 lint 错误。重建 Web 文件与候选归档逐字节一致，归档哈希保持相同。
- 原生产环境只读预检通过。x86_64，Nginx 配置正常，五个目标服务 active，健康接口返回 ok。Web 当前指向 `/var/www/quantlab/releases/release-e5d679d-8de3996`。当时没有运行中或排队的回测，三个相关维护服务空闲。文件系统约余 29 GiB，市场库约 17 GB，切换前须校验实际备份空间和可读性。
- Market、Formula、Strategy 与 Backtest 的自动迁移已启用。生产 Backtest 尚未配置 `Formula.LibraryDSN`，切换时从现有 Formula 配置取得并保护连接信息。
### 生产实测

- 私有暂存及备份目录为 `/opt/quantlab/.formula-v2-adr7GMEO`。上传归档核验完整 SHA-256 与全部 72 项文件。四个业务库使用 `pg_dump -Fc`，每份备份均通过 `pg_restore -l` 及完整解码检查。约 1.4 GiB 的市场库归档在 01:10:20 验证完成。旧二进制、配置、Nginx 文件、旧 Web 链接及 5 个调度状态已保留。
- 01:10:54 首次冻结探针命中 Nginx 旧配置。回切确认线上仍使用旧程序和旧 Web。第二次冻结验证通过并完成小库备份。01:12:11 迁移就绪探针提前判定失败，01:12:18 恢复旧版本并保留增量列。复查四个数据库，确认新增结构齐全。
- 第三次使用同一归档，等待入口冻结后确认队列排空，复核数据库结构后继续。01:13:55 切换成功，Web 当前链接为 `/var/www/quantlab/releases/release-formula-tdx-v2-12ac23bc`，上一版为 `/var/www/quantlab/releases/release-e5d679d-8de3996`。写入口冻结已解除，原调度已恢复。五个服务 active，六个安装文件与合格归档摘要匹配。回测队列和公式库连接已启用。
- HTTPS 下首页、策略和回测深层路由以及四个入口资源有效。Chrome 实测未登录访问策略与回测正确跳转登录，未出现入口资源失败或页面异常。看板健康、原口径日线试算、两种口径目录、兼容常量和前视拒绝通过只读冒烟。
- 两个盘后函数在此次上线后已出现在生产兼容目录并通过编译。切换时生产快照 ID 为 0，因此数值试算按缺数据返回未知。原定 01:15 历史维护任务已启动。01:17 复核生产中发布的 2026-12-11 原始日线与指数快照，上证收盘为 3629.0979，上涨家数为 2924。两批的可见时间均为 2026-12-14，使用新快照 2806 调用 2026-12-11 的历史试算仍返回未知，验证生产没有把晚到数据提前用于历史求值。当日有效快照发布后，才可验证对应交易日的公式数值。原定增量维护 timer 下次触发为 2026-12-14 20:45 Asia/Shanghai。

## Git 提交与生产制品对应关系

生产切换发生于下列 Git 提交创建之前。提交以当时保存的隔离源码和两个基线重建，制品仍为原始上线包 `12ac23bc51e6575f970c36a3f92e7780c8fa83fa91efd9381bfd04adc38da06d`。

| 仓库 | 对应提交 | Git tree |
|---|---|---|
| QuantLab | `60abf7c89b67250ef325ee33162ddd087ecb827d` | `03f501bb742882affca8716118e4506d59b3d2b6` |
| QuantLab-FE | `2b4e3bf78eb15ec74cc23586cfb1a9eb6f1718fa` | `9e086d26028a161801bed8a502b54a846901f7f0` |

- [制品内逐文件清单](./build-evidence/SHA256SUMS) 的 72 项均通过 SHA-256 校验。使用 Go 1.25.0、Linux amd64、关闭 CGO 和 Git 构建戳、`-trimpath -ldflags='-s -w'` 重建 Gateway、Market、Formula、Strategy、Backtest 和 market-backfill。六个程序均与候选包逐字节一致。
- 使用 Node.js 24.11.1 和锁文件执行 `npm ci`、lint、公式测试和 Vite 构建。Web 输出目录与候选包逐文件、逐字节一致。前端提交包含复验时落地的 lint 修复和更新后的浏览器测试脚本。TypeScript 增量缓存沿用 Git 基线。
- [后端构建快照文件清单](./build-evidence/QuantLab.source.sha256) 和 [前端最终输入文件清单](./build-evidence/QuantLab-FE.source.sha256) 记录了各自相对基线的叠加文件。前端初始清单 `QuantLab-FE.inputs` 保留初次打包时的记录。后端提交的目录一致性测试随 PRD 归档调整了 fixture 路径，差异仅出现在测试代码中。公式、网关入口、选股回测及其相关测试通过，正式规格通过 OpenSpec 严格校验。
