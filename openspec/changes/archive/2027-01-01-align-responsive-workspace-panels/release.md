# 工作台与同类页面布局发布

2027-01-01。唯一成员 align-responsive-workspace-panels，整版 4951d10bc53cfab0e630edf00f9077010f9559a9ee2185160e59991e7e042167，候选 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24。[验收报告](test-report.md) 与 [用户决定](review.md)。用户原文「确认验收候选版本 1977399，继续合入 dev 并发布到生产环境。」覆盖本版验收、合入 dev 及生产前端发布。不同版本不沿用此决定。

## 目标与计划

- QuantLab-FE 的 refs/heads/dev 手动发布至 prod/quantlab.wang/web。无服务、接口、配置或数据变更。规格主仓仅推送该项归档。两仓 [基线](evidence/deploy/baseline.log) 拉取前后分别为 5a7f284e221a84f7d550ac9eaad7042bc234badd 和 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，历史连续。候选首亲为前端 dev，差异摘要与测试清单一致。无待发项或未决尝试。GitHub push=true、protected=false，无合入触发生产的工作流。
- [生产预检](evidence/deploy/preflight.log) 已核实 https://quantlab.wang、SSH 端口 22 的源站 TLS 与 current 入口均为 0180245b27f9feb5064668f871b8ee93dddadd832ff40a632ab2fe9789e3c750，版本 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，修订 web-strategy-399d53e5-0101-01。Nginx 配置和健康通过。备份为保留的 /var/www/quantlab/releases/web-strategy-399d53e5-0101-01，1908 个文件清单摘要 5c7efb62e9e226aa4c1c6de12b349ce1ae7b8e7d9db17e315a2834056ae99e81，原链接 inode 674269，ctime 1798792036。
- [核包](evidence/deploy/artifact.log) 复用验收构建目录 web-1977399120d4.tar.gz，1416418 字节，SHA-256 fdf2e5c8499f53a8b5838e3469bb95ef951355130baca3c8942d18a9f84063d6，123 个文件与验收清单一致，入口资源和同源 API 检查通过。sync-web.sh 与 verify-web.sh 语法通过。原同步脚本每次重建且没有生产锁，本次沿用上版锁内精确制品流程，旧资源保留。
- 合入操作 merge-panels-19773991-0101-01，使用本地 pre-push 条件校验远端提交与新提交，仅允许指定快进。登记后推送，再读回核对。生产操作 web-panels-19773991-0101-01 单独登记。重新拉取双方 dev，持服务器三把发布锁，核对链接、旧文件、清单和生产授权，流式传输，校验新旧文件后原子切换。验证旧标签页、刷新深层路由、资源类型与摘要、健康、模拟盘及本次布局。
- 切换失败只在 current 仍为此次新版本且旧文件核验一致时原子回切并复验，不覆盖他人版本。中断先查询原尝试，未知不重发。保留新旧正式目录、构建制品与工作树。成功后逐仓封存，归档后复核两仓 dev。

## 合入结果
2027-01-01 [快进和读回](evidence/deploy/merge.log)确认 dev 已到 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24，原基线 399d53e，操作 merge-panels-19773991-0101-01。生产切换另行记录。

## 执行结果和验证

2027-01-01 北京时间 18:19:02 切换，18:19:29 完成验证，生产发布成功。唯一目标为前端，旧版保留，未触发回切。复核 [生产授权](evidence/deploy/production-locked.json)、[操作登记](evidence/deploy/begin-deploy.json)、[执行日志](evidence/deploy/execute.log)、[成功回执](evidence/deploy/record-deploy-result.json) 和 [现场读回](evidence/deploy/after.log)。

- 在三把发布锁内重新核验规格主仓、前端 dev、验收范围和旧版链接，确认未漂移。直接传输已核包到远端内存，123 项逐文件校验，保留并比对所有旧资源。当前目录为 /var/www/quantlab/releases/web-panels-19773991-0101-01。入口摘要 506cabd80e646c7fe7d3c94e2aa6567343df913f9504b990a1f43a184ed30c83 与构建产物一致。
- verify-web.sh、站内和公网健康、首页、工作台、排行榜、公式选股、训练、策略、回测、访客跳转和模拟盘竞技场通过。浏览器实测切换前的标签页能访问公开策略 95，切换后新标签页与详情刷新通过，接口为 200，脚本和样式 MIME 类型正确，无运行异常。
- 工作台使用真实线上静态资源与隔离的模拟接口，刷新后 11 种宽度均对齐，无整页横向溢出，末列可达。977×665 并排底边差 0，表内可滚 309 px。见[桌面截图](evidence/deploy/live-977.png)、[手机截图](evidence/deploy/live-390.png)。未操作真实用户数据。
- 生产临时链接 /var/www/quantlab/.current-web-panels-19773991-0101-01（设备 64514，inode 674251）原子改名为 current，原路径已确认不存在。无本次上传副本或临时打包目录。锁内开始前可用 19723612160 字节，验证后 19671617536，最终读回 19671535616。保留正式版本、旧目录、验收包及开发工作树，无发布临时项待清理。
- 远端前端 dev 已核验，无需重复推送。单目标封存以 archive-seals.json 为准，归档与正式规格从最新 QuantLab dev 单独提交并推送，核实后只释放本项占用。
