# QuantLab-FE · Test v1

2026-12-14，基线 `2b4e3bf78eb15ec74cc23586cfb1a9eb6f1718fa` 加 [23 项变更](test-evidence/QuantLab-FE.sha256)，包括删除的选择器。最终 Web 入口 SHA-256 前缀 `1261450fae69429f`。本报告与[主报告](test-report.md)对应同一轮验收。

| 规格 | 预期 | 实测 |
|---|---|---|
| AC-3.1、AC-4.1 | 默认 159 项，参考、搜索、补全、参数和校验同源 | 通过。真实网关默认目录 159，模拟目录 15 项验证翻页、大小写与首尾空格、字段搜索、依赖、补全插入、悬浮签名和缺失提示。旧目录响应被拒，服务无法确认口径时不提交策略。 |
| AC-1.4、AC-4.2 | 所有新建和编辑入口只使用通达信 | 通过。检查工作台、策略编辑、选股和试算。公式复用、解释、保存、重开和版本试算保持 tdx_daily_v1。对真实网关发送旧口径请求得到 400 和 FORMULA_PROFILE_RETIRED。 |
| AC-4.3 | 旧记录可查看、定位错误并修复 | 通过。模拟旧记录打开原文 REFX(C,1)，显示前视错误。改为 REF(C,1) 后按原 ID 更新，列表显示新表达式。另用真实 PostgreSQL 验证版本和权限保留。 |
| AC-4.4 | 原任务可追溯，链接和操作符合状态 | 通过。桌面与移动端覆盖阻塞、失败、已取消、排队和成功，只有成功任务提供结果入口，旧记录不能重试或取消。真实服务验证原链接跳转目标、固定快照和成交。 |
| AC-4.5 | 新旧 Web 资产可切换和恢复 | 通过。隔离演练核对旧、新入口内容和默认函数数，冻结时拒绝写入。 |

## 首次失败与复验

悬浮已输入函数时，原编辑器没有给出提示。回到 Coding 后复用后端目录和补全说明，按语法树函数名匹配。复验小写 hysyl(C) 显示 HYSYL(X)、说明和 tdx_member 依赖。修复记录场景另遇页面标题和切换控件同名、模拟响应 ID 类型不符，修正测试定位和响应类型后保留全部行为断言。[首次错误与复验](test-evidence/retest.log)

## 环境与命令

从 Git 基线覆盖本变更文件，排除形态选股代码。使用本机 Chrome、Playwright、Vite preview 和仅回环可达的临时环境。构建及检查分别执行 `npm run build` 和 `npm run lint`，均通过。ESLint 使用已有隔离依赖。运行下列命令前需指定本地 QUANTLAB_BROWSER_URL、QUANTLAB_BACKEND_ROOT、FORMULA_E2E_FIXTURE_DSN、PLAYWRIGHT_MODULE 和 PLAYWRIGHT_CHROME_CHANNEL，并启动夹具服务。禁止将可写的夹具脚本指向业务库。

```sh
node --test --test-concurrency=1 scripts/formula-e2e.browser.mjs scripts/formula-profile.browser.mjs scripts/formula-dsl.browser.mjs scripts/formula-mixed-profile.browser.mjs scripts/formula-replay.browser.mjs scripts/formula-availability.test.mjs
```

[8 项全部通过](test-evidence/browser.log)，0 跳过。包含 5 项浏览器测试及 3 项前端单测。真实服务联调期间临时转发器出现一次客户端断开 BrokenPipeError，保留在日志中，关联请求断言未失败。仅验证 Chrome 和模拟移动视口，未做独立真机测试。
