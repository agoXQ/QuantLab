## 背景与价值
个股行情用户查看 MACD 时会失去成交量视图，训练和复盘用户也无法同时对照 MACD 与 RSI。用户希望增加可选指标，并自行决定显示几张副图。

## 变更能力与影响范围
新增 chart-subpanes。QuantLab-FE 的 StockQuotePanel 与 TrainingIndicatorChart 共用 TrainingKLineChart。扩展现有 K 线工具栏和图表，保留时间联动，避免独立图表各自缩放。沿用 stockIndicators 中已有六项计算，新增四项经典指标和八项特色副图。行情、训练和训练记录共用选择体验。QuantLab 需核对市场宽度、指数、历史行业归属和行业日线的按日读取与可见性，必要时扩展数据服务。另增加 11 项 DaoShare 数据型副图，涉及既有数据历史读取以及筹码、两融、涨停明细、龙虎榜四类新采集。

按已确认的 prototype.html（SHA-256 dea3fcd891ff6d8169e27902e0411cdcb061413e6c94135959d50efae1fa7ec5）实现紧凑布局与可展开行情看板。沿用真实行情和训练可见范围，示例值不进入正式页面。
