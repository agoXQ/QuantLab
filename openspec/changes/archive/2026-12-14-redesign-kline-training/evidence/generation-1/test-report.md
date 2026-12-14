## 环境与版本
2026-12-14，QuantLab-FE 隔离分支 codex/redesign-kline-training-1，第 1 代候选 271009b527ff82f11db01f9b4f07e93be970e101，树 770395ae2665ea3f32be42a21505a4dda9d40fcb。版本与导出路径见 isolation.json。两个目录均由同一提交全新导出，分别执行 npm ci --offline --no-audit --no-fund，package-lock.json SHA-256 为 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6。macOS，Node 26.9.0，npm 11.19.1，Playwright 1.61.0 Chromium。
## AC、场景、命令、预期、实测、结论与证据
测试运行 1。变更文件 ESLint 通过。node --test scripts/*.test.mjs 共 8 项全部通过，含 3 项训练单元测试，见 evidence/full-tests.log。Vite 绑定 127.0.0.1:5248，TRAINING_URL 指向该地址。通过 NODE_PATH 使用本机 Playwright，执行 node scripts/training-workspace.browser.cjs。随后运行 python3 isolated.py live.cjs（脚本副本在 evidence/），临时使用本机 bin/user、bin/training 和 bin/gateway，监听回环地址，内存存储、样例行情、独立注册登录，训练 API 走真实网关，非训练的外围服务返回空列表。测试结束后临时实例退出。
|用例|预期及实测|结论|
|---|---|---|
|AC-01|快速开始、离开和继续均可用。1366×768、977×665、697×665、390×844 视口均无工作区纵向溢出，图表及操作可见。见 fixture 四张图和 desktop.png、mobile.png。|通过|
|AC-02|部分 K 线显示上一根已收盘读数。切换成本线、成交量、缩放还原和补历史无页面异常。盲练联调显示相对交易日，复盘可打开。|通过|
|AC-03|按费用上限计算，买入后推进，次日可卖，末根显示结算。双击只发一次委托。联调买卖均 201，三次推进均 200。|通过|
|AC-04|限价 20、资金 50000、含手续费上限 24 手，可卖 50 手。填入不提交，超量阻止，止损不显示买入，真实市价卖单成功。见 order.png。|通过|
|AC-05|拒单不推进，推进和首次刷新均失败时锁定，刷新成功仅再次推进。写请求序列 orders、advance、advance、cancel、complete。合并时保留新状态。|通过|
|AC-06|取消结束没有写请求。提前结束接口 200，进入只读复盘。夹具覆盖自然结束、下一局和破产提示，未重复发送 complete。|通过|

构建运行 2。npm run build 通过，含 tsc -b 和 vite build。见 evidence/build.log。构建目录内 training-dist.tar.gz 的 SHA-256 为 cfcb86e6f447fce2a1e5bf924d7600caa38f64c17fb44b0da483fffe7b9ea23c。
## 遗留风险及复验
未连接生产库、真实证券账户或生产环境，未做物理手机、其他浏览器及独立行情页全量验收。浏览器夹具与服务联调分别覆盖异常和正常路径，未模拟多客户端同时写入。共享图表与 add-chart-subpanes 合并后需复测。授权恢复的工具为独立提交 2751b7e，合并前核对主工作区未跟踪的同名工具，勿覆盖。当前仅待用户验收，不代表已发布。
