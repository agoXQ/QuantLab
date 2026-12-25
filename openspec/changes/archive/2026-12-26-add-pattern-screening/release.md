# 形态选股生产交付
## 2026-12-25 预检
用户验收并授权第一代 0d6c9d0、66fba2e。准备时主仓与后端 fetch 1112ebf → 1112ebf，前端 6342eac → 6342eac。复查时后端已快进 a081fc0（仅归档），前端生产已包含 6342eac 的模拟交易入口。check-baseline 两仓返回 3。旧制品停止发布，未上传或切换。历史审批和报告见 review.md 与 history/。

## 2026-12-25 第二代联合发布 pattern-bb71b33-535e575-01
主仓及后端 origin/dev a081fc0a559b3ad35e3644c6b2af399f67507e6b，实测 market ec099536、gateway ddb7f470 与 1112ebf 对应，之后至 a081fc0 仅规格归档。前端 origin/dev 6342eac9c87be9e91987e3c58b6c0b69b733ef1b，生产 forward-restore-6342eac-01 首页 f6ea46fc。导出前重拉均未变化。
- bb71b33a4ce728c3e188d5db7510b02de097c424 服务包 41a4468bb11190e98f2c81e22933b50d968985c6c88abb2ec55c179e21a24a00
- 535e5754e52fe98cb47097e20dca0bac3aff1baf 网页包 72396141c8039641c45e93ea976fabbe0f6437ef43057e4da8bd148774c396a5
锁内复核基线和服务，保存并复核二进制、配置、单元、定时器状态及原网页链接和内容。无数据库写入、迁移或恢复操作。预期重启中断数秒。先 market 与两个 RPC 超时，再 gateway，最后原子切换网页。校验服务、形态、路由与模拟交易。失败在持锁并核实版本后逆序恢复和复验。原有 chart-daily、market-backfill 故障不在操作范围。

### 结果 failed / rolled back
2026-12-25 北京时间，用户验收并授权 bb71b33 与 535e575，准入均通过。主仓和两工作树锁前及锁内 origin/dev 与上文完全一致，两个 check-baseline 返回 0。持有 /run/quantlab-install.lock 和 /run/quantlab-release.lock 至回滚验证结束。生产 43.139.151.228 备份 /opt/quantlab/backups/pattern-bb71b33-535e575-01，SHA256SUMS 摘要 ec70d5f9a63e9ef1ee038e5b7016379d974338a1d2f4781fb11f7d12e3912786。校验旧网页、二进制、配置、单元与备份清单通过。未执行数据库迁移。受限上传目录 /opt/quantlab/pattern-bb71b33-535e575-01.upload 设备及 inode 64514:143137，失败保留，不清理。两包、两个可执行文件和新首页校验通过，网页保留旧 assets。
23:33:29 开始替换。只重启 market 与 gateway，切换 current。首次仅核实进程和网关健康，未等 8082 监听，23:33:58 预览 503。Market 启动日志显示 dashboard schema 检查 30 秒取消，23:34:00 开始监听 RPC。23:34:31 预览 200，随后 688017 预览 28/34ms，Daoshare 120 根，访客自选 5 只有效 5 只，1328ms。全市场 30 根两次 HTTP 504，首次 23:34:54 耗时 5.005s。正式 Chromium 两轮等待预览响应超时，不能判定页面通过。
核实仍为本次候选后原子恢复旧站和服务文件、配置，重启 Market 等待 RPC 监听后重启 Gateway。23:36:11 两个运行文件、配置及静态内容与备份一致，current 恢复 /var/www/quantlab/releases/forward-restore-6342eac-01。旧版 SHA256 如下。
- market ec09953645de536529ecdb8a07404fadb9258acdde6a2b15b4f736b135821cdc
- gateway ddb7f470da930555a03792473c28dbbfec611a135f1c198638c8a232f72b1b9e
- index f6ea46fc60959732103df59ea8455da1b61ae269ba0a70c66f102a226c3c5fd0
12 个应用服务 active，8000、8082 监听正常，直连及 Nginx 健康、dashboard metrics、首页、路由与模拟交易验证通过。旧版 688017 预览仍 504（2.002s）。无成功发布，不归档、不推送。锁已释放。
只读 EXPLAIN ANALYZE 显示生产 1316 日，daily_revision_row 约 9079 万行、25GB。12-25 因子 26336 和日线按日关联走两个索引，5577 行，首次 shared hit 5414 read 514，耗时 150.421ms，再执行 hit 5928，耗时 21.643ms。loadDay 按日串行读取，30 根含 MA 预热需要至少 49 日，历史不足还会继续追溯。160 日隔离库无法代表全量数据页读取。这是风险证据，未精确分解超时请求各段耗时。

