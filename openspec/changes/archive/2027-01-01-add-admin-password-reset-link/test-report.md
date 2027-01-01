# 管理员重置密码链接 · 最新整版复验

2027-01-01，Asia/Shanghai。**第三轮 5 条 AC、23 个场景通过，等待新候选验收。** [第二轮报告原件](test-report-02.md) 已验收，SHA-256 为 5cdf94b1e3ecba0f4507c4f1fee730c2a05590e9264812624fb75e3fa1f4aa90。第二轮原批准保留，范围未转移。

## 环境与版本

策略详情与版本对比在本轮准备期间完成独立发布并归档。[最终复查](evidence/deploy-prep-01/confirm.log) 和 [同步](evidence/deploy-prep-01/confirm-sync.log) 确认线上修订和最新主干。两个新候选均只增加本项，保留原第一代开发提交。使用 Go 1.25.0、Node 24.11.1、npm 11.6.2、Chromium、一次性 PostgreSQL 16、Nginx 1.28 和合成账号。见 [命令、夹具及执行顺序](evidence/deploy-prep-01/commands.md)。

| 目标 | dev 和候选第一父提交 | 候选 H | 整版清单 R |
| --- | --- | --- | --- |
| prod/quantlab.wang/backend | 61fd2330dc190168ce0483348cd9be65402c3ac7 | d31ecca24af1397c0425de6a2261efa48165fc79 | [5cd3b3c061ec9b04887444518ef7de2cb3b0d55e3fcfa82070b3da0d2f3db5ff](evidence/deploy-prep-01/b-frozen.json) |
| prod/quantlab.wang/web | a7b5752cbf8bdbe68dd1aa161491dacf356ace7f | 7259c8c1469c9649bce7efe3b765df0f7748489b | [3fa2648cc897871930699f058acd6d445f575bffd17ef1cee09c2367bf021491](evidence/deploy-prep-01/new-frozen.json) |

## AC、场景、命令、预期、实测、结论与证据

编号和逐项预期按[第二轮 23 行矩阵](test-report-02.md)及[独立预期](evidence/test-01/expected.md)。本轮采用下表新结果。第二轮的数值与时间仅适用于原执行。

| 条件与编号 | 核对内容与实测 | 最新证据 | 结论 |
| --- | --- | --- | --- |
| AC-16.1 · 01–05 | ID 1 精确查询，普通身份及受保护目标拒绝，区分空结果与服务故障。复核失败和目标权限变化均未发放链接 | [管理页](evidence/deploy-prep-01/admin-negative.log) · [身份](evidence/deploy-prep-01/tls-accept.log) · [回归](evidence/deploy-prep-01/go.log) | 通过 |
| AC-16.2 · 06–11 | 必填项及复核有效，一次性交付，丢响应不重发。59 秒限频，满 60 秒可补发，旧编号隔离，撤销立即生效 | [浏览器](evidence/deploy-prep-01/regress.log) · [限频与撤销](evidence/deploy-prep-01/tls-edges.log) | 通过 |
| AC-16.3 · 12–17 | 预览无消费、异账号拒绝、触屏可完成。899 秒有效，900 和 901 秒返回 410，8 和 72 字节有效，并发消费只有一方成功 | [HTTPS 页面](evidence/deploy-prep-01/tls-browser.log) · [边界](evidence/deploy-prep-01/tls-edges.log) · [竞态](evidence/deploy-prep-01/race.log) | 通过 |
| AC-16.4 · 18–20 | 两设备旧令牌及刷新失效，旁人和资料不变。写入失败回滚，重试可完成，回包丢失不自动重放 | [凭据链](evidence/deploy-prep-01/tls-accept.log) · [联调](evidence/deploy-prep-01/live.log) · [故障](evidence/deploy-prep-01/tls-edges.log) | 通过 |
| AC-16.5 · 21–23 | 31 和 41 个请求逐项审计，36 和 71 个标记在审计、应用、代理及数据库日志均零命中。审计失败拒绝并回滚 | [完整请求](evidence/deploy-prep-01/tls-accept.log) · [失败注入](evidence/deploy-prep-01/tls-edges.log) · [清单](evidence/deploy-prep-01/policy.log) | 通过 |

后端 vet 退出 0，Go 回归 180 条 PASS，race 51 条 PASS，含子项。另有 8 项非本功能集成测试因独立夹具未配置跳过，未计通过。前端首次未先构建 dist，验页返回 404。新测试导出先构建，再执行相同断言，[139/139 单测](evidence/deploy-prep-01/retest-unit.log)和 [58/58 浏览器测试](evidence/deploy-prep-01/regress.log)通过，覆盖新上线策略详情、版本对比、响应式工作台与密码重置。全量 lint、两份构建的模拟盘测试、[SQL 页面](evidence/deploy-prep-01/sql.log)、[运维页面](evidence/deploy-prep-01/ops.log)及真实 Gateway 浏览器联调均通过。

## 整版清单与验证（retained-v2 生产交付）

- 后端 [测试](evidence/deploy-prep-01/b-exported-test.json) 和 [构建](evidence/deploy-prep-01/b-exported-build.json) 的树相同。相比旧候选仅多策略归档。release/reset-d31ecca2.tar.gz 的 SHA-256 为 b0bcc27382c79201900977d41ab3a7382312a9525918d59dceba82463a27c7e7。[9 个文件逐个匹配旧版内容](evidence/deploy-prep-01/package.log)。
- 前端 [复测](evidence/deploy-prep-01/f-exported-retest.json) 和 [构建](evidence/deploy-prep-01/f-exported-build.json) 的树相同，128 个文件逐一相同。web-7259c8c1.tar.gz 的 SHA-256 为 45d017f529087b80f6d90dc6f6f813a128fdf4c2b990e178397f74df31253bfc。[两包内容核验](evidence/deploy-prep-01/verify.log)。
- 前后端联合 HTTPS 使用上述新构建，先部署 User、全部 Gateway，再切换前端，功能默认关闭。策略已上线，无其他待发成员。未合入本项、未部署或开通。

## 遗留风险及复验

本轮未重跑长时压测、旧服务升级回退及 SQL 服务专项。后端源码和交付文件不变，[上轮压力与回退结果](test-report-02.md)作为历史依据，30 并发 P95 中位数 43.523 → 89.739 ms。生产容量、密钥和运行权限隔离、日志留存和恢复证明仍需核实，见[发布准备](release.md)。
