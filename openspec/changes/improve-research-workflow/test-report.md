# 研究工作流 Test · 2026-12-14
## 预期与方法
独立从 15 条规格提取判据。工作台核对本机与服务端去重、失败恢复、混合任务排序。编辑器逐字段输入七个不同表达式，重开比较、切账号、关闭暂存、折叠报错、保存重试及零副作用。选股覆盖空态、迟到、上限、条件变动、跨来源权限。界面用触控模式逐页检查控件命中区、底栏相交和正文对比度，缩小视口模拟键盘挤压，实际键盘操作检查焦点。预期值详见 specs/。独立浏览器上下文，不沿用上轮通过结论。

## 环境与版本

**15 条 AC 在下述环境内复验通过。** 当前处于待产品验收状态。测试对象为 QuantLab ab2839c 和 QuantLab-FE 0dd75c1 的本地工作树，含本轮未提交修复。文件指纹见 [主仓](evidence/QuantLab.sha256) 和 [首次前端](evidence/QuantLab-FE-chromium.sha256) 和 [本轮前端](evidence/QuantLab-FE.sha256)。在各自根目录运行 shasum -a 256 -c 对应清单可核对所列文件，不能代替完整发布制品签名。

2026-12-14 上海时间，macOS，Node 24.11.1、Playwright 1.61.0 Chromium、Go 1.25、一次性 PostgreSQL 16 Alpine。UI 用全新浏览器上下文与拦截的 API 夹具控制异常，真实联调使用本机六个服务、隔离账号、样本行情，未连接业务库。手机模拟开启 isMobile、hasTouch，并使用 tap。截图为 360×800 的本地样本。

[工作台](evidence/workspace.png) · [策略编辑](evidence/editor.png) · [选股条件](evidence/screen.png) · [结果列表](evidence/result.png)

## AC、场景、命令、预期、实测、结论与证据

A 指新增触控验收脚本，R 指研究流程回归，F 指已有公式脚本，L 指真实联调。每行最后一列为用例名或编号。验收标准来自已确认的四组规格，编号不变。

