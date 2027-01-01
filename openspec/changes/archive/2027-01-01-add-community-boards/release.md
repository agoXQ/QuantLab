## 社区板块联合发布 · 2027-01-01

用户在上述两仓整版报告后回复“验收通过，继续部署上线吧”。按 manual 先快进 dev，再用已验收制品联合部署到 quantlab.wang。仅 add-community-boards。禁止其他功能、历史回填、重建配置或全量部署。第三次执行成功，最终结果见末节。

- prod/quantlab.wang/backend，P 与本轮所见 dev 均为 fe798b2f9f40417e8a89e82c29a6ac4cbb86e54e，H c4e49443290cf80222bcc446f8daaf26d8737269，R 9c060cd28840b9aad15cd1ded306d7f49a5e9a450ec9cfd90045ede63886c73c，制品 c00c318ec34c1810ab31be22783cee1d0f9895bb7a4bf96c271eade1cb452874  community-linux-amd64.tar.gz。
- prod/quantlab.wang/web，P 与本轮所见 dev 均为 7259c8c1469c9649bce7efe3b765df0f7748489b，H 7d624ab0169e95398eae6de1acb94d8124d05836，R ac087458172b1d8ea821b19de003bfc91a4d9b31fab699ac7692ea0d33ae19e6，制品 4840d231e466251b32a3a8772bfa136dd43b3b2be73e91d08fafe6aa0b29f13b  community-web.tar.gz。

## 基线、备份及回退

[拉取](evidence/deploy-01/prepare-fetch.log)和[权限](evidence/deploy-01/permissions.log)确认两分支允许推送，无保护，按旧值条件快进，不改写历史。共享目录存在独立修改，使用两个验收导出。各仓合入前后用 begin 和 record，并复读 dev。主干或生产变化停止。
[实测](evidence/deploy-01/base.log)和[修订](evidence/deploy-01/observed.log)确认 SSH 22 源站对应同一 HTTPS 入口，前端 web-reset-7259c8c1-0101-01。后端 d31ecca2 到 fe798b2f 仅规格归档，另保留 reset-enable-d31ecca2-0101-02，策略修订 1。六服务运行哈希与磁盘一致，其他服务、timer、配置和登录功能保持原样。后端预期修订包含两张回执。

在源站 install、release、formula-release 互斥锁下复查版本与配置，保存六服务、配置和单元、链接与静态资源清单、社区数据库快照。隔离恢复并试验增量列。保留旧 Web 目录及旧分包。检查同包摘要、可恢复性和线上基线后，锁内复拉 dev，重跑门禁和 begin。仅新增兼容的 community_content.extra 列。分批替换 user、market、formula、training、community，最后 gateway，短暂 RPC 和网关重启窗口。旧页面分享预测若缺日期需刷新。后端校验通过再切前端。启动异常、端口、健康、数据权限、板块、比例、页面或资源校验失败立即停止。仅当仍指向本次版本时恢复旧链接、回切本次替换的二进制并重验，保留增量列和所有业务数据，不恢复生产库快照。结果不明先查回执。验证完成后核对临时文件、归档及远端。


## 执行前复核

- [后端快进](evidence/deploy-01/b-merged.json)与[前端快进](evidence/deploy-01/f-merged.json)均由普通 push 和远端复读确认。[合入后同步](evidence/deploy-01/post-sync.log)通过。前端全量 lint、公式测试及[两个原包校验](evidence/deploy-01/verify.log)通过，7 个后端文件及 133 个前端文件，忽略 macOS 归档辅助记录。
- [任务复查](evidence/deploy-01/jobs.log)发现两项行情历史作业已有失败状态，当时均无进程，不重启或重置。第一次检查在创建快照前停止。重新持锁[备份](evidence/deploy-01/backup2.log)后，首次隔离恢复缺少 sql_ro_community，在新容器补足角色后[同一份快照验证](evidence/deploy-01/restore.log)通过。27 文件与 2134 项旧静态文件清单。回切使用 /opt/quantlab/backups/boards-c4e49443-0101-01 和原 web-reset-7259c8c1-0101-01。旧版配置和 DB 重置策略保持原样。
- 本次使用 SSH 流传输已验收制品，内存校验，正式 Web 目录 web-boards-7d624ab0-0101-01，尝试 boards-c4e49443-0101-01、web-boards-7d624ab0-0101-01。目标和回退细节见 [后端输入](evidence/deploy-01/b-prod.json)及[前端输入](evidence/deploy-01/f-prod.json)。

