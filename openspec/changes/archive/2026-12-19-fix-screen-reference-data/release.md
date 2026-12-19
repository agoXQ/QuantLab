# Formula 单服务交付
2026-12-19，formula-ce81bf1-01。old dev、fetch、check-baseline 一致 52d60df8a08713ddb42c09ce6f31dc7477c77438，候选 ce81bf1482aaad09c897e0a94e9b3946e84508a1。仅 VM-0-11-ubuntu quantlab@formula，制品 0d1d89e5f17048b1ec5f7a1fe1c99c6c39ac293079cb82a822e5f9bbc8840e2e。实测 PID 1826915 和磁盘 SHA256 33bccb54e33f4f05583e4701de3e8e57a2255588806fb31a6f1f3c68c6e398f4，与 75c8ef08956ff67806afc34d72614bad68a24f3d 隔离重编逐字节一致，ed08f03 重编不符。旧版函数接口未找到 INDEX_CLOSE，普通选股 600519 成功。磁盘可用 22G，网关正常。
持有 release、install 锁后重查 dev、运行程序、磁盘和生产准入。校验并保留旧文件，原子替换，单独重启，检查端口、进程、网关、公式筛选。异常回切旧文件。无数据库、配置、前端或其他服务更新。

## 回执 formula-ce81bf1-01
2026-12-19 18:20:04 至 18:20:08 UTC+8。release 与 install 锁内重取 dev 仍为 52d60df，生产检查通过。旧程序和备份 /opt/quantlab/.formula-ce81bf1-01/previous 摘要一致。仅切换 Formula，PID 907786、磁盘和运行摘要与制品一致。8081、8098、9091 正常，NRestarts 0。Nginx 校验、两处健康接口和仪表盘正常。12 个业务单元运行，11 个定时器，启动日志未见 panic、fatal 或连接失败。
2026-12-18 行情，函数目录、600519 普通选股、沪深 300 指数及 REF、SECURITY('000001.SZ',CLOSE)、十日相对强度通过。快照 14072。六股样本相对强度大于零返回 600519、600036、000858、300750。没有执行用户私有策略。推送计划为先提交 ce81bf1 至 dev，验证后单独推归档。
