# 首次生产部署：Ubuntu 22.04 / x86_64 / 4GB

使用新的 `scripts/deploy-production.sh`。它独立于旧的开发环境部署脚本；不要混用 `scripts/deploy.sh init` 或旧的增量脚本，后者会把开发配置和本地 `.env` 写回服务器。

## 服务器准备（已完成的无需重做）

- Ubuntu 22.04 x86_64、约 4GB RAM，并已启用 4GB Swap。
- SSH 使用 `root@43.139.151.228`，安全组放行 SSH 22 和 HTTP 80。443 用于后续配置域名及 HTTPS；本脚本不生成 TLS 证书。
- 此流程针对全新服务器，会替换 Ubuntu 默认 Nginx 欢迎站点。已有其他网站的服务器应先调整 Nginx 站点配置。

## Mac 执行

要求 Go 1.25、兼容 Vite 7 的 Node/npm、Python 3，以及兄弟目录 `../QuantLab-FE`。本机项目 `.env` 应包含 `TUSHARE_TOKEN`，也可通过环境变量提供。

```bash
cd /Users/agoxq/Documents/Project/QuantLab
bash scripts/deploy-production.sh
```

脚本先完成所有构建，再连接服务器。首次 SSH 可能询问主机指纹，核对后接受；随后输入服务器密码（终端不显示输入）。通过 SSH 连接复用减少重复密码提示，密码不保存在代码里。也可自行配置 SSH 密钥。

脚本将自动：

1. 在 Mac 交叉编译 12 个后端进程及行情同步命令，执行 `npm ci` 和前端生产构建。
2. 上传私有发布包，安装 Docker Compose、Nginx、Python YAML 依赖与 quantlab 系统用户。
3. 在服务器生成数据库、Redis 和共享 JWT 密钥；重部署保留密钥。它们存于 root 可读的 `/opt/quantlab/production-secrets.json`，应随备份保护。
4. 启动精简基础设施：PostgreSQL 16、Redis、etcd，均仅绑定本机，不启动 Kafka、Kafka UI、MinIO。
5. 创建 9 个业务数据库。已有库保留，组合服务在启动时初始化自己的表，其余空库以事务方式导入 schema。
6. 生成 `/opt/quantlab/config/*.yaml`，配置数据库和 Redis 密码、禁用 Kafka、设置小连接池和单个回测 worker；内部 HTTP/gRPC 均绑定本机。
7. 注册并启动 systemd 后端，通过端口、健康接口及首页统计 RPC 检查后，用 Nginx 发布前端。
8. 安装行情同步定时任务，首次不会自动启用，等单日行情验收后再补历史。

不需要在服务器安装 Go、Node，也不需要手工把服务器密码写入文件。

仅构建，不连接服务器：

```bash
bash scripts/deploy-production.sh --prepare-only
```

默认发布包 `/tmp/quantlab-production.tar.gz` 包含 Tushare token，权限为 600，请按敏感配置保管，使用完可删除。

环境变量可覆盖：`QUANTLAB_SERVER`、`QUANTLAB_SSH_PORT`、`QUANTLAB_FRONTEND_DIR` 和绝对路径 `QUANTLAB_RELEASE_FILE`。

## 部署后的检查

浏览器打开 `http://43.139.151.228`，检查页面、注册和登录。

服务器执行：

```bash
systemctl list-units 'quantlab@*' --no-pager
curl -f http://127.0.0.1/healthz
curl -f http://127.0.0.1/api/v1/dashboard/metrics
journalctl -u quantlab@gateway -n 50 --no-pager
```

首次安装还没有历史行情；页面上没有股票或回测数据不代表服务未启动。

## 单日行情验收（服务器 root 终端）

读取服务环境，并以 quantlab 用户同步已知交易日：

```bash
set -a
source /opt/quantlab/.env
source /opt/quantlab/market-sync.env
set +a
runuser -u quantlab -- /opt/quantlab/bin/market-sync \
  --start 2026-11-13 --end 2026-11-13 --refresh-days 0
```

预期打印 `synced date=2026-11-13 bars=...`，或已完成时跳过。基础数据集为 `tushare-daily-raw-v1`，不含复权因子。详细限额见 [行情同步说明](../MARKET_SYNC.md)。

## 补齐历史并启用每天同步

`/opt/quantlab/market-sync.env` 的固定起点默认为 `2023-01-01`；可用 `nano` 调整为所需日期。历史越长，占用的空间和补数时间越多。

