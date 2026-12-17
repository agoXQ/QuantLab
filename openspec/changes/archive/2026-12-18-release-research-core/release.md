# 研究核心生产发布

## research-core-a95551b-01
用户在 2026-12-18 确认六项及测试通过即上线，直接授权后续方案、测试、上线。受限发布仅针对 prod VM-0-11-ubuntu 的 strategy、backtest、mcp。主仓隔离候选 a95551b551b537a75f673263d8a99345d88c1e07，导出前 old=dev=reviewed=7b44942899364b7aa4ddcf6a5e6545728c59bcbd，生产三个运行摘要与该提交的 Linux amd64 重建一致。制品 SHA-256 c3e06ebab4a06f1285f6c2059b429099f03b81e318f3e16f8ac137cbfe475e60。

|程序|生产及回退 SHA-256|候选 SHA-256|
|---|---|---|
|strategy|a72c34a29fbaabd2859da41d58fde67ea37b97aafdc06783422ed0764b9b0ae6|2497e2a30d9c2cb5b88114ab1cc9a20f35838f9e899b05211d83694d752bfdbe|
|backtest|b02fd9ebb5490eea846ebee7d3ba43fb191cf0565d61171b75b07b6dd980d400|4c802a4111a2ee47afbaefcee8fdf5d382d577b681b64ef71dac5a70cce74fa0|
|mcp|d98e5890e4abb3d0955108f494983cb42240fdbf6b6f70e2b3d7e270a2a26f15|ef94c2d13bc8d7e36f9f371abf2ba6514bb23fafba5c80bf031032e1f13b3cad|

独立程序 Formula、Gateway、Market 与历史回执相符，与此次 dev 编译不同，排除出发布集。前端 3f8b9b6 验证兼容，不更换。未使用全量安装脚本。没有 SQL 迁移、行情迁移或历史补数，不触碰数据库备份。现场检查无在途请求或未消费有效预检，旧程序 root 755，服务以 quantlab 运行。系统盘临时占用按单个文件原子切换，保留至少 10334765056 字节，无持久设置。扩容盘仅存独立的程序副本及临时上传区。

持有 release 和 install 双锁时重验 dev、当前任务、制品和目录，保留原程序。预留两分钟，先停 MCP，排空后停回测和策略，依次启动策略、回测及 MCP。核对 8084/8085、8092/8093、8190/18100、网关、发现端点及仪表盘。失败停止入口，确认无新任务后按同样顺序恢复已校验旧程序，不能用旧程序重试新历史税率任务。异常先核对现场。成功后检查 MCP 只读指引、公式和历史摘要。生产验证禁止新建用户策略或提交真实任务。

发布前只读汇总（表名、条数、对行内容按确定顺序计算的校验值）
```
job|13|759b7285eccaf83dd69d7a93d995f299
report|7|0328b6c151a36f559841991718cf0664
trade|175|be85d740f0f1d057b4a295e1fb0fdfd1
```

2026-12-18 +08:00，双锁内 old=dev=reviewed=7b44942899364b7aa4ddcf6a5e6545728c59bcbd，生产准入复检通过。三个旧版程序按表中摘要复核保留。临时目录位于 /srv/quantlab-data/research-core-a95551b-01 下，设备 64528，父目录 inode 2621441，stage inode 2621443。01:48:42.711 停服，01:48:48.978 六端口恢复，01:48:51.453 校验成功退出 0。MCP PID 2491444，Backtest PID 2491388，Strategy PID 2491334，运行摘要均与表中候选相符，自动重启均为 0，启动日志未检出致命错误。网关、Nginx、发现端点和仪表盘成功。上线后两次核对历史汇总均与发布前一致，未创建真实用户任务。

线上 MCP 2026-12-18.2。formula_check 的 HOLD_DAYS>=4 作为 sell 通过，作为 selection 拒绝 CONTEXT_NOT_ALLOWED。FILTER(CLOSE>OPEN,3) 编译通过且说明需要历史证据 STATE_HISTORY_REQUIRED。research_guide 实测包含历史税率、佣金与 coverage.examples。客户端若缓存旧工具契约需刷新。

系统盘上线前后可用字节 10736472064 和 10735398912。校验文件身份、进程和容器引用后仅清除本轮临时上传包、三个临时二进制和空 stage，系统盘清理前后均 10735230976，扩容盘从 79357046784 到 79687770112。保留回退 old、验收导出和测试证据。清理后服务 active，公网发现端点 200。无行情迁移，无数据库备份操作。
