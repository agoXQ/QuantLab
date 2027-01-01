# 策略卡片和详情 · 前端发布记录

2027-01-01，retained-v2，唯一成员 streamline-strategy-cards-and-detail。已获产品验收，见 [review.md](review.md)、[报告](test-report.md) 和[验收复查](evidence/deploy-v1/prepare.json)。下列执行计划仅在各步检查放行后生效，结果按时间追加。

## 交付范围与基线

- [清单](evidence/test-v1/out-freeze.json) R 05fa49f3f81288b3cad0b2b28768f7c325e39ec4d96f028a6e2e1696be35cf15，H 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，源 147a4f5fd56e66cc850c80089adde965b3b88dc5。从 P 到 H 的完整差异 SHA-256 672a77b8eb8c3f7b1b3d34a7e802f1678e5e5e9d912ae4c715585e55d825befa。仅 QuantLab-FE，沿用现有 API，不改 Go、配置、数据库或历史记录。
- [双仓同步和 GitHub 预检](evidence/deploy-v1/baseline.log)。首次 fetch 和基线脚本复读前后，规格仓 origin/dev 均为 f81848c8e9279cb536160b10862a5287cf430f99，前端均为 da55eb1bf177328e5d425777e4694ff3604eac66。旧值均在新历史内，H 首亲为前端 dev。共享工作区另有改动，未 pull，未混入。规格仓仅存证。
- github.com/agoXQ/QuantLab-FE，refs/heads/dev，分支 protected=false、push=true，无仓内自动发布工作流。默认 HTTPS 无交互登录不可用，改用现有 gh 凭据助手单次调用，快进预演通过。按 FLOW.md 手动目标流程，验收后以 merge-strategy-399d53e5-0101-01 按实测 M 条件快进，先 begin，再读回实际提交并 record。禁止强推，拒绝或不明时查原尝试。
- [只读现场](evidence/deploy-v1/preflight.log)。目标 prod/quantlab.wang/web，QUANTLAB_URL=https://quantlab.wang，SSH 端口 22。域名正常访问、固定生产源站 TLS 和服务器 current/index.html 三者 SHA-256 均为 8b840c12ca705a6f7ce8bf38bb7d0903e5486c218a6a454c07ccc6e0db90ca7b。P=da55eb1bf177328e5d425777e4694ff3604eac66，修订 sql-0b46dae-da55eb1-05，见[上版依据](evidence/test-v1/baseline.md)。活动链接 inode 655892，ctime 1798787500，之前的 -04 目录由 -05 修订沿用。若指向、修订或链接身份变更，重新核实。
- 回切材料为 /var/www/quantlab/releases/sql-0b46dae-da55eb1-04，入口指向的四个资源可读，1829 个文件全量读取，排序后 sha256sum 清单摘要 2214cbda1774a3686759a512455ca264728dc62e4eb5b3cd0c6e5d8d307df2ef。该目录保留不改。预检剩余 19789901824 字节。

## 制品与执行边界

- 复用同一 H 的 [build 导出](evidence/test-v1/out-export-build.json) 和 [test 导出](evidence/test-v1/out-export-test.json) 中的独立 npm ci、lint、tsc、VITE_FORWARD_ENABLED=true 构建及浏览器验证。额外 npm run test:formula [5/5](evidence/deploy-v1/formula.log)。sync-web.sh 和 verify-web.sh 的 bash -n 通过。入口非空，引用资源存在，API 为同源 /api/v1。依赖库中的 localhost 用于 URL 回退或校验，未发现开发 API 地址及常见凭据特征。
- [核包脚本](evidence/deploy-v1/artifact.py)及[回读](evidence/deploy-v1/artifact.log)。在 /Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/validation-1609-build 内封装 web-399d53e5f10e.tar.gz，1416439 字节，SHA-256 e21a6065ae2deae489b03c39c014d18daea6bd29b90eea2ba5823921ad557353。123 个文件逐一对照验收清单并解包回读。该包是验收制品，无本地临时打包目录。
- 生产尝试拟用 web-strategy-399d53e5-0101-01。原版 sync-web.sh 会重建且未持生产锁，按同一静态目录切换流程使用锁内精确包方式。禁止直接运行会替换已验收包的命令。未授权前不上传、不写生产。执行前再次 fetch 两仓、检查历史、复核生产与实际合入点，校验包，取得 production 放行，登记 begin。
- 在服务器非阻塞独占 /run/quantlab-install.lock、/run/quantlab-release.lock、/run/lock/quantlab-formula-release.lock 三锁内，复核本次授权、尝试、主干、双仓基线、链接身份、旧目录摘要、nginx -t、空间和健康。异常即停。使用唯一临时路径，记录主机、文件身份和用途，上传原包并核 SHA-256。解至全新版本目录，保留旧版缺失分包，逐项再验清单。首次切换前复读 current，使用同目录临时链接和 mv -Tf 原子切换，持锁到验证完成。
- 冒烟包括 verify-web.sh、健康响应内容、/、/strategies、/trainings、/backtests、深链刷新、模拟盘、关键 JS 和 CSS 的 MIME 与摘要、新旧标签页分包和控制台。验证策略卡片、公式预览和历史链接，公开生产验证不提交帖子或任务，明确记录权限限制。
- 失败停止，若仍为本次版本且授权覆盖回切，重验旧目录和摘要，原子恢复旧路径并复查路由、入口、旧分包和健康。已切至第三方版本不得覆盖。断线或结果未知先查询，禁止重发。失败保留证据，成功核实回执和临时文件身份后仅清理本批临时材料，保留正式目录、制品及工作树。