## 首轮回切和再次准备

完整归档名带 dist/ 前缀，最初按目录内路径检查导致传输校验未通过。未发起生产 begin，查证启动标记不存在。保留原始脚本和日志，修正文件名匹配后重读基线与检查，同一制品通过。20:41:56 添加兼容列并分批更新服务，20:42:06 切换页面。公网 API、旧标签页及首次桌面 K 线通过。脚本导航到公式板块后刷新仍等待个股比例，超时触发整组回切。20:42:38 还原完成。[首轮日志](evidence/deploy-01/execute2.log)、[独立复核](evidence/deploy-01/rolled.log)。已登记 failed 并 recover 到原 P，兼容列保留，备份和首次正式目录保留，无生产库恢复。首次生产意图无成功回执。

用户在明确同版本、生产目标和失败原因后回复“授权重试同一版本”。修复验证顺序，在核对个股板块刷新后再进入公式，原包[本地演练](evidence/deploy-02/rehearsal.log)在 1280 与 360 像素均通过。第二次使用原验收提交、相同包，锁内复核原程序及备份和回切修订。无新增迁移。尝试 boards-c4e49443-0101-02 与 web-boards-7d624ab0-0101-02。

## 第二轮结果及第三轮准备

行情回填任务成功结束，市场宽度任务在切换前已失败，未改动定时任务。[第二轮验证](evidence/deploy-02/execute.log)中桌面和窄屏投票、K 线、刷新、公式导航及旧分包均通过。驱动未关闭验证进程输入，等待超时，自动恢复原程序与页面，20:52:54 完成。[复核](evidence/deploy-02/rolled.log)通过，已逐仓登记失败和恢复。
用户获知故障和第三轮方案后回复“授权按上述方案重试”。第三轮仍使用原验收提交和制品，尝试 boards-c4e49443-0101-03 和 web-boards-7d624ab0-0101-03。验证器收到通过信号后关闭管道，脚本退出时暂停输入。[完整演练](evidence/deploy-03/dry2.log)含原站标签页、本地候选页面、父子进程、退出码 0、资源和公开站点回归。对照第二次回切版本，原始备份和增量列再次核验，不重做迁移。

## 最终结果 · 北京时间 20:58

- [第三轮执行](evidence/deploy-03/execute.log)于 20:57:57 切换网页，20:58:15 服务端成功落盘。后端 c4e49443290cf80222bcc446f8daaf26d8737269、前端 7d624ab0169e95398eae6de1acb94d8124d05836。两个候选及 SHA-256 与首表一致。两仓门禁及意图见 evidence/deploy-03 下 locked-prod 与 deploy-begin 记录。
- [后端回执](evidence/deploy-03/b-delivered.json)与[前端回执](evidence/deploy-03/f-delivered.json)共用生产路径 /opt/quantlab/backups/boards-c4e49443-0101-03/receipt.json。摘要 466a180914ee037f177273e6592b6f03221d053920ca669c5db2ee28e4800c23。[独立复查](evidence/deploy-03/confirmed.log)六服务磁盘、运行摘要、进程状态、Nginx、重置策略、会话校验和增量字段通过。新进程启动以来核对时错误优先级日志和自动重启均为 0。
- 六板块、个人范围匿名限制、公开比例契约、1280px 与 360px 直达及刷新、图表 canvas、作者、公式板块切换、旧标签页继续加载、入口及懒加载 JS/CSS 哈希和 MIME、健康与公开竞技场通过。未在生产创建帖子、投票、删除或执行训练。另有 [20:45 市场宽度任务失败](evidence/deploy-02/watch.log)，早于最终切换，未重跑。回填任务成功。
- 全程未创建额外打包目录、上传副本或解包临时目录。锁内采用内存校验和同目录原子重命名，主机、路径、设备号和 inode 分列于各轮执行日志。源站本轮可用字节从 18757447680 变为 18695811072，复查为 18694406144。临时名称均已消失，保留正式目录、备份、失败尝试及回切证据。当前 /var/www/quantlab/releases/web-boards-7d624ab0-0101-03 含新包 133 项和原资产，共 2219 项。隔离恢复使用无网络自动移除容器。无待清理上传文件。
- [远端核对](evidence/deploy-03/archive-fetch.log)两仓 dev 已含准确交付提交。仅在规格主仓使用独立索引从最新 dev 制作本项归档与正式规格提交。再次拉取并核对历史后普通快进，复核远端提交和规格。只释放本需求占用，保留工作树。
