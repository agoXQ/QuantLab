## 背景与价值
个股行情用户查看 MACD 时会失去成交量视图，训练和复盘用户也无法同时对照 MACD 与 RSI。用户希望增加可选指标，并自行决定显示几张副图。

## 变更能力与影响范围
新增 chart-subpanes。QuantLab-FE 的 StockQuotePanel 与 TrainingIndicatorChart 共用 TrainingKLineChart。扩展现有 K 线工具栏和图表，保留时间联动，避免独立图表各自缩放。沿用 stockIndicators 中已有六项计算，新增四项。仅影响上述行情、训练和训练记录中的 K 线视图，预计无需后端变更。
