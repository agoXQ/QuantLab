## 环境与版本
2026-12-15 QuantLab-FE a14b76a533b47aefb6229ee0bce018df673d5dfb，基线 55b5bed。测试 1 和构建 2 独立导出同一树 3df2c0dda41f173f928a2396414e63ec5f76ef58。Node 26.9.0、npm 11.19.1、Playwright 1.61.0 Chromium。两份均启用 VITE_MARKET_BREADTH=true，npm ci --offline --no-audit --no-fund，锁 SHA-256 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6，全量 npm run lint 通过。

## AC、场景、命令、预期、实测、结论与证据
node --test scripts/stock-sidebar.test.mjs scripts/chart.test.mjs 通过 15/15，SHOTS=shots node scripts/stock-sidebar.browser.mjs 通过 8/8。node scripts/chart.browser.mjs 通过 320、360、390、697、977、1280、1366 七种宽度回归。
- AC-2.1 预期上下边差不超过 1px。1366×768 单副图与四副图、1440×900 无副图、1920×1080 单副图实测误差均为 0px，距窗口底边 16px，默认主副图及日期完整，四副图可滚到页脚。见 board-1366.png 和 board-1920.png。
- AC-2.2 预期单列整行随高度增减。上述首屏分别为 9、12、15 行，均无半行。首批 15 条仍有下一页时保留加载更多按钮。加载完 30 条后同宽 1366 下依次调整至 768、900、1080、768 高，实测 10、13、16、10 行。中间缩放保留首行，末项可见，无额外目录及证券资料请求。
- AC-2.3 预期短名单、异常与切股保留布局。模拟登录单只自选未拉伸，错误可重试、无匹配可恢复，折叠展开保留筛选，转手机宽度仍能切股。原切股、日期、请求乱序和触控用例通过。

构建 2 执行 npm run build 和 COPYFILE_DISABLE=1 tar -czf web-a14b76a.tar.gz -C dist .。包 SHA-256 4d4d585a8b423fed4db8fdeca060cc76c45483d1749123f1dddcc1405693c3fd，78 个文件逐字节一致，排序清单 SHA-256 7160d3a7401c649e3d9ed55656d53b4d35a0f0269e4f31d67a67ba64b2628538。入口引用、相对 API 和市场宽度模块存在。

## 遗留风险及复验
中途失败与修复记录见 coding.md。使用模拟行情、模拟账号与 Chromium，未覆盖其他浏览器或物理手机。内容过高时右侧可独立滚动。未发布。
