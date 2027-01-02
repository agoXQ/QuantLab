## MODIFIED Requirements

### Requirement: AC-03 研究模式有效样本
平台 SHALL 在保留请求池披露的同时，先将已人工标记的异常证券排除，再按实际参与回测的证券核对执行证据。两模式均在行情预检前过滤，名单排除与日线剔除分别统计。

#### Scenario: 仅剔除股缺限价
- **WHEN** 研究模式按原规则剔除有日线缺口的证券，余下可交易股限价完整
- **THEN** 展示请求池和有效池范围、剔除数和偏差，其他检查通过时允许提交

#### Scenario: 保留股缺限价
- **WHEN** 任一保留证券存在未核实的开盘限价
- **THEN** 返回 OPENING_EVIDENCE_MISSING，不通过额外删股放行

#### Scenario: 严格或空样本
- **WHEN** 严格模式仍有缺口或研究模式无完整可交易样本
- **THEN** 分别给出 PRICE_GAP 或 NO_COMPLETE_SAMPLE，不建任务

#### Scenario: 提交和执行一致
- **WHEN** 预检后提交、重验及执行
- **THEN** 全程绑定相同样本和证据，变更时按原规则拒绝，旧快照可按原规则读取
