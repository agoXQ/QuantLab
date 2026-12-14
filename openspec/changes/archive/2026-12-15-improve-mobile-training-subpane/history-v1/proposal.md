## 背景与价值
手机训练用户只选 VOL 时，截图中柱顶被标题栏遮住，难以比较相邻交易日的成交量。上线前端 0de0924 的 TrainingWorkspace 使用 TrainingIndicatorChart。trainingWorkspace.css 允许画布缩至 160 CSS px，TrainingKLineChart.tsx 按权重分配主副图，超过两张副图才额外提高画布下限。单张时标题占用可能超过预留空间。依据为用户截图和源码走查，尚未实机复现。
## 变更能力与影响范围
扩展 chart-subpanes 在手机训练中的单图可读性要求。沿用现有切换、读数和关闭操作，空间不足时允许滚动。只调高整个画布无法保证长标题下的净高度，独立全屏会增加操作步骤，故优先保证原位可读。仅涉及 QuantLab-FE。
