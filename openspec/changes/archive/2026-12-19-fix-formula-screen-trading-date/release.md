# 生产交付 screen-date-32b2676-3f12288-01
范围仅 VM-0-11-ubuntu quantlab@formula 与 https://quantlab.wang 前端。用户「确认，采用两仓最新 dev 基线，按你的方案修复，测试通过后只上线 Formula 服务和前端。」对应本次需求与任务，必要验收结果见 test-report.md。未批准其他服务、数据库或配置变更。
## 版本与目标环境
两主仓和两隔离树 fetch 前后 dev 一致，check-baseline old/dev/reviewed 为 QuantLab 2f8e5bb、QuantLab-FE fb1c35c。生产 Formula PID 907786 和磁盘 SHA256 0d1d89e5f17048b1ec5f7a1fe1c99c6c39ac293079cb82a822e5f9bbc8840e2e 对应 ce81bf1，至 2f8e5bb 仅归档。前端 /var/www/quantlab/releases/grafana-90a856d-fb1c35c-01 入口 fb72445c0d8709f9820fac006b93e3922656dd8ff0b4b3a190fc0a8cbf6778fd 与前次交付一致。12 服务，11 定时器，22G 空间，nginx、TLS、healthz、交易日历及 12 月 18 日单股筛选正常。
- 32b2676 Formula 4dbbb56eb89eb622b1757a8b3b97df31d19a39c17b622373702fb60ad3b5b313
- 3f12288 web.tgz bae29011775337fe33a097aa1a1498227ec0334ad6f571d5238253439b75e4dd，入口 ce3936811577aaafd8eee1e686954e7f8b873f690059602ccbf57faed51e30e6，清单 69652b958862d6491a9728cb89f7e152494d6c39efd9d28b2afd98d44ade7e22。
## 步骤与回滚
生产加 install 和 release 两锁，重取两仓基线，复验生产准入和旧版摘要。使用同一制品，备份旧程序和链接，先原子替换 Formula 单服务重启（短暂不可用），检查显式和缺省日期。再按 sync-web 方式保留旧资源，原子切换 current，核对清单、路由、端口和健康。失败即停，若仍指向本次版本则逆序恢复链接和程序，复核健康；无数据库迁移。

## 生产回执
2026-12-19T18:40:56+08:00 DEPLOYED QuantLab screen-date-32b2676-3f12288-01
2026-12-19T18:40:56+08:00 DEPLOYED QuantLab-FE screen-date-32b2676-3f12288-01

锁内 fetch、check-baseline 和两仓 production 均通过。旧程序、备份 /opt/quantlab/backups/screen-date-32b2676-3f12288-01/previous 摘要一致，旧目录保留。仅重启 Formula，PID 929922，NRestarts 0，8081、8098 正常，程序和目标摘要一致，启动日志未见 panic、fatal 和连接失败。日历共 2907 条，上海 12 月 19 日默认与显式 12 月 18 日均返回 600519。12 月 13 日缺行 503，未来日 400，均未返回股票。12 个服务，11 个定时器，仪表盘及健康正常。
前端 current 指向 /var/www/quantlab/releases/screen-date-32b2676-3f12288-01，解包忽略 macOS 扩展属性，内容清单全部匹配。nginx -t、verify-web.sh、HTTPS 深链、5 个资源字节及 MIME 正常，旧 332 项资源均保留。匿名 Chrome 刷新进入登录，无 JS 异常。未用用户账号进入生产，也未在实际旧标签页操作。无需回滚。
发布后复核 dev 未变。计划分别将 32b2676 和 3f12288 快进至 dev，再于后端 dev 单独提交本次规格及归档。
