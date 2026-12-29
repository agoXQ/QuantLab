## 环境与版本

2026-12-29，QuantLab-FE 第一代工作树，最终候选 `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a`。本机 macOS 26.5.1 arm64，Node 26.9.0、npm 11.19.1、Playwright 1.61.0、Chromium 149.0.7827.55。浏览器验收使用本地模拟行情。

**结果**　通过。日期回归两种配置各 10/10，市场宽度 7/7，构建内置 4/4，无跳过。另对构建产物核对三种视口的显示、手选和恢复默认。见[用户标注尺寸截图](evidence/market-656.png)及[运行输出](evidence/results.txt)。

## 验收预期

| 编号与场景 | 从用户操作核对的预期 |
| --- | --- |
| AC-1.1 默认显示收盘日 | 不指定日期，收盘日和更新时间跨日时，日期框以收盘日为准。链接保持未选日状态，并且窄屏显示完整 |
| AC-1.1 行情更新 | 刷新取得新行情后，日期框同步更新，无额外日期查询 |
| AC-1.2 指定日期优先 | 手选和带参链接保留指定日。无数据和旧请求晚到都不覆盖选择 |
| AC-1.2 返回最新收盘 | 清空和点击最新收盘均恢复默认日期并移除选日参数 |
| AC-1.3 尚无可用日期 | 加载中、无同步记录或首次失败时留空，重试成功后恢复 |

相邻回归覆盖切入成交额榜、历史链接跳转、原市场宽度和静态检查。构建后另核对用户标注尺寸及桌面布局。

## 最终复验

| 验收项 | 实测结果 | 结论 |
| --- | --- | --- |
| AC-1.1 默认显示收盘日、行情更新 | 模拟 12 月 29 日凌晨更新的 12 月 28 日收盘行情，框内值为 2026-12-28，只有一次无日期的概览请求。新行情返回后日期跟随到 12 月 29 日。默认地址无日期，不出现恢复按钮 | 通过 |
| AC-1.2 指定日期优先、返回最新收盘 | 手选或直达 12 月 25 日，空快照和迟到响应都保留选择。清空或点“最新收盘”后地址去掉日期、分页重置，恢复最新值 | 通过 |
| AC-1.3 尚无可用日期 | 初始请求未完成、日期为空、503 失败均不填入推测日期，重试成功恢复收盘日 | 通过 |
| 相邻功能 | 成交额榜无缓存日期，旧搜索链接跳转不请求概览。市场宽度、构建内置浏览器测试、全仓 ESLint 和 TypeScript 均通过 | 通过 |

测试运行 3 和构建运行 4 的提交与树一致，树为 `36498aba5282b6ebc3602f57ed42c6d93348d8d8`。两个目录的 package-lock.json SHA-256 均为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。[隔离记录](isolation.json)保留了完整路径。两次分别从干净目录执行以下命令。

```sh
# 测试运行 3
npm ci --offline --ignore-scripts --no-audit --no-fund && npm run lint && node_modules/.bin/tsc --noEmit && node --test scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
# 构建运行 4
npm ci --offline --ignore-scripts --no-audit --no-fund && VITE_MARKET_BREADTH=true npm run build && COPYFILE_DISABLE=1 tar -czf web.tar.gz -C dist . && shasum -a 256 web.tar.gz
```

构建产物为运行 4 的 `web.tar.gz`，1,360,530 字节，SHA-256 为 `5ef157e17649243dbf1f359f614f5e25c1bebe6f1f431810c4b731caea8b485a`。在构建目录以 `node --input-type=module` 从标准输入执行[构建预览验证](evidence/preview.mjs)，通过本地 Vite 预览和模拟登录数据检查 [360px](evidence/heading-360.png)、[656px](evidence/market-656.png)、[1280px](evidence/heading-1280.png)。三种宽度均无横向溢出和未捕获页面异常。原生日期控件按浏览器设置排列年月日。

**验证边界**　未调用生产接口、未部署。未在其他浏览器内核或实体手机上实测。

## 首次结果与复验原因

初版 `9df4c45` 测试运行 1 默认配置日期 10/10、市场宽度 7/7、全仓 lint 和类型检查通过。构建运行 2 内置 4/4 通过，包摘要 `5cccbc1926d15501622bcfc82c487a3f9c47ee0f23c90879b2d2679d81bc170a`。额外执行 `VITE_MARKET_BREADTH=true node --test --test-name-pattern='latest close.*656px' scripts/market-overview-date.browser.mjs` 时定位收盘标注超时 12 秒。原夹具未返回市场宽度需要的 summary、series 和 benchmarks，且两个面板会出现相同收盘文本。该版本不提交验收，回到 Coding 仅修正测试并重新导出。
