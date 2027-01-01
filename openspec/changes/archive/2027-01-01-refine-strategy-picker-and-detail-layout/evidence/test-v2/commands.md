# 验收命令与执行顺序

本次目录 E 为本文件所在目录。脚本保留当时路径，不原地重跑。后续复验按 FLOW.md 使用新导出及独立日志目录。所有服务仅监听回环地址。

- 绑定目录 /Users/agoxq/.devflow/worktrees/ql-picker-0101/QuantLab-FE。用 devflow release 的 status、plan、stage 核查未决操作、清单及试合。输入输出保存在同目录的同名 JSON 和 out-*.json。先行测试命令见 [stage.zsh](stage.zsh)。实测主干和生产未变，重新查 status 和 plan。第一次 freeze 多传 --path，工具拒绝输入，未创建提交。去掉多余参数让工具读取已登记的试合路径，成功冻结。导出结果见 out-export-*.json。
- 初次执行 [suite.zsh](suite.zsh)，独立锁定安装，构建及模拟盘验证成功。测试副本未引用 dist，网页验证失败。一开始的本地端口连接等待由 curl 重试至服务就绪。使用 [retest.zsh](retest.zsh) 重新导出测试目录，检验产物、复跑全量单测及 12 个浏览器文件。服务退出后用 [isolated.zsh](isolated.zsh) 单独测量输入延迟和完整研究页套件。命令行没有修改测试断言或性能阈值。
- 构建包与开发服务分离。浏览器使用合成用户和拦截接口。两组回归有相同场景，不累加。以下是构建副本预览和测试副本上的操作顺序。首次 history 与 trace 中检查所有请求均为 GET 的额外断言过宽，实测后修正为严格核对两次页面权限检查及切版期间的请求。

```zsh
E=/Users/agoxq/Documents/Project/QuantLab/openspec/changes/refine-strategy-picker-and-detail-layout/evidence/test-v2
cd /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-build;node node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 5319 --strictPort &
preview=$!
cd /Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-retest
node "$E/acceptance.mjs" > "$E/acceptance-a.log" 2>&1
zsh "$E/dist.zsh"
node "$E/history.mjs" > "$E/history.log" 2>&1
node "$E/trace.mjs" > "$E/trace.log" 2>&1
node "$E/history-verified.mjs" > "$E/history-verified.log" 2>&1
kill "$preview"
```

构建服务运行在独立会话，实际由 Ctrl-C 关闭。试合、导出及构建证据保留。检查命令为绑定工作树中的 devflow check --action prepare-release，传本次清单 d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70、输入 verify.json、目标规格主仓及实际生产提交。此检查只获取验收范围。

构建预览重开后，在同一测试副本补测 node "$E/draft.mjs"。首轮 draft-first.mjs 的纯文字精确定位与含图标的可访问名称不符，改为按卡内按钮文字定位后输出 [draft-final.log](draft-final.log)。
