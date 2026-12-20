# 模拟盘联合交付 forward-c359d99-9b3528a-01

用户原话「直接用上个交易日已经补完的数据验证不就行了吗？验证通过就上线吧」。验证通过见 test-report.md。生产 VM-0-11-ubuntu，quantlab.wang。仅单实例 Backtest、Gateway、模拟盘增量表、独立签名密钥与开关、前端。禁止重部署其他服务或改写行情数据，不预置账户、比赛。

## 实测基线
- Backtest 运行和磁盘 SHA256 78eaea234b62e9f0b703ff37802aceb417ee2a5bf2ffdae7f816e10b8e41ea5c，对应 d871665。Gateway 4a722ff50d16bbe1d8d1bcde739090a1bf8fbc4c6a18f87213c28431d6a309eb 对应 90a856d。与 12 月 19 日两份部署回执逐项一致。至 e9e033e 对应两个服务目录无差异，期间 Formula 已分别上线 ce81bf1 和 32b2676。按组合线上交付内容映射至 e9e033e，保留共同依赖中的已发布修复。
- Web /var/www/quantlab/releases/screener-e743721-01/dist 首页 9721bde2f6a31bfab799cd60c1169cfc9e1546cc367913aba62b5aa9d1937b8c，对应 e743721，至 181a90d 只增加归档。系统健康，12 服务，11 定时器，22 GB 可用，数据库 286 MB，未见运行中回测。
- 两主仓、隔离仓和基线脚本 fetch 后 dev 为 6d06bd4 和 9b3528a，均已包含。只用隔离构建 run 2，后端 c359d99 forward.tgz e2fe120b151f527bb10013f5d395583c5210f9219071e2505ab866e31c8c554a，前端 9b3528a web.tgz 273b8235e975e2ee7f1bd405cacc6f50d92dd5886964285094cc905a7c26f6f0。

## 切换与回滚
锁内复核远端和生产准入、进程文件、入口与链接、回测空闲。数据库备份 pg_dump 并校验，备份程序和链接。事务增量建表。独立服务环境文件，原子替换后逐个重启，仅短暂影响两个服务。验证 RPC、公开赛列表、私密权限和健康后，按 sync-web 保留旧资源原子切换链接。校验路由、清单、日志。异常停止，若仍为本次版本则逆序回切链接、环境及程序，复核健康。新增空表向后兼容，保留数据，不自动覆盖数据库。
锁内预检首轮在只读查询后远程标准输入被占用，尚未开始切换。复查仅有两个暂存包，无新增表、开关、备份或程序变更。隔离脚本输入后继续同一交付的预检。

## 生产回执 forward-c359d99-9b3528a-01
2026-12-20T21:53:19+08:00 DEPLOYED QuantLab c359d993d6eed0de1368313d59ac70418c9382f8
2026-12-20T21:53:19+08:00 DEPLOYED QuantLab-FE 9b3528a258d0b23bfc6b184699a811b14ee9b729

锁内复核两仓通过。制品清单、旧程序和数据备份通过，备份保留于 /opt/quantlab/backups/forward-c359d99-9b3528a-01/previous，backtest.dump SHA256 d6827c2e398b75c0d3b1025e1c14caf61ad6b46db936f908488cedcbf273f290。增量建表成功。仅忽略 macOS 文件扩展属性。Backtest PID 2638723，Gateway PID 2638804，运行程序哈希与制品一致，NRestarts 为零，日志未发现启动失败。12 服务、11 定时器，Nginx、健康、仪表盘和匿名访问限制通过。未创建用户账户或赛季。
前端 current 指向 /var/www/quantlab/releases/forward-c359d99-9b3528a-01。完整清单通过，旧 539 个资源全保留。verify-web、公开赛接口、Chromium /forward/arena 加载与刷新、16 个资源响应和 MIME 通过，无页面错误，私密页匿名跳转登录。没有使用用户身份在生产创建策略或从真实旧标签页切换。未回滚。
