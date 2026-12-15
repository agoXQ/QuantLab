## 环境与版本
2026-12-15，QuantLab-FE 55b5bedc8dd2b896109725eaca726e46672a4227。第 1 代，独立导出测试 4、构建 5，树均为 9c5ba1f6f1368a18481d3cc988dce2a22bce779b。路径见 isolation.json。Node 26.9.0、npm 11.19.1，npm ci --offline --no-audit --no-fund，两份 package-lock.json SHA-256 均为 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6。PLAYWRIGHT_MODULE 指向本机 Playwright 1.61.0，使用 Chromium、模拟 API 和隔离浏览器上下文。

## AC、场景、命令、预期、实测、结论与证据
测试导出执行 node --test scripts/stock-sidebar.test.mjs scripts/chart.test.mjs（14/14），两份导出均执行 npm run lint，全量通过，无豁免。两份导出均启用 VITE_MARKET_BREADTH=true。SHOTS=shots node scripts/stock-sidebar.browser.mjs（5/5），node scripts/chart.browser.mjs（320、360、390、697、977、1280、1366 七种宽度全部通过，包括副图、光标及失败回退）。

|验收项|预期|实测|
|---|---|---|
|AC-1.1|侧栏可折叠、搜索、翻页，按来源和身份显示|通过。交叠页合计 30 个唯一代码，快速输入仅请求最终关键词，游客和两个账号切换无串用，折叠后图表变宽、展开恢复|
|AC-1.2|连续切股保留浏览位置且不重复加载|通过。第二页连续选两股并重复点当前股，滚动偏移、日期、原搜索及返回目标均保留，目录新增请求 0，仅三只已选股票发起资料请求，前进后退高亮一致|
|AC-1.3|延迟和失败不串股，允许局部恢复|通过。B 晚于 C 返回仍保留 C，行情错误无旧图，重试恢复。空行情、空自选、列表首屏和分页失败均符合预期|
|AC-1.4|手机抽屉可取消、键盘或触控选股，页面不溢出|通过。390×844 下 Esc 保持原股并归还焦点，Enter 与触屏选股后收起。1366×768 和手机无整页横向滚动|

新截图与旧版 SHA-256 分别一致，复用 desktop-53226cb.png 与 mobile-53226cb.png。构建导出执行 npm run build，通过 TypeScript 和 Vite。COPYFILE_DISABLE=1 tar -czf web-55b5bed.tar.gz -C dist . 生成本地包，SHA-256 82eb4eeb962149fd73e0938aebe5b5c39ea07b8410ab36578aa678650c243510。

打包与 dist 的 78 个文件逐字节一致，清单 SHA-256 0f81a16982f171f4efde6a0f29902f231a388b348d0880b662cebb2696b130ee。
同开关下与旧版构建 3 的 dist 递归比较无差异。用 Vite preview 在本地模拟行情，Chromium 验证市场宽度标题、侧栏切换及刷新后的当前行，页面无脚本错误。旧版历史见 test-report-53226cb.md 和 evidence-53226cb.json。

## 遗留风险及复验
开发期失败和复验见 coding.md。浏览器使用模拟行情和账号，未连接生产服务，未实测真机或其他浏览器。保持基线的行情摘要、副图和网站导航。当前待用户验收，未发布。
