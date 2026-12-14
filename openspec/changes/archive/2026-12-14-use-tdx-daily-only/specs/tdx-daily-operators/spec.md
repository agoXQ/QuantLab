## MODIFIED Requirements

### Requirement: AC-1.4 既有公式与通达信口径
系统 SHALL 对新建和既有公式统一使用通达信日线兼容语义，并通过 LONGCROSS 上穿、适用零窗口和均线初值的对照样例。

#### Scenario: 既有公式与通达信口径
- **WHEN** 用户运行新建或已迁移的公式
- **THEN** 使用通达信日线口径计算，并在 LONGCROSS、适用零窗口和均线初值的对照样例中得到该口径的预期结果。
