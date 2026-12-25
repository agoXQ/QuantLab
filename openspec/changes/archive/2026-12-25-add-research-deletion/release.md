# 策略与回测删除联合发布

2026-12-25 第一代预检。用户已验收 c7249f5、b1ed809 并要求联合合并上线。后端 1112ebf 后新增模拟盘归档 a081fc0a559b3ad35e3644c6b2af399f67507e6b，前端 5df1e93 后新增模拟盘保障 6342eac9c87be9e91987e3c58b6c0b69b733ef1b。两仓 fetch 前后分别为上述完整提交，基线脚本均退出 3，prepare-release 均拒绝，旧包不使用。
生产 43.139.151.228:22，HTTP 80。实测 forward-restore-6342eac-01，首页 f6ea46fc60959732103df59ea8455da1b61ae269ba0a70c66f102a226c3c5fd0。gateway ddb7f470、market ec099536 与上次生产记录一致。strategy 2497e2a3、portfolio 3dfebbf7、backtest 14fcb1a4。旧 release-versions 不代表当前生产。形态发布存在暂存和备份，未见目标文件切为该版本。未写入生产。

## 第二代 deletion-03f25c8-688a6b4-01
- 目标 root@43.139.151.228:22，http://43.139.151.228。两仓导出前、发布准备再次 fetch 和基线脚本均未前进。后端实测 gateway ddb7f470、market ec099536 由形态选股回切校验记录映射 1112ebf，至 a081fc0 仅 OpenSpec 归档，无运行差异，等效生产基线 a081fc0。前端实测链接及公网哈希对应 6342eac。形态选股已恢复原版本，本次不发布该功能。
- 后端 03f25c85ffd33a7066a6a3c0218e480adb412116 服务包 1a3195afdac1dd0871bfadc8dbf5bdc70d34558b60096a1a57beb7ccae057bdb。前端 688a6b4da061f02cd81ba9c343ac28a6b2d6c032 网页包 09cd48a9d3f66f4c8522aaf96e1b652c766185a33b6f6de93d6a303c2af4d539。验收与授权见 review.md。
- 变更仅覆盖四个服务和 Web，沿用生产安装及静态切换步骤，使用已校验制品，不触碰其他服务配置和基础设施。持 install、release 双锁重新核对远端与进程，检查活跃任务。备份 /opt/quantlab/backups/deletion-03f25c8-688a6b4-01，保留原网页、二进制、配置、单元、计时器和三库自定义格式备份并检查可读性。只加可空列及部分索引，遇锁等待超时停止。按组合、策略、回测、网关顺序逐个重启，预计各服务短暂不可用。校验真实进程、RPC、Nginx、健康、公开业务、匿名拒绝后原子切换网页，保留旧资源。任一失败停止扩大范围，确认仍是本次版本后回切链接并还原已换服务，保留兼容列，禁止覆盖生产用户数据。复验后封存及快进两仓 dev。

## 生产回执及冒烟

2026-12-25T23:46:12+08:00 DEPLOYED deletion-03f25c8-688a6b4-01。生产前、双锁内、生产验证后，两仓 check-baseline 分别为 a081fc0 → a081fc0、6342eac → 6342eac。制品原包传输，远端服务包与网页包摘要通过。解压忽略 macOS provenance 扩展属性，二进制及 112 项 Web 文件逐项核验通过。双锁持续至切换后公网浏览器验证结束。
- 服务器 /opt/quantlab/backups/deletion-03f25c8-688a6b4-01/verified 为时间回执，同目录 SHA256SUMS 文件摘要 511966a1b1226316df6b5188d81f10635ec2655a251e636172c7e8bc2f6fce19。三个 pg_dump 备份均通过 pg_restore 目录读取及完整解码，未对生产执行还原。旧配置、单元、定时器清单及原站保留。
- 归档令牌、回测隐藏时间和索引已就位。两列非空计数均为 0。34 策略、48 版本、0 组合、121 回测、95 报告、1 模拟账户切换前后相同。未使用真实用户身份删除数据。
- 四服务运行文件符合 bin.sha256，服务日志未发现内存降级、建表失败或 panic。12 个应用服务运行，四个目标服务 active 且 NRestarts 0。直连及 Nginx 健康、指标、策略广场 API、未登录隐藏请求拒绝均正常。
- Web current 指向 /var/www/quantlab/releases/deletion-03f25c8-688a6b4-01，首页公网与本机 SHA256 058411aa4079a98c864a6cbc499bf8f8a72020c054a4a60a2fa2d78e0eb922b9。发布前排行榜旧标签跳转策略广场、刷新、JS/CSS 状态及 MIME、新策略分包、私密路由登录跳转、模拟盘公开页面、verify-web 全部通过。未回滚。
- 计划先逐仓快进并核实 dev 包含上述代码提交，再在规格主仓归档并将正式规格和证据独立提交至后端 dev。保留工作树及分支。
