## 实现版本与范围

2026-12-29，在 QuantLab-FE 独立工作树从 `ba9bc15` 开发，提交 `9df4c45785ca6df3a95a67eb20df8c378fadfa0c`。差异仅限 `src/pages/MarketCenter.tsx` 和 `scripts/market-overview-date.browser.mjs`，未改接口、依赖、导航或同步规则。

## 1.1 市场全景日期回显

覆盖 AC-1.1 至 AC-1.3。先在独立目录按锁文件离线安装依赖。沙箱首次拒绝写入 node_modules，按授权重试成功，未计为测试失败。

| 步骤 | 操作 | 结果 |
| --- | --- | --- |
| Red | 在原版页面运行 `node --test scripts/market-overview-date.browser.mjs` | 656px 和 1280px 两例均在收盘标注出现后触发 AssertionError，实际为空字符串，预期为 `2026-12-28` |
| Green | 仅在全景启用上提的概览查询。日期框取显式日期或当前全景交易日，概览子组件复用结果。重跑同一命令 | 初始两例均通过。扩展至选日、清空、迟到、空数据、重试和其他视图，共 10 例通过 |
| Refactor | 分行整理查询参数类型，标明日期显示与导航的区别，移除测试对 Promise.withResolvers 的依赖。运行下列检查 | ESLint、TypeScript、日期 10/10、宽度 7/7 全通过，无跳过 |

```sh
node_modules/.bin/eslint src/pages/MarketCenter.tsx scripts/market-overview-date.browser.mjs
node_modules/.bin/tsc --noEmit
node --test scripts/market-overview-date.browser.mjs
VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
```

完整 diff 已复核，候选树 `128c6f6f9e2c6cd89bb7cc37973712a12aed794d`。测试阶段另从此提交分别导出测试与构建目录。

### 1.1 夹具修正

首轮 Test 的开启宽度补测失败，见[测试报告](test-report.md)。回到 Coding 后补全宽度模拟响应。初次把定位限定在标题栏时 6/10 通过，四个指定日期断言等待超时，原因是无数据日的收盘标注位于收盘快照正文。改为在“市场涨跌分布”或“收盘快照”对应面板内精确匹配，另检查未捕获的页面异常。保留所有原断言。

`node_modules/.bin/eslint scripts/market-overview-date.browser.mjs && VITE_MARKET_BREADTH=true node --test scripts/market-overview-date.browser.mjs && node --test scripts/market-overview-date.browser.mjs` 通过，开关两种状态各 10/10。追加提交 `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a`，树 `36498aba5282b6ebc3602f57ed42c6d93348d8d8`，业务实现未变。
