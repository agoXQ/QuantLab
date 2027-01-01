# 策略版本与详情优化 · 前端发布记录

## 版本与目标环境

2027-01-01，[验收报告](test-report.md) 与[整版清单](evidence/test-v2/out-freeze.json)对应前端 `a7b5752cbf8bdbe68dd1aa161491dacf356ace7f`。唯一成员 refine-strategy-picker-and-detail-layout，清单 d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70。仅更新 quantlab.wang 静态前端，使用既有网关接口。无后台、数据库、行情任务和配置变更。

- [两仓同步](evidence/deploy-v2/baseline.log) 规格仓远端 dev 拉取前后均为 6cb652c93dddaa8dc10d6587426e2d5a6fa9976a，仅存证。前端远端 dev 拉取前后均为 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24，是候选第一父提交，第二父提交 c10044d9aeeca266b3ebf71a53992cda880c4157。核对祖先关系与 check-baseline.sh 通过。共享工作区有其他编辑，未直接拉取合并或打包。
- [主机复核](evidence/deploy-v2/preflight.log) 生产提交 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24，修订 web-panels-19773991-0101-01。实际 SSH 目标与上版回执相同，端口 22，HTTPS 站点 https://quantlab.wang、指定源站 TLS 和主机入口 SHA-256 均为 506cabd80e646c7fe7d3c94e2aa6567343df913f9504b990a1f43a184ed30c83。活动软链接设备 64514、inode 674251、ctime 1798798742。预检可用字节 19671130112，内外健康检查均正常。
- [旧版核对](evidence/deploy-v2/backup.log) 保留 /var/www/quantlab/releases/web-panels-19773991-0101-01。上一版 123 个原始文件全部匹配归档清单。含历史静态资源共 1972 个文件，无符号链接，完整清单按路径字节排序的 SHA-256 为 412a2b95b3dd5040f5577b0edf254e239821e946d236593153de4b0f4e0d522b，已[独立复读](evidence/deploy-v2/backup-confirm.log)。

## 发布步骤及回滚条件

1. 仅针对 github.com/agoXQ/QuantLab-FE 的 refs/heads/dev。按 FLOW.md 手动交付顺序，产品验收后登记合入意图 merge-picker-a7b5752c-0101-01，仅允许按预期旧值快进。拒绝时停止，结果未知时查原操作，读回实际提交后登记回执。合入不会触发生产。
2. 生产操作须另获目标与版本授权。计划尝试 web-picker-a7b5752c-0101-01。仅在部署端同时持有 /run/quantlab-install.lock、/run/quantlab-release.lock、/run/lock/quantlab-formula-release.lock 时复查授权、双仓最新提交、实际主干、链接身份、旧目录清单、nginx -t、健康及空间。任一漂移即停，写入前先完成 production 检查和 begin。
3. 采用 sync-web.sh 的独立前端目录与原子切换方式。原脚本会重建，故只传已验包，禁止直接重建替换。以 SSH 流在内存校验摘要，逐项验证路径及内容，解至本批新目录，保留旧版缺失分包。记录临时软链接身份，复查 current 后同目录 mv -Tf 原子切换。持锁至验证结束。
4. 检查 verify-web.sh、健康内容、入口与分包 MIME 和摘要、新旧标签页、策略详情深链及刷新、策略卡片、公式对比、回测走势和移动布局。需账号的写操作使用隔离夹具，不在生产提交易务任务。失败后立即停止扩大范围。若已授权回切，确认仍为本次版本并重验旧目录，原子恢复旧链接，复查健康、路由、分包和页面。已恢复则只验证，若第三方切换则停止。断线先查实际落点，不重复发布。
5. 只有验证通过才记录成功、按身份清理本批临时材料，再封存、归档并核对规格远端。保留正式目录、旧分包、验收制品、工作树及证据。

## 授权记录

用户原文「可以，前端版本 a7b5752c 产品验收通过，进入 Deploy 阶段吧。」[整版验收](evidence/deploy-v2/prepare.json)与[复查](evidence/deploy-v2/prepare-df.json)通过。尚未获得本版生产授权。未沿用其他批次的授权。

## 执行结果与冒烟验证

- [GitHub 权限](evidence/deploy-v2/repo.json) push=true，[dev](evidence/deploy-v2/branch.json) protected=false，[工作流](evidence/deploy-v2/workflows.json)为空。初次预演因 zsh 冒号展开错误在本地失败，补齐变量定界后[条件快进预演](evidence/deploy-v2/preview.log)通过。[推送校验](evidence/deploy-v2/merge-guard/pre-push)限制远端、分支、原提交和候选，仅接受一笔快进。
- 准备时无部署写入，候选生产冒烟尚未执行。实际合入结果按下文追加。

## 整版交付记录（retained-v2 生产交付）

目标 prod/quantlab.wang/web，manual。沿用本次验收的 [testRun](evidence/test-v2/out-export-retest.json) 与 [buildRun](evidence/test-v2/out-export-build.json) 的锁定安装、lint、tsc 和生产构建证据。工作树第 1 代保留。发布前补跑[公式检查](evidence/deploy-v2/formula.log) 5/5。两份发布脚本 bash -n 通过。

[核包脚本](evidence/deploy-v2/artifact.py)及[回读](evidence/deploy-v2/artifact.log)验证 123 项与验收清单逐字节一致，入口资源完整、API 同源，静态扫描未见开发接口或常见密钥特征。精确制品位于 /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-build/web-a7b5752cbf8b.tar.gz，1423841 字节，SHA-256 `bba19ec29e4c43e722659b9f389fb7dcd6de4029112ec31866f433dafb87d2ea`。无本地临时打包目录。

