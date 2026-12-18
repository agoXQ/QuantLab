# 2026-12-18 生产发布
用户对五项工作明确直接授权。后端 dev 8c80ac6b3427f8493e03a4b7d6e9d71da42e0594 对应生产旧版 Backtest 0b2e92f、BaoStock 81882fe 加归档。程序 SHA256 3bce6189ce1ef911c2c85db2792473d0f0028899bdb0cfd6bae4e09461b8a27c 与 f4708fdba029fc15042344a4e063aa22e1515f1abe4bd2c2a71beb8cc431cab4，MCP 不替换。目标 9da66cafacdfff2d527064eab8ca66a2f7961f6a。仅安装 Backtest、独立补数脚本、systemd 服务和每日计时器。已核对全量与行情专项脚本含不相关服务，采用独立入口。使用既有虚拟环境及 market-sync.env。定时任务在上海时间 21:40 加 0 至 120 秒随机等待，最近七个交易日、六指数及沪深缺口证券，每晚最多 64 只，失败间隔 15 分钟重试一次。原有备份、行情和业务记录不动。
制品与组件 SHA256
```
6763e2d5ba4d522cf5a487e4f60d95f5f3787e87a40bbb744a1ce4da03b34e6b  backtest
3ad811252849dd44b4ef0b7b47e6fa06bbee2501653a30883eea79427fa95b4c  incremental.py
30249a73f8e26756b22b91ce056271c5bac2e18478b2c936d9919135d2a1ab8e  probe
95a2bcf3af5fcba05f1921fb4f2189e238e0114951e429ac33ba6f644f7b1516  quantlab-verified.service
93635c8a5f4ae383b991a6c3de4d74f01eff104eb372e1a429a8ea21b3943395  quantlab-verified.timer
f4708fdba029fc15042344a4e063aa22e1515f1abe4bd2c2a71beb8cc431cab4  reconcile.py
6ded74e76778caa2fa0001ff5c3d0dfebd8121fcc0c0a62afafb3710c94f08ff  verified.tgz
```
双锁下核实目标、前置版本、空闲与磁盘，启动前系统盘空闲 10721611776 字节，发布底线 10334765056 + 单文件空间。登录 BaoStock 写入独立上市资料后用候选只读探针检查。通过才短暂停 Backtest，原子替换，验证程序与 HTTP，复核后启用定时器。异常停止扩大范围，停用计时器，空闲时从本次扩容盘 old 回退，保留历史证据，不将含新证据的在途任务交给旧版。
发布前摘要
```
job|13|759b7285eccaf83dd69d7a93d995f299
report|7|0328b6c151a36f559841991718cf0664
trade|175|be85d740f0f1d057b4a295e1fb0fdfd1
```

## verified-replay-9da66ca-01
2026-12-18 14:03:23 开始，写入独立 5223 条 IPO 记录，3 条退市状态与现有池不一致暂不采纳。14:04:28.855 至 14:04:30.439 切换 Backtest。前后只读探针均通过，60 股缺口 9 降至 0、停牌 9，上市前剔除 128 天，9 月沪深 300 含预热 33 条。14:04:35 HTTP、进程、历史摘要、计时器启用成功。14:05:09 追加手动触发，IPO 无重复，指数 42 条无重复，股票采集前后发生会话错误退出 1。独立重新登录后 11 股皆能取数。14:07:21 停用本次新增服务及计时器，保留通过验证的 Backtest，实测程序和脚本与该版摘要匹配。保留失败记录，限定补丁只替换增量脚本。
第二次生产操作仅替换 incremental.py，SHA256 a86bfd12cbe8a054cab714021fe0eb81543dab8d8d0322abc729eb4398f421d8。保留当前脚本，先手动执行成功后启用计时器。失败停任务并恢复脚本。生产基线 9da66cafacdfff2d527064eab8ca66a2f7961f6a，远端 8c80ac6b3427f8493e03a4b7d6e9d71da42e0594 为其祖先。

## verified-increment-f9fd04f-02
2026-12-18 UTC+8 14:10:19 至 14:11:05，生产双锁内确认 9da66ca 全套组件、上次回退状态及历史摘要，保留 old.py，仅更新 incremental.py。已停服务当时未载入，reset-failed 提示 unit not loaded，随后真实启动成功，Result=success、ExecMainStatus=0。上市资料 5223，无重复写入。平台仍上市而 BaoStock 给出退市日期的 688121、688496、002717 本次不导入。近七交易日 12 月 9 至 17 日，六指数 42 条无重复写入。11 股 68 条新增，39 条匹配、26 条核实停牌、3 条仅观测。总计 119453 条证券日，重复 0。计时器 enabled/active，计划 21:41:48 首次自然触发，尚未观察自然触发。
14:11:19 复验新程序进程摘要正确，NRestarts=0，启动日志无错误。只读探针 3.44 秒通过，严格预检 60 股原缺失 9 现为 0，9 条停牌，上市边界 128 天，2025 年 9 月沪深 300 研究模式含预热 33 条，严格模式仍拒绝无时点证据。既有 13 任务、7 报告、175 成交与原始行情样本摘要不变，未新增生产用户任务。Market、MCP、Backtest 正常，OAuth 发现 HTTP 200。仅本轮 stage 清理，旧程序和脚本保留，磁盘空闲 10735697920 和 79454752768 字节，未动数据库备份。