## 第三代 pattern-0b6b70a-0db737b-01
规格主仓与后端 origin/dev e82f9dbf78f1fdb603a0277d5f4e01ce8ccfefb3，生产 gateway d9c01020、market ec099536 与已发布删除功能及归档一致。前端 origin/dev 688a6b4da061f02cd81ba9c343ac28a6b2d6c032，生产 deletion-03f25c8-688a6b4-01，首页 058411aa。导出前与准备时重拉均未前进。
- 0b6b70a958ab2d209e1f43dfacfb0d52448cbee7 服务包 37642bad4da151766bd81cad12304f549a634a57ab88eca4c65a395a7c9ecb7b
- 0db737b347b1c0406b416780186a6b2e79389b20 网页包 ac25c8edbf312ed82f4e8eda9c0bdb9b3e50f18d7b56a6e17f7d72a3eb2bc810
本次仍仅两服务、两个方法配置与网页。无数据库变更。双锁重验，备份旧二进制、配置、单元、定时器状态与网页并校验。允许 Market 启动检查约 30 秒，等待 8082 监听及缓存就绪，重启 Gateway 后先验证两类匹配，最后切网页并验证浏览器。失败核验版本后逆序回切。上次失败回执保留。

### 2026-12-26 CST 成功回执 pattern-0b6b70a-0db737b-01
持有 install、release 双锁。锁内三次 fetch 和两仓 check-baseline 未前进，运行文件与旧版本吻合，两个生产检查通过。备份 /opt/quantlab/backups/pattern-0b6b70a-0db737b-01，SHA256SUMS 摘要 f8a01aa2df2eb27d299457ee9ae1ef583971c2866a16142838edd9083bebaf2e，逐项比对并复验通过。保留旧静态资源及原配置。双包与解包校验通过。
00:01:05 开始切换，Market 8082 监听后，00:01:10 日志确认预热 3.386s。随后 Gateway 启动，直连和代理健康通过。00:01:15 688017 返回 120 根，Daoshare 截止 12-25。预览/5 只自选/全池服务器本地请求 70/131/259 ms，HTTP 200。00:01:27 网页已切换，current 为 /var/www/quantlab/releases/pattern-0b6b70a-0db737b-01。00:01:41–42 外网 Chromium 访问 /markets/688017 并点击形态选股和开始匹配，前复权说明和结果表可见，网关 34/258 ms。扫描 5850，有效 5560，命中 452，展示 50。访客跳转、模拟交易公开页、首页及 verify-web.sh、dashboard 指标均正常。12 个服务运行，Market 和 Gateway 无自动重启，Market 约 91 MiB。未使用登录账户。00:02:16 复测 21/28/253 ms，结果相同。
- market 3d477297be6ecdb7a5001107eac88d96bc1ac459d3c854113991b4e5b1e02f8f
- gateway fad54894dec428ae330cc7273aad5586ce40ed54ea623c4732859acbfa23bd0d
- index 7ce95256e0301d3b7b58aa643d0eee956267d53c67ba4c9d79c4c9ef95a3d3eb
锁内检查独立上传目录 /opt/quantlab/pattern-0b6b70a-0db737b-01.upload（64514:134987），确认无挂载、服务、容器或进程引用，逐项清理包及解压副本，可用空间 12851847168 → 13120770048 字节，健康及摘要复核通过，退出 0。远端探针已删除，本机探针清理前后 100795789312 → 100845203456 字节（以 df 98433388 → 98481644 KiB 为准）。保留失败排障目录、验收制品、日志、工作树和备份。未改数据库和定时任务。计划先逐仓推送交付提交并验证，再独立归档到规格仓 dev。