## 合入完成，待生产授权 · 2027-01-01

- 北京时间 19:20 按 [合入意图](evidence/deploy-v2/out-begin-merge.json) merge-picker-a7b5752c-0101-01，在两个仓库基线未变时将前端 dev 从 19773991 快进至 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f。[推送结果](evidence/deploy-v2/merge.log)与[远端复读](evidence/deploy-v2/merge-recheck.log)一致。首次本地 record 写回失败，已核对公共索引和规格仓中原始意图相同，按同一操作号 recover [补记回执](evidence/deploy-v2/out-merge-receipt.json)。未重复推送。
- [合入后核查](evidence/deploy-v2/post-merge.log) 规格仓仍为 6cb652c9，前端主干为 a7b5752c，验收包回读一致。生产仍为 19773991，链接身份、修订、站点入口与健康均符合预期。[目标记录](evidence/deploy-v2/out-status-merged.json) 为 merged，仅本项待发布。
- [本次执行范围](evidence/deploy-v2/production.json) web-picker-a7b5752c-0101-01，[生产检查](evidence/deploy-v2/production-check.json)退出 3，仅缺本次 production 决定。整版范围 f9094a1e3bc6536dff4a951b535f8f1b8f89c86d404e818340af22443557fae3，本项范围 b231b1e7c2a87c6ede00ff622f753d32d29ecf7f5d3cbe26dac9f0abc5a10a71。未开始生产操作、未上传、未切换、未执行候选线上冒烟或封存。下一步核实本次授权并在锁内重新检查，不重复合入。

## 生产授权 · 2027-01-01

用户原文「可以，授权将本次前端版本 a7b5752c 发布到 quantlab.wang 生产环境，上线验证失败时回切至原版本 19773991。」对应 web-picker-a7b5752c-0101-01，仅限 prod/quantlab.wang/web，候选 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，回切目标 1977399120d4c0d9ac67a53a9546f9cdfd2c8c24。制品 SHA-256 bba19ec29e4c43e722659b9f389fb7dcd6de4029112ec31866f433dafb87d2ea。[授权前检查](evidence/deploy-v2/prior-authorization.json)与上一轮范围一致，group f9094a1e3bc6536dff4a951b535f8f1b8f89c86d404e818340af22443557fae3，scope b231b1e7c2a87c6ede00ff622f753d32d29ecf7f5d3cbe26dac9f0abc5a10a71。[重新同步与现场复核](evidence/deploy-v2/pre-execution.log)和[目标查询](evidence/deploy-v2/out-authorized-baseline.json)确认仅本项已合入待发布。

## 生产结果 · 2027-01-01 北京时间

- 19:25:38.991 激活 a7b5752cbf8bdbe68dd1aa161491dacf356ace7f，19:26:19 验证成功。操作号 web-picker-a7b5752c-0101-01，[锁内授权](evidence/deploy-v2/production-locked.json)、[意图](evidence/deploy-v2/begin-deploy.json)、[执行日志](evidence/deploy-v2/execute.log)、[成功回执](evidence/deploy-v2/out-record-deploy.json)。生产为本次版本，未回切。保留 19773991。
- [预检](evidence/deploy-v2/dry.log)和[执行器](evidence/deploy-v2/driver.py)使用三把目标端互斥锁。[主机脚本](evidence/deploy-v2/web-host.py)核实 Nginx、原目录身份、全量摘要及空间，在锁内接收已验包并校验 123 个文件和全部旧分包。写入及切换前两仓基线均未变化。临时链接 /var/www/quantlab/.current-web-picker-a7b5752c-0101-01 设备 64514、inode 655892，原子改名为 current，实际指向 /var/www/quantlab/releases/web-picker-a7b5752c-0101-01。
- [公开路径](evidence/deploy-v2/public.mjs)在切换前打开策略广场，切换后旧标签页可访问策略 95，新标签页列表、详情、刷新和版本接口正常，七类公式可见，未发现页面异常或资源类型错误。站点入口、主要路由、健康、访客跳转与模拟盘竞技场通过。
- [交互验证](evidence/deploy-v2/strategy.mjs)和[历史版本验证](evidence/deploy-v2/history.mjs)使用线上静态资源与隔离模拟接口，未使用真实作者账号写数据。单版开关位置稳定，历史收益与任务匹配，八个宽度横溢 0，最大对齐误差 0.5 px。示例差异共四项，交换、改选、重开未更改主预览，未新增请求。见[版本菜单](evidence/deploy-v2/picker-618.png)、[详情](evidence/deploy-v2/detail-1280.png)、[桌面](evidence/deploy-v2/version-1280.png)和[手机](evidence/deploy-v2/version-375.png)。
- [最终核实](evidence/deploy-v2/after.log)显示临时链接原路径不存在，未落盘上传包或创建临时打包、解包目录。可用空间从 19669594112 字节变为 19614449664 字节，复查 19614265344 字节。仅保留正式目录、旧版、验收制品和工作区。主机、指定源站与公网入口摘要均为 98a1977377a51b708d911b2196c2010d37ea4369ee718147a5beba451bb9ae34，内外健康正常。
- [归档同步](evidence/deploy-v2/archive-sync.log)核实 QuantLab-FE 远端已为本次提交，不重复推送。规格仓从最新 dev 隔离提交本变更归档及 strategy-card-actions、strategy-detail-review 两份正式规格，核对实际远端后仅释放本项前端占用。唯一目标封存凭据见 archive-seals.json。