## 执行记录

- 2027-01-01 发布准备通过。生产待授权，尚未上传、切换或归档。

- 2027-01-01 16:22 CST 通过[合入意图](evidence/deploy-v1/begin-merge-result.json)，再次同步两仓，旧基线与预期值一致。[推送保护](evidence/deploy-v1/merge-guard/pre-push)核对唯一远端、分支、旧值和新值后普通快进。实际[远端回读](evidence/deploy-v1/merge.log)与 H 一致，已记[合入回执](evidence/deploy-v1/record-merge-result.json)。后续不得重复推送。
- [合入后复核](evidence/deploy-v1/post-merge.log)中规格仓保持 f81848c8，前端同步前后均为 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd。生产目录、链接身份、入口和全量摘要均未变化。制品复验一致。[目标状态](evidence/deploy-v1/status-merged-result.json)仅本项待发布。
- [生产输入](evidence/deploy-v1/production.json)与[检查结果](evidence/deploy-v1/production-check.json)已保存。退出 3，仅缺本项 production 授权，未开始生产操作。继续时先确认本批决定，按最新远端、生产和包摘要复核，条件不符则停止。

## 生产结果 · 2027-01-01 16:27 CST

**已发布并验证通过，无回切。** 当前版本 399d53e5f10e828b2f790f39dfc79b05cc4b0dbd，生产修订 web-strategy-399d53e5-0101-01，入口 SHA-256 0180245b27f9feb5064668f871b8ee93dddadd832ff40a632ab2fe9789e3c750。此前待执行的记录为准备阶段快照。

- 用户授权原文见 [review.md](review.md)。[双仓和生产复查](evidence/deploy-v1/pre-execution.log)、[切换前演练](evidence/deploy-v1/dry.log)、[锁内授权](evidence/deploy-v1/production-locked.json)、[操作登记](evidence/deploy-v1/begin-deploy.json)均通过。规格仓 dev 始终 f81848c8e9279cb536160b10862a5287cf430f99，前端 dev 始终与 H 一致。
- [执行器](evidence/deploy-v1/driver.py)和[主机操作](evidence/deploy-v1/web-host.py)使用 SSH 内存流传输精确制品。持三锁验包、回读全部 123 个文件与原 assets，复核双仓、旧版和授权后切换。16:27:16 激活，16:27:57 完成验证，退出 0。[执行日志](evidence/deploy-v1/execute.log)及[成功回执](evidence/deploy-v1/record-deploy-result.json)。
- [浏览器](evidence/deploy-v1/public.mjs)实测切换前打开的策略广场能进入策略 95，切换后新开并刷新详情，真实公开接口成功，7 类公式入口与版本对比可见，无旧跟踪或关联训练项。JS、CSS 的响应类型和入口资源摘要正确，未捕获页面运行异常。verify-web.sh 访客登录跳转、模拟盘竞技场，以及首页、策略、训练、回测和健康检查通过。[另外 6 组](evidence/deploy-v1/author.mjs)使用生产静态资源与浏览器模拟数据，验证历史版编辑、训练和模拟盘入口边界、访问权限、旧地址和回测跳转。未以真实作者身份发帖或执行交易。
- [切换后核实](evidence/deploy-v1/after.log)确认 current 已指向 /var/www/quantlab/releases/web-strategy-399d53e5-0101-01，入口摘要一致，内外健康均为 ok。生产站点临时链接 /var/www/quantlab/.current-web-strategy-399d53e5-0101-01，设备 64514，inode 674269，已通过原子重命名成为 current，原临时路径不存在。远端可用字节从锁内 19788550144 到完成时 19737452544，后续复查 19737395200。仅增加正式版本及保留的旧分包。无上传包落盘、临时解包或本地打包目录，无待清理项。保留原版本、验收包、分支和工作树。
- 前端代码已在远端 dev，复核后跳过重复推送。封存后从最新规格仓 dev 单独提交本变更归档、strategy-card-actions 和 strategy-detail-review，排除共享目录其余改动。推送前再同步，读回确认后仅释放本项前端占用。
