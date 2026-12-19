# screen-reference-data Specification

## Purpose
让策略作者在独立 Formula 选股中使用指数和指定证券的已发布收盘价，按共同交易日计算相对强度，在引用行情不可核实时明确提示。

## Requirements

### Requirement: 选股引用行情
独立 Formula SHALL 在策略选股时按共同交易日解析并计算指数与证券引用。

#### Scenario: AC-1.1 指数相对强度
- **WHEN** 十个共同交易间隔个股涨 10%、沪深 300 涨 4%，以 INDEX_CLOSE('000300') 和 REF 筛选超额大于 5%
- **THEN** 该股入选且无未知函数错误

#### Scenario: AC-1.2 证券引用
- **WHEN** 公式使用 SECURITY('000001.SZ',CLOSE) 和同码上证指数
- **THEN** 分别读取股票和指数，拒绝无市场标识的歧义证券

#### Scenario: AC-1.3 交易日与缺口
- **WHEN** 引用期间存在停牌、未来记录或缺失行情
- **THEN** 仅使用选股日及以前同版本已发布的共同交易日，跳过确认停牌，无法核验时明确报错

#### Scenario: AC-1.4 普通选股
- **WHEN** 原股票池执行 CLOSE>0
- **THEN** 无需引用数据且入选清单不变
