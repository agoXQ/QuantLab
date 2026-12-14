## 版本与目标环境
2026-12-15 仅前端 QuantLab-FE d3555ec5f42ee85bd53f4b5adb5207adc88c4a53，目标 https://quantlab.wang。根据部署文档、上次线上回执、域名和主机入口一致性核实生产机 43.139.151.228，SSH 22。未涉及后端、数据库或服务重启。
主仓 origin/dev 拉取前后 13add297e785ec4971f4eec796984fc4ae8ffd47，前端均为 0de0924e3781a2f36d710756a4b12aedc18d40a8，均无历史改写。候选包含前端 dev。03:15 实测 /var/www/quantlab/releases/panes-7c069fb-0de0924-01 与上次归档版本和 78 个文件一致，站点和线上入口 SHA-256 a20cb1e344515e569ea006ca8b93a5e2c190b070d9434ae9393273cde42620bf。Nginx 配置及网关健康正常，磁盘可用约 21 GiB。
独立生产构建 run 5 与验收提交、树一致。保留已上线 VITE_MARKET_BREADTH=true。run 4 未含此开关，保留原记录，不上传。run 5 包 d6b44d833a0062d75c3092969a82234fdd85ecccba7e18a4cee58993c4eac6ae，清单 3644ad747f872ad1bec6f3f208549d6dd2f92a0ef9d9d3ed1c6cfe00b1329912，共 78 文件。npm ci、构建、包内容与入口引用核验、相对 /api/v1 路径及本地生产包 3 倍触屏模拟通过。全量 npm run lint 唯一报错为 scripts/chart.browser.mjs:144 未使用 i，基线与候选文件对象均为 30c5729051c815bc530f81ebdc205f73e0e46e62，用户明确仅豁免这一条。
## 发布步骤及回滚条件
尝试 web-d3555ec-20261215-01。按 sync-web.sh 的独立前端流程在隔离副本增加验收包校验、双锁、旧站点备份及当前目标比对。保留旧资源，原子切换链接。本机验证失败且 current 仍是本版时立即切回已核验的旧目录。其他异常先核实实际状态，禁止覆盖第三方发布。核验所有文件、路由、健康响应和旧标签页。
## 授权记录
用户回复「可以，第二版验收通过，把 d3555ec 发布到生产环境。」 用户另答「允许仅豁免这一条，继续发布 d3555ec」。
## 执行结果与冒烟验证
2026-12-15 03:17:11–03:17:12 +08:00，prepare-release、production 通过，执行前复拉两个 dev 均未变化。生产双锁内复验旧版、备份和包哈希，原子切换至 /var/www/quantlab/releases/web-d3555ec-20261215-01。/opt/quantlab/backups/web-d3555ec-20261215-01/previous.tar.gz 已可读并与旧目录逐文件比对，SHA-256 7a327a9aa351082b56ee485eba29bf6fe77981addcd4638d9f944be26f9dfa88。旧目录、旧分包均保留。GNU tar 忽略 macOS 扩展属性，78 个发布文件切换前后均校验通过。无回切。
公开 HTTPS 的 /、/trainings、/strategies、/backtests 与 /healthz 通过，健康内容 status=ok。入口 SHA-256 de78894c795a208852f0a8fe29241bc1e52f579329491fb15aa5c4ba66fa9730，JS、CSS、训练、图表及行情分包 HTTP 200，类型正确且与产物字节一致。Chromium 刷新行情页可见市场宽度，策略页可用，匿名训练正确跳转登录。切换前打开的旧首页能加载旧 StrategyList 分包且无脚本错误。无真实生产账户训练操作，使用本地生产包与模拟接口完成触控复验。
归档计划：先将前端 d3555ec5f42ee85bd53f4b5adb5207adc88c4a53 快进推送到 QuantLab-FE dev 并复拉核验，再从 QuantLab 最新 dev 单独提交本次归档和 chart-subpanes 规格并推送核实。保留开发工作树和分支。
