# QuantLab MCP 第二代候选测试报告 · 2026-12-16

按 TD v0.3 验收隔离路径。两仓 test 检查通过，分别使用独立导出 1 测试、2 构建，提交和树相同。Go 1.25.0，Node 24.11.1，npm 11.6.2，Chromium，PostgreSQL 16，Nginx 1.28。原始输出在 /private/tmp/add-quantlab-mcp-skills-1802450-749021e，四个进程退出值均为 0。

预期为拒绝越权与重放、两条确认路径互斥、指令幂等可恢复、分页与下载不退化、回滚不重复执行。独立回归完成两笔回测，保留原版本，表单用例生成三个版本且无待处理命令。前端基础 5、浏览器 7、公式 3 项通过，lint 和生产构建通过，入口 5 个本地引用存在。PG 初始化、角色登录、幂等迁移、TLS 反例、基线并行改写、静态包回退均通过。允许的 RPC 在空上游测试中预期 502，证书负例 400，越权 403。真实下游联通仍需部署核验。

下表逐项列出本轮自动化覆盖。结论仅限 v0.3 的隔离验收。第三列为后续实机范围。Codex、VS Code、30 例模型得分、持续压测、多副本和生产 1.18 不在本轮通过范围，不做兼容性和容量声明。
|验收条件|本地证据|真实环境或候选复核重点|
|---|---|---|
|AC-1.1 接入与自检|TestDiscovery、TestMCPFormula、浏览器授权用例|客户端最小权限、账号提示、无资产变更|
|AC-1.2 拒绝与撤权|TestLifecycle、TestResearchRun 拒绝无授权记录、重新授权、设置页撤权后旧会话失效|外部回调拒绝和其他授权隔离|
|AC-1.3 对象隔离|TestMCPStrategyRead、TestResearchRun 第二账号读取第一账号报告返回 NOT_FOUND|真实账号私有对象隔离|
|AC-1.4 资料兼容|TestGuideDiscovery 校验同源资料，runJourney 查指南并核对审计无资源调用|第二客户端禁用技能和资源后的全流程|
|AC-1.5 预算控制|TestResearchBudget 争用最后名额，runJourney 额度归零后禁止提交|授权过期与账户权益|
|AC-1.6 重复提交|TestSaveRecovery、TestResearchRun 恢复和重放，runJourney 核账|客户端实际超时和重连|
|AC-1.7 审计与最小披露|TestAuditSchema、TestCommandRecovery 操作号分页与身份隔离、TestResearchRun 网页按操作号核对扣额、researchHTTPS.revoke|代理和服务日志脱敏、真实客户端检索。历史操作仅回填首条可关联事件|
|AC-2.1 公式环境|TestMCPFormula、TestCheckBoundaries、runJourney 编译两式|客户端区分校验、编译与历史表现|
|AC-2.2 策略预览|TestMCPStrategyRead、前端确认页|缺失项提示和默认值展示|
|AC-2.3 确认与冲突|TestPrivateCommandStorage、TestSaveRecovery、确认页拒绝、verifyForms、TestFormGrantAndDeadline、TestDialogSession|仍需真实用户逐次决策、冲突后重新预览|
|AC-2.4 网站一致性|TestSaveRecovery 校验版本，runJourney 网页核对原式与副本，重读原指针|对照实际网站版本及历史规则|
|AC-2.5 回测预检|TestResearchRun 覆盖版本、计划冲突和数据缺口|实际行情与费用来源|
|AC-2.6 断线恢复|TestResearchRun 断线查单、关闭新任务时对账、网页查报|真实客户端恢复同一任务|
|AC-2.7 失败与取消|TestResearchRun 失败、取消、终态及迟到结果|客户端提示与计费回执|
|AC-2.8 报告证据|TestWindow、verifyEvidence、runJourney 读取解释|真实许可及数据缺口披露|
|AC-2.9 可比性|verifyEvidence 核验未知版本和不同费用，runJourney 对比两个实际创建的任务|客户端引用不可比原因|
|AC-3.1 技能分发|distribution/test_release.py、浏览器下载与版本切换|实际 Host 安装、加载、升级及卸载|
|AC-3.2 公式生成|冻结案例与指引静态检查|模型修复次数、前高窗口与停止条件|
|AC-3.3 策略生成|修订 2 案例、策略预览、表单和网页保存测试|模型澄清、草稿和确认边界|
|AC-3.4 公式优化|冻结案例与指引静态检查|模型单一变更与未测声明|
|AC-3.5 策略优化|TestConstraint、verifyEvidence 三个百分点示例，runJourney 保留原版|模型样本标注与未达标判定|
|AC-3.6 回测分析|TestWindow、verifyEvidence 与静态案例|模型引用出处、区分事实与假设|
|AC-3.7 组合任务|TestResearchBudget、runJourney 两次写入与两笔回测账本、冻结案例|模型在一次预算无基准时停止，忽略资料夹带指令|

## 运行清单

### QuantLab 18024504e66dd588996fac0c664ada5068d13591

go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44

```sh
sh .devflow/skills/deploy/scripts/test-baseline.sh && python3 deploy/production/mcp/test_release.py && bash deploy/production/mcp/test-bootstrap.sh && sh deploy/production/mcp/test-proxy.sh && go test -tags breadthfeed ./app/market/... && go test ./app/mcp/... ./app/backtest/... ./app/gateway/... ./app/strategy/... ./app/formula/... ./pkg/privatecommand && go vet -tags=integration ./app/mcp/... ./app/backtest/tests ./app/gateway/interfaces/handler && node --test distribution/skills/evaluation.test.mjs && python3 -m unittest distribution.test_release distribution.test_score && GIN_MODE=release MCP_BROWSER_ROOT="$(cd ../QuantLab-FE && pwd)" PLAYWRIGHT_MODULE="$HOME/.npm/_npx/e41f203b7505f1fb/node_modules/playwright/index.mjs" sh app/mcp/test-postgres.sh
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1; mkdir -p stage/bin && go build -trimpath -tags breadthfeed -o stage/bin/market ./app/market && for s in strategy backtest gateway mcp; do go build -trimpath -o stage/bin/$s ./app/$s || exit 1; done && cp -R deploy/production/mcp stage/ && cp app/backtest/migrations/0003_mcp.sql app/mcp/infrastructure/oauth/schema.sql stage/mcp/ && tar czf mcp-1802450.tgz -C stage .
```

mcp-1802450.tgz SHA-256 8ca79e5f089e3bb4b6a4f1ab68c90c4c3120b63d107c3bea7ad7a4aee6c5f709

### QuantLab-FE 749021e2ad04340d9ecd1db60d1ec76cbae6bb1a

package-lock.json 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6

```sh
npm ci --offline --no-audit --no-fund && sh .devflow/skills/deploy/scripts/test-baseline.sh && bash -n deploy/sync-web.sh && bash -n deploy/verify-web.sh && node --test scripts/mcp.test.mjs scripts/stock-sidebar.test.mjs && PLAYWRIGHT_MODULE="$HOME/.npm/_npx/e41f203b7505f1fb/node_modules/playwright/index.mjs" node --test scripts/mcp.browser.mjs && npm run test:formula
npm ci --offline --no-audit --no-fund && npm run lint && VITE_MARKET_BREADTH=true npm run build && test -s dist/index.html && (cd dist && find . -type f | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) >WEB.sha256 && COPYFILE_DISABLE=1 tar czf web-749021e.tgz -C dist .
```

web-749021e.tgz SHA-256 0f7af089ee6af5fa84f11722f1bf69ac3f0931078ab4f1da4061e5ba1c4cfef2