| AC | 预期 | 实测与结论 | 证据 |
|---|---|---|---|
| AC-1.1 | 同策略去重，最近草稿直达 | 两个新草稿按时间倒序，点击恢复对应标题。服务端同 ID 和本机记录合为一项。通过 | A twoDrafts、resumeAndJobs，R 4.2 |
| AC-1.2 | 真空态才引导，错误独立恢复 | 回测单独 503 时仍可去选股，重试未追加策略查询，成功空列表后出现引导。排行榜服务未配时其余流程可用。通过 | A retryJobs，R 5.1，L，Go TestWorkspaceRankingUnavailable |
| AC-1.3 | 五种状态活动优先、至多三条、可进入任务 | 混合队列显示 2、1、5，排队和运行先于结束状态，首条点击进入 /backtests/2。通过 | A resumeAndJobs，R 4.3，单测 4.1 |
| AC-2.1 | 七类规则及字段两秒内保护，重开一致 | 七段不同规则、说明和描述重开一致，标题从独立入口恢复。30 次标题写入最长 656.3ms，零自动建版。通过 | A seven、blankReload、slowStorage，R 2.2、performance，L |
| AC-2.2 | 独立草稿、账号隔离、退出清理及远端冲突 | 账号 99 读不到 71 的数据，并发同修订产生独立副本，退出后旧代次不能回写。远端版本变更阻止原地写入，可另存。通过 | A twoDrafts，R 2.1、2.5、conflict、logoutEpoch、5.2 |
| AC-2.3 | 存储失败或关闭时提示和离开保护 | 刷新命中 beforeunload，取消站内离开保留字段。存储不可写时仍有明确退出选择。通过 | A disabledStore，R 2.4、storageExit |
| AC-2.4 | 折叠首错可定位，口径不明拒绝提交 | 风险规则报错后再次折叠，提交自动展开并聚焦，创建请求为零。混合后端口径阻断，原规则解释可用。通过 | A advancedError、lateTitle，R 3.2，F mixed-profile、profile |
| AC-2.5 | 保存并配置指定版本，取消发布无副作用 | 既有 7/12 未改动不建版，取消发布无写入。真实账号进入版本 2 配置，已创建回测数为零。通过 | A untouched，R 3.5、3.6，L |
| AC-2.6 | 已成功的步骤不重发，不确定时核对，保留新修改 | 建版拒绝后创建 1 次、建版尝试 2 次。发布拒绝后只重试发布。模拟 500 不重建，写入时改标题仍保留。通过 | A versionRejected、publishRetry，R 3.3、3.4、saveRace |
| AC-3.1 | 未运行、执行中、零结果、失败可区分 | 未执行提示、在途单请求，成功零条无批量入口，重试失败保留上次结果并只读。通过 | A emptyRun，R 1.2、1.6、inflight |
| AC-3.2 | 条件改变立即保护，迟到响应不生效 | 日期、上限、代码池、表达式变更失效，旧勾选清除，离页后原确认框销毁。在途改式旧行不可用。1000 代码处理 P95 34ms。通过 | A zeroAndDate、poolLimit，R 1.4、5.2、inflight、performance |
| AC-3.3 | 明示截断、日期、上限和来源限制 | 550 个不同代码仅提交 500 个，提示忽略 50，交易日为 2026-12-10，显示已达上限，恢复后仍有 550 个。版本归属不符不能执行。通过 | A poolLimit，R 1.3 |
| AC-3.4 | 仅可复用布尔规则转策略，跟踪受限 | 非本人无跟踪入口，SIGNAL 不提供转策略。FILTER 新建草稿不把公式写入 URL，联调核对版本正文。通过 | A foreign，R 3.7、inflight，L |
| AC-4.1 | 五档宽度、触控、页尾与操作栏可达 | 360×800、390×844、768×1024、1366×768、1440×900 三页无整页横滚。抽查主按钮、开关、选择控件、教程、自选及勾选命中区达到 44px，主操作可直达。通过 | A touchControls、reachable，R 1.5、4.4、5.3、mobile |
| AC-4.2 | 键盘操作、焦点回归、输入无遮挡和可读性 | Enter 打开图表，Esc 关闭后焦点回原按钮。抽屉同样可退出。视口缩至 360×450，变更说明底部 274px、上限输入底部 218px，均高于操作栏顶边 327px、287px。抽测主按钮及状态对比度至少 4.5。通过 | A desktopKeys、keyLinks、reachable，R keyboard、contrast |

### 复现命令与实际结果

前端以 npm run dev -- --host 127.0.0.1 --port 5197 --strictPort 启动。浏览器命令设置 QUANTLAB_BROWSER_URL=http://127.0.0.1:5197 及 PLAYWRIGHT_MODULE 指向本机 Playwright 的 index.mjs。两份研究脚本可追加用例名复跑。

| 编号 | 命令 | 本轮最终结果 |
|---|---|---|
| A | node scripts/research-acceptance.browser.mjs | 20/20 |
| R | node scripts/research.browser.mjs | 32/32 |
| F | node --test scripts/formula-{profile,mixed-profile,dsl,replay}.browser.mjs | 4/4 |
| L | node --test scripts/formula-e2e.browser.mjs | 1/1，版本 2，固定快照 16、修订 19，交易日与回放断言通过 |
| 前端单元 | node --test scripts/{research,pattern,formula-availability}.test.mjs | 11/11 |
| 网关 | go test ./app/gateway/interfaces/handler -count=1 | 整包通过 |
| 静态与构建 | node_modules/.bin/tsc --noEmit、隔离 ESLint、git diff --check、node_modules/.bin/vite build --outDir 临时目录 | 均通过，使用临时构建目录避免覆盖 dist |

L 依 coding.md 的隔离流程，指定 QUANTLAB_BACKEND_ROOT 和 FORMULA_E2E_FIXTURE_DSN，运行 FORMULA_E2E_PHASE=seed go test ./app/formula/tests -run '^TestPostgres_FormulaE2EFixture$' -count=1。只可指向新建的一次性回环 e2e 库。网关修复后用 go build -o 临时目录/gateway ./app/gateway 重新编译，Go 模块统计缓存有沙箱只读警告，构建退出 0。ESLint 使用 coding.md 记录的本机独立依赖和与项目相同的配置。已停止临时数据库、服务与预览。

