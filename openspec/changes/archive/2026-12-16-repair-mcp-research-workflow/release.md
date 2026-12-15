# mcp-research-5702596-01 待执行
远端 dev 复拉前后 fa519aadf769efe9dfad5f4bbbec2f6426340c3e。生产 MCP fa6cbec4 和 Backtest 2390d568 分别对应 cb25427 和 1802450 已交付记录，后续至基线未改变对应服务实现。候选 5702596431610825b236b36d808a9746984e481e。最终摘要如下。
a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44  go.sum
bb1a526bfb3ef3930e58786b0f2f23bc70170db5b048073fc554073f2f7f2baf  bin/backtest
cf8c071e645b5a4c60cbb05f9e00d7055cff802ad0042fccb8aba4b605b43b19  bin/mcp
11347c06e941f9992ac1e83fabcd523149e5772a1cedea28138df2f90cb2ee2a  mcp-research.tgz
仅 quantlab.wang 两服务。安装及发布锁内再次同步 dev 和验证版本、在途任务。备份后按 Backtest、MCP 顺序替换重启。进程、摘要、监听、发现及匿名权限检查异常恢复两份原件。无表结构或配置迁移。

## 生产回执
2026-12-16T02:35:50+08:00 SUCCESS mcp-research-5702596-01。安装及发布锁中两次拉取均为 fa519aa。在途检查通过，备份 /opt/quantlab/backups/mcp-research-5702596-01/saved。两个进程分别与 bb1a526b、cf8c071e 逐字节相符，RPC 监听、网关、授权发现、网页及未登录拒绝通过。见 /private/tmp/ql-workflow-1216/receipt.log。
客户端独立结果见 client/flow.log。旧授权发生轮换后约 1ms 撤销，真实并发续期未通过。用户在浏览器重新授权后，Codex 17 项工具、2026-12-16.1 指引、4 条均线公式及 2 个预览通过。2024 年预检各 18.11、16.46 秒，返回 CALENDAR_GAP，不再触发 2 秒超时。全市场另有 98882 个缺失点。未提交回测，不把业务旅程记为通过。需进一步处理数据契约及竞争刷新，当前交付不关闭后续问题。