```bash
systemctl start --no-block quantlab-market-sync.service
journalctl -u quantlab-market-sync.service -f
```

按 Ctrl+C 退出日志跟踪不会停止后台同步。首次同步成功后执行：

```bash
systemctl enable --now quantlab-market-sync.timer
systemctl list-timers quantlab-market-sync.timer
```

每天北京时间 20:30 附近执行，至少 2 秒/请求，每天最多 7800 次，计数与断点均持久保存。

## 后续更新与限制

当前生产使用 DaoShare 维护日线库，并独立同步看板与历史。更新行情功能时可使用现有环境的 `deploy/production/update-market.sh`。任务分工、限额和复查 SQL 见 [维护说明](../MARKET_BACKFILL.md)。

再次在 Mac 执行 `bash scripts/deploy-production.sh`，会短暂重启后端，发布新前端并保留数据库卷和生成密钥。为避免更新时同步进程仍使用旧配置，安装时暂停行情同步，结束后恢复此前已启用的行情 timer。脚本失败时立即退出，不自动回滚数据库迁移；首次安装失败后可修复原因再执行。不要删除生产 Docker 数据卷来重试。

生产日志进入 journal，基础设施状态查看：

```bash
docker compose --env-file /opt/quantlab/production.env \
  -f /opt/quantlab/deploy/production/compose.yml ps
```

4GB 配置只用于初期轻量使用；并发回测和全市场筛选仍可能达到资源限制。Kafka 被关闭，相应跨服务事件通知不会自动联动；MinIO 未启用，对象存储功能尚未接入本流程。Billing/Portfolio 当前服务本身仍使用现有内存实现；本流程不会把未实现的业务存储自动变成持久化。AI 服务未包含在现有 12 服务发布清单中。

此方案先用普通 PostgreSQL 存储日线；行情模块在没有 TimescaleDB 扩展时仍可运行，不依赖该扩展。回测使用未复权口径，不能将结果当成已处理分红送股的复权收益。

## 本地发布验收（2026-11-15）

- 全部 12 个 Linux x86_64 服务和同步命令编译成功，前端锁定依赖安装及生产构建成功。
- 生产配置测试通过：密钥跨部署保持一致、DSN 替换、JWT 一致、Kafka 关闭、配置权限与同步设置保留。
- 独立 Compose 的 PostgreSQL、Redis、etcd 均通过健康检查；8 个 schema 严格导入成功，重复执行保留原库。
- 实际 Linux 发布包的 12 个服务均已启动，Nginx 首页、SPA 深层路由、首页统计 API、注册登录链路验收通过。
- Go 监听地址测试和原有部署回归测试通过。

以上使用可丢弃的本地 Docker 环境；未连接新服务器，Ubuntu apt/systemd 安装和该服务器的镜像下载仍需首次真实部署验证。

## Docker 下载源连接重置后的续装

若包已上传、安装停在 `download.docker.com`，不必重编译和上传。官方安装脚本支持 `DOWNLOAD_URL`；当前本地安装流程默认使用清华 Docker CE 包镜像，可通过该环境变量覆盖。此镜像是软件包源，不是容器镜像加速器。

在服务器 root 终端执行（上次失败会保留安装脚本）：

```bash
DOWNLOAD_URL=https://mirrors.tuna.tsinghua.edu.cn/docker-ce sh /tmp/quantlab-install-docker.sh
# 仅在上一步成功后继续：
bash /opt/quantlab/deploy/production/install.sh
```

若 `/tmp/quantlab-install-docker.sh` 已被清理，可先通过 `curl -fsSL https://get.docker.com -o /tmp/quantlab-install-docker.sh` 重新下载。

Mac 打包现已关闭扩展属性，避免 Linux tar 输出 `LIBARCHIVE.xattr.com.apple.provenance` 警告；此前的这些警告不影响文件解压。

## 股票名称、日历和复权因子的独立维护

新增低频维护命令和五个独立定时器，现有服务器可只上传一个新命令进行轻量更新。步骤及价格口径限制见 [独立行情资料维护](MAINTENANCE.md)。

### 替代数据源（可选，独立安装）

AKShare 股票名称和 BaoStock 稀疏除权事件的独立安装、预览、小批量写入及定时维护，见 [替代数据源说明](EXTERNAL_DATA.md)。此任务不影响现有日线，事件资料尚未接入复权价格计算。
