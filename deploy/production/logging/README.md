# QuantLab 生产日志

单机 Docker Compose 收集 QuantLab systemd、Nginx 日志和生产宿主机指标。日志由 Loki 保存 14 天，指标由 Prometheus 保存最多 14 天，指标存储达到 1 GB 时会提前清理。Grafana 只绑定服务器的 127.0.0.1:13000。

## 安装

把本目录同步到服务器的 /opt/quantlab/logging。以 root 执行下面的命令。配置文件应允许容器内的服务用户读取。凭据文件只在首次安装时生成。

```bash
cd /opt/quantlab/logging
umask 077
install -d -m 700 secrets
install -d -m 750 -o 10001 -g 10001 state/alloy
if [ ! -s secrets/grafana-admin ]; then
  openssl rand -base64 32 > secrets/grafana-admin
  chown 472:0 secrets/grafana-admin
  chmod 0440 secrets/grafana-admin
fi
if [ ! -e secrets/feishu.config ]; then
  touch secrets/feishu.config
fi
chown 65534:65534 secrets/feishu.config
chmod 0400 secrets/feishu.config
install -m 644 quantlab-alert-freshness.{service,timer} quantlab-observability-snapshot.{service,timer} /etc/systemd/system/
systemctl daemon-reload
systemctl start quantlab-alert-freshness.service quantlab-observability-snapshot.service
systemctl enable --now quantlab-alert-freshness.timer quantlab-observability-snapshot.timer
printf 'JOURNAL_GID=%s\nNGINX_LOG_GID=%s\n' \
  "$(stat -c %g /var/log/journal)" \
  "$(stat -c %g /var/log/nginx/access.log)" > .env
docker compose config --quiet
docker compose run -T --rm --no-deps loki -config.file=/etc/loki/quantlab.yaml -verify-config </dev/null
docker compose run -T --rm --no-deps alloy validate /etc/alloy/config.alloy </dev/null
docker compose up -d
```

## 查看

```bash
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:13000:127.0.0.1:13000 <生产 SSH 用户>@<服务器>
```

在本机打开 http://127.0.0.1:13000/d/quantlab-logs，使用 quantlab-ops 登录。初始密码保存在服务器 /opt/quantlab/logging/secrets/grafana-admin，请通过授权的 SSH 会话获取。修改密码后，用修改后的密码登录。

在 Explore 选择 QuantLab Loki，可按 kind、unit、level 或 status 筛选。Nginx access 仅提取方法、路径、状态码和字节数。采集会移除 URL 查询参数，并过滤带凭据字段的行。首次接入读取仍由 journal 保留的近期记录及当前 Nginx 文件，后续跟随文件轮转。

```bash
docker compose ps
docker compose logs --since 20m alloy loki grafana
docker compose exec -T grafana wget -qO- http://loki:3100/ready </dev/null
```

磁盘余量通过宿主机 `df -h /var/lib/docker` 查看。

## 监控看板

通过生产日志首页链接进入同步任务、服务器资源和服务与接口。

- 同步任务显示各数据集的历史覆盖率以及每种任务的执行成功率，自动重试按执行次数计入。
- 服务器资源显示生产宿主机 CPU、可用内存与根文件系统占用率。
- 服务与接口基于 Nginx 的 API 请求统计 QPS、HTTP 状态码、2xx/3xx 成功率和接口排行。用户统计使用注册账号总数及近期有登录记录的账号数。

## 告警与飞书

Grafana 每分钟求值。同步服务失败进入告警。收盘数据检查在北京时间 22:00 后核对交易日历、行情快照和回测日线。5xx 初始门槛为过去 5 分钟至少 10 次并达到全站请求的 5%，条件须持续 2 分钟。

飞书机器人凭据文件位于服务器的 `/opt/quantlab/logging/secrets/feishu.config`，第一行为 Webhook URL，第二行为签名密钥，签名未开启时留空。原文件由 relay 容器以只读方式挂载，原地修改后即时生效。告警组中启用了恢复通知。

```bash
cd /opt/quantlab/logging
docker compose exec -T feishu python /app/feishu_relay.py --test </dev/null
```

## 管理后台只读查询

默认不启用。独立制品由仓库根目录的 go.mod 和 app/ops 构建，使用本目录 ops.Dockerfile 以及 compose.yaml、compose.ops.yaml 组合。OPS_VERSION 指向核对过的本地镜像标签，OPS_GID 为 Gateway 专用附加组的数字 GID。宿主机用 tmpfiles.d 在开机前创建 /run/quantlab-ops，目录权限 0750，属主 UID 10002，属组 OPS_GID。先确认 UID 未被其他进程共享。适配器仅使用 Compose 内网，监听 query.sock，权限 0660。无需给 Gateway 加入 Docker 组或提供 Grafana 密码。适配器重启使旧游标失效。

Gateway 从 QUANTLAB_OPS_VIEWER_IDS 读取逗号分隔的正整数用户 ID。空值或非法项整体关闭。QUANTLAB_OPS_ORIGIN 为可信站点精确来源，缺省复用 MCP_PUBLIC_ORIGIN。QUANTLAB_OPS_SOCKET 默认为 /run/quantlab-ops/query.sock。变更需重启 Gateway。日志仅来自已有采集，服务通常仅保留错误级别。禁止为运维接口打开请求体日志和追踪采样。先验证未授权用户被拒绝、授权查询与撤权，再切换前端。回滚先清空查看名单并重启 Gateway，再回退静态包和 Gateway 版本，最后停用适配器，保留已有数据卷。

### 隔离验证

在仓库根执行 sh app/ops/isolated.sh。脚本仅使用随机回环端口的新容器，装入测试日志后调用隔离 Loki 的 flush，并扩大测试 ingester 读取时段以覆盖刚写入的历史样例。生产文件不变。设置 OPS_FE 为已安装前端依赖的绝对路径并提供 PLAYWRIGHT_PATH（Playwright 的 index.mjs 绝对路径）可追加浏览器联调。浏览器通过本机测试 Gateway 访问适配器，登录用户和账号状态由测试替身提供。

### QuantLab 回测任务

在审批的发布窗口先应用回测 0003_mcp.sql，部署 backtest_snapshot.py、backtest_window.py 及本目录预置配置。与原采集器共用宿主机目录和只读数据库查询。安装 quantlab-backtests.service 和同名 timer，重载 systemd 并先启动一次 service 创建 backtests/events.json。启用 timer，再更新 Compose 服务和 grafana-admin 组织预置。窗口服务仅内网可达，不挂载凭证。确认两个组织数据源 UID、原生授权、采集新鲜度、停采无值及原同步看板。

队列按实例所在环境汇总，证券数至少 1000 为 wide。当前按单进程 backtest 统计。精确终态从启用触发器开始，在最近 14 天内按毫秒左闭右开，截止最近成功采样。吞吐与分位数按抓取间隔估算，超过 7200 秒的分位数为下界。失联 45 秒移除 Worker，采集过期 60 秒屏蔽数据。检查单槽基线、RSS 与数据库等待后再启用双槽。资源紧张时用小主机覆盖降至一槽，排空重启并核对心跳；停用新 timer 和窗口服务前先撤回专用面板及其数据源，保留历史事实。

多实例使用同一回测库时，每个实例须配置独立 Queue.Instance，默认 backtest。命名使用小写字母开头的字母、数字、下划线或连字符，最多 32 位。禁止放入账号或任务标识。配置 3 是每个实例的消费槽数。环境级排队不随实例重复计数，实例筛选只影响心跳与利用率。进程 RSS 仍采集本机 quantlab@backtest.service。
