## 实现版本与范围
2026-12-15 后端 ed08f03，前端 81d0431。两仓有效版本 v1.0.0，默认 devflow-coding。仅行情分页查询、网关、个股侧栏与抽屉及测试。旧目录沿用游标。未修改依赖或数据库结构。

## 任务、AC、测试路径与 Red / Green / Refactor 证据
对应 tasks.md 的编号和 AC。后端使用 SIDEBAR_TEST_DSN 连接本机 PostgreSQL，在单连接临时表上测试。首次断言见 /tmp/sidebar-red.log，前端见 /tmp/sidebar-u-red.log、/tmp/sidebar-ui-red.log。
- 1.1 AC-1.1、2.2。go test ./app/market/infrastructure/postgres -run SidebarPage 初测无按页读取能力。加入 ListPage 后 5266 条的首页、317、586、越界、字面通配符、空集和取消通过。共享条件及行扫描，保留游标顺序。
- 1.2 AC-1.1、2.3。初测 protojson 拒绝 pagination。用 protoc 33.2 与对应本地 abseil 生成 Go 绑定。将测试由 logic 提升到 internal/server 后发现空分页返回 Internal，改为领域校验错误，go test ./app/market/internal/server -run SidebarPage 验证 InvalidArgument、总数、取消与过滤。
- 1.3 AC-1.1、2.3。go test ./app/gateway/interfaces/handler -run SidebarPage 初测缺少容量仍 200 且调用 RPC。校验配对、边界与互斥后无效请求零 RPC，旧服务无元数据 503，旧游标及空数组通过。
- 2.1 AC-1.1、2.2。node --test scripts/stock-sidebar.test.mjs 初测超大高度返回 1086，期望 500。加入上限、输入和页码模型，4 项通过，20 条切片无重漏。
- 2.2 AC-1.1、1.2、2.3。node --test scripts/stock-sidebar.browser.mjs 数字跳页初测仍有加载更多。拆分目录与分页查询，覆盖跳页、切股、失败重试、乱序取消。另复现 30 条缩至 10 条后旧缓存无法显示共 2 页，清除不一致缓存后通过。
- 2.3 AC-2.2、2.3。手机抽屉初测下一页按钮为 0。共享分页栏和容量测量，按页切片后手机重开、缩放、折叠与桌面对齐通过。上述侧栏浏览器 12 项均通过。
- 3.1 全部 AC。python3 integration/run.py <后端路径> <前端路径> 以 Go 测试 overlay 启动真实 RPC 与 HTTP 处理器，浏览器转发证券列表，其他行情用固定夹具。初测 317 页相邻按钮不可见，调整窄栏后 318 可见，点击 586 和搜索 9/9/2 均通过。第 317 页 1 HTTP、1 RPC、2 SQL。见 /tmp/sidebar-live-red.log 和 /tmp/sidebar-live-final.log。

重构后 go test -count=1 ./app/market/... ./app/gateway/...、同范围 go vet、go build ./app/market ./app/gateway 通过。npm run lint、node --test scripts/*.test.mjs 46 项、node scripts/quote-layout.browser.mjs、node scripts/chart.browser.mjs、侧栏浏览器及 npm run build 均通过。见 /tmp/sidebar-go-final.log、/tmp/sidebar-ft-final.log 与 /tmp/sidebar-build-final.log。正式独立导出验收另见测试报告。