## 遗留风险及复验

- 首轮 blankReload 刷新不恢复，touchControls 测到返回按钮隐藏、教程和自选链接 57×17、复选框 16×21。改为每次工作台访问独立草稿定位符，修复窄屏标题样式并扩大命中区。
- versionRejected 首轮只显示「内容不完整」，未说明策略已创建。补充分步错误信息。keyLinks、desktopKeys 首轮焦点不可达，改为真实链接和 K 线按钮。直接打开编辑页无历史时，返回改为前往工作台并触发未暂存保护。
- 初次 L 恢复后显示「选股规则 · 请输入选股公式」，等待配置页超时。R conflict 曾等待恢复弹窗超时。人为延迟本机读取 900ms，slowStorage 复现读取未完成即能编辑。改为草稿读取完成或明确失败才挂载编辑器。专项及完整回归均通过。
- 隔离网关未配置 Ranking 时 rankings.go:58 空指针。TestWorkspaceRankingUnavailable 红测复现，复用现有 503 处理，最终日志两次 GET /api/v1/rankings 均 503、无 panic。正常排行服务内容未做实网核验。
- 上述为本地 Chromium 验收，未覆盖物理手机、iOS Safari、真实输入法或所有文字像素。PRD 建议的两组各 5 人可用性验证尚未开展，不能由自动化代替。未取得用户产品验收或发布授权。

## 2026-12-14 补测与回归

本次复核仍覆盖原 15 条 AC。上文为首轮 Chromium 结果，本轮仅改动前端 StrategyEditor.tsx、FormulaEditor.tsx 及 research-acceptance.browser.mjs，版本以 [更新后的前端清单](evidence/QuantLab-FE.sha256) 为准。网关与六服务隔离联调沿用首轮记录，未在这次界面修复后重复运行。

| 检查 | 预期与实测 |
|---|---|
| AC-4.2、AC-2.4 | 标题为空时保存，输入框完整可见、获得焦点，公式提示关闭。WebKit 首次 y=40.23，顶部被遮约 12px，菜单残留 1 个。修复后 y=350.23，可见菜单 0，焦点在 title。[修复前](evidence/webkit-before.png) · [修复后](evidence/webkit-after.png) |
| AC-2.1 | WebKit 初次 slowStorage 未注入延迟，等待 storagePending 超时。修正测试后明确进入 900ms 等待阶段，标题不可提前编辑，恢复后的保存只创建一个版本。 |
| AC-1.2、AC-4.1 | rankingTap 在 360×800 触控切换全部、近1年、近3月，期望并收到周期 6、5、3，点击最后一条跳转 /strategies/103。使用受控响应，真实排行榜正常返回仍未覆盖。 |

在前端仓使用上文 A 命令。Playwright 1.61.0 Chromium 21/21，WebKit 26.5（2311）21/21，均无跳过。WebKit 使用临时 ES 模块将 playwright 的 webkit 导出为 chromium 以复用原夹具，PLAYWRIGHT_MODULE 指向该模块，PLAYWRIGHT_BROWSERS_PATH 指向临时安装目录。WebKit 首轮 19/21，补测错误与复现见 coding.md。触控模式不覆盖真实 iPhone 输入法和 Safari 系统界面。

本轮回归 R 32/32、前端单元 11/11、F 4/4。F 首次未指定地址，访问默认 5173 连接失败，设置 QUANTLAB_BROWSER_URL=http://127.0.0.1:5197 后全部通过。暂存 30 次 P95 655.8ms、最长 658ms，1000 只股票条件变更 P95 31.1ms、最长 31.4ms。类型、独立 ESLint、构建与双仓差异检查通过。临时预览已停止。

原始记录见 [Chromium](evidence/chrome.log)、[WebKit](evidence/webkit.log) 和 [研究流程](evidence/reg.log)。
