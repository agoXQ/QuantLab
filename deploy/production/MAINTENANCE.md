# 独立股票资料、交易日历与复权因子维护

`market-maintain` 与 `market-sync` 分开运行，不会阻断日线任务。各类任务有独立数据库锁、完成记录，并按 API 持久化最近请求时间。请求至少间隔 65 秒；重启后不足 65 秒会退出等待下次运行，不会清掉限速记录。收到小时/每日额度或权限错误时立即退出，不做密集重试；下次任务保留已完成进度。实测一分钟额度不意味着没有小时、每日或长期权限限制。

## 维护内容与时间（均为北京时间）

| 实例 | 计划 | 内容 |
|---|---|---|
| securities-L | 每天 21:30 | 全量上市股票名称、交易所、行业、状态等 |
| securities-D | 每周日 22:45 | 退市股票资料 |
| securities-P | 每周日 23:55 | 暂停上市资料 |
| calendar | 每月 1 日 18:00 | 配置起始年到下一年的交易日历 |
| factors | 每天 22:00 | 为已有日线日期补历史因子，并刷新最近 7 个自然日 |

每个定时器还会随机延迟最多两分钟。三个股票状态任务至少错开一小时，尽量适配之前观测过的低额度，但实际可用性仍以 API 返回为准。任务超时为 6 小时，小时额度报错后由下次运行继续。历史因子按日期从早到晚补齐，历史未补完时，新数据可能要等待后续批次。

股票资料同一状态当天完成后不重复请求，名称更新不会清空已有行情。日历按年检查完整性并缓存 28 天。接口失败时保留已成功保存的资料，不改成空值。

复权因子存入 `market_adjustment_factor`，每个交易日与完成记录 `market_factor_day` 同一事务提交；只有该日所有已有日线代码均能匹配到因子才算完成。未知因子不能用 1 代替。**本次只建立因子维护库，不自动切换当前原始日线查询、训练或回测的价格口径。** 后续接入复权计算时还需明确基准日期、数据版本及成交价格语义。

## 已部署服务器的轻量更新

不用重编译和上传整套前后端。在 Mac 项目根目录执行：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/market-maintain ./cmd/market-maintain
scp bin/market-maintain deploy/production/maintenance-run.sh deploy/production/quantlab-maintain* root@43.139.151.228:/tmp/
```

在服务器 root 终端执行：

```bash
chmod 755 /opt/quantlab /opt/quantlab/deploy /opt/quantlab/deploy/production
install -o quantlab -g quantlab -m 755 /tmp/market-maintain /opt/quantlab/bin/market-maintain
install -m 644 /tmp/maintenance-run.sh /opt/quantlab/deploy/production/maintenance-run.sh
install -m 644 /tmp/quantlab-maintain@.service /tmp/quantlab-maintain-*.timer /etc/systemd/system/
systemctl daemon-reload
```

先单独更新上市股票资料，补齐名字：

```bash
systemctl start --no-block quantlab-maintain@securities-L.service
journalctl -u quantlab-maintain@securities-L.service -f
```

随后可以分别启动日历和因子补数：

```bash
systemctl start --no-block quantlab-maintain@calendar.service
systemctl start --no-block quantlab-maintain@factors.service
journalctl -u quantlab-maintain@factors.service -f
```

它们使用现有 `/opt/quantlab/.env` 的 Token，以及 `/opt/quantlab/market-sync.env` 的数据库连接和固定历史起点；日线请求间隔、7800 次预算仍只属于日线任务。维护任务采用独立的 65 秒限速和六小时运行上限，多个机器共享 Token 时仍需统筹账号总额度。

检查单次任务成功后，按需要启用：

```bash
systemctl enable --now quantlab-maintain-securities-L.timer quantlab-maintain-securities-D.timer quantlab-maintain-securities-P.timer quantlab-maintain-calendar.timer quantlab-maintain-factors.timer
systemctl list-timers 'quantlab-maintain-*'
```

全量 `deploy-production.sh` 也会构建新命令并安装这些单位，但不会自动启用新定时器。更新过程中会停止维护任务；更新后需重新启动已选择的 timer。

## 验收

```bash
go test ./cmd/market-maintain ./app/market/infrastructure/provider/tushare ./app/market/tests
# 只指向独立可丢弃测试数据库。
MARKET_MAINTAIN_TEST_DSN='postgres://postgres:密码@127.0.0.1:15459/maintain_acceptance?sslmode=disable' go test ./cmd/market-maintain -v
```

本地集成验收通过模拟 Tushare 和独立 PostgreSQL 验证股票名称、因子匹配及完成记录、完整年度日历写入。未在服务器执行，不代表当前 Token 的持续额度或未来年度日历可用性已获保证；日历未完整发布时保留已完成年度，下次续跑。
