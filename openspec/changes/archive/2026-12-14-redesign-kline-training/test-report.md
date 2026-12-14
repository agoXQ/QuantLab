## 环境与版本
2026-12-14，QuantLab-FE 第 2 代 67ff6270dd632b700a852114cc415766ebc8c9c9，基线 a6a41cb5be2688d5a85272e0797e4d4b3e888a07，树 2f3edaa331e33bf95ed4c996559b8de8c762ff24。测试运行 3、构建运行 4 独立导出。Node 26.9.0、npm 11.19.1、Chromium、Playwright 1.61.0。均执行 npm ci --offline --no-audit --no-fund，开启 VITE_MARKET_BREADTH=true。锁文件 SHA-256 为 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6。

## AC、场景、命令、预期、实测、结论与证据
见 evidence/generation-2/。npm run lint 通过。node --test scripts/*.test.mjs 26/26，node scripts/breadth.browser.mjs 7/7，node scripts/research.browser.mjs workspace-http 2.1 2.2 4.2 4.3 共 5/5，含禁用 randomUUID 的工作台草稿保存与恢复。使用 Vite 5248 执行 node scripts/training-workspace.browser.cjs 及 python3 isolated.py live.cjs，隔离方式见第一代报告，运行记录见 tests2.log。
|用例|预期及实测|结论|
|---|---|---|
|AC-01|快速开始、离开和继续均可用。1366×768、977×665、697×665、390×844 视口均无工作区纵向溢出，图表及操作可见。见 fixture 四张图和 live-kline.png、live-mobile.png。|通过|
|AC-02|部分 K 线显示上一根已收盘读数。切换成本线、成交量、缩放还原和补历史无页面异常。盲练联调显示相对交易日，复盘可打开。|通过|
|AC-03|按费用上限计算，买入后推进，次日可卖，末根显示结算。双击只发一次委托。联调买卖均 201，三次推进均 200。|通过|
|AC-04|限价 20、资金 50000、含手续费上限 24 手，可卖 50 手。填入不提交，超量阻止，止损不显示买入，真实市价卖单成功。见 workticket-390.png。|通过|
|AC-05|拒单不推进，推进和首次刷新均失败时锁定，刷新成功仅再次推进。写请求序列 orders、advance、advance、cancel、complete。合并时保留新状态。|通过|
|AC-06|取消结束没有写请求。提前结束接口 200，进入只读复盘。夹具覆盖自然结束、下一局和破产提示，未重复发送 complete。|通过|

npm run build 通过。训练、市场宽度与研究中心分包均存在。入口引用均可读，使用 /api/v1。76 项摘要见 manifest2，构建日志见 build2.log。training-dist.tar.gz SHA-256 为 c07c9d1e0f103e973b3f13215373a69e58a3473716063c73fcbed01844967480。

## 遗留风险及复验
未操作生产账户或数据库，训练联调用样例行情和内存账户。非物理手机验证。第一代记录在 evidence/generation-1，未将其验收或发布决定绑定至新候选。切换前须再次核实目标站点和基线。
