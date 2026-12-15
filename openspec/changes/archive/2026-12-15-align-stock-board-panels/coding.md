## 实现版本与范围
QuantLab-FE 第 1 代 55b5bed 至 a14b76a。StockBoard、stockBoard.css、StockQuotePanel、utils/stocks 和两份侧栏测试。无依赖和数据契约变动。
## 任务、AC、测试路径与 Red / Green / Refactor 证据
在独立工作树 npm ci --offline --no-audit --no-fund。使用本机 Playwright 和 VITE_MARKET_BREADTH=true，先运行 node --test --test-name-pattern="^2" scripts/stock-sidebar.browser.mjs，三项断言失败见 /private/tmp/align-red.log。
|任务|原版断言失败|最小实现和回归|
|---|---|---|
|1.1 AC-2.1|1366×768 底边差 224.296875px|共用网格高度，图表弹性伸缩，溢出时内部滚动。追加默认图完整显示断言，首次仍溢出（align-axisred.log），紧凑标题和间距后通过。0、1、4 副图及三档屏幕差均为 0。|
|1.2 AC-2.2|可见残行 1，预期 0|按可用空间分配行高并吸附。首次缩放首行由 6 跳到 8（align-green.log），改按已重排的行高识别锚点后保持 6。完整行 10、13、16、10，尾项和单元边界通过。|
|1.3 AC-2.3|登录后短名单底边差 224.296875px，距窗口底部 41px|测量页面实际起点，翻页入口移出行区，短名单不拉伸。登录、错误、折叠、抽屉及原切股测试通过。|
node --test scripts/stock-sidebar.test.mjs 3/3。node scripts/stock-sidebar.browser.mjs 两轮 8/8，最终 /private/tmp/align-reg2/log。npm run lint、node_modules/.bin/tsc --noEmit、git diff --check 均通过。
