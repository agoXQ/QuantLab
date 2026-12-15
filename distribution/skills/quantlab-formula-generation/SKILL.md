---
name: quantlab-formula-generation
description: 在 QuantLab 编写、解释或修复日线选股公式，核验函数、时间窗口和编译结果。已有公式的参数优化交给 quantlab-formula-optimization。
---

# 从选股意图到公式

按 [检查单](references/validation.md) 先调用 capabilities。读取 research_guide 的 syntax 和 examples，核对目标公式环境。quantlab_v1 已退役，指出迁移边界并停止，不自动改用另一环境。

1. 复述条件。对“新高”这类歧义先合并询问周期、比较高点或收盘价、是否含当日、严格大于还是上穿。缺关键口径时等待用户。
2. 用 formula_functions 查询所需函数，明确交易日窗口、预热期与数据依赖。解释请求只解释已有内容，未经要求不改写。
3. 调用 formula_check 校验完整初稿。仅对已定位错误最多自动修复两轮，每次保留原条件和差异并重检。第二轮仍失败时给出最近文本与错误，停止。网络故障不得当成语法错误。
4. 输出可复制文本、条件映射、参数、检查结果、边界推演和未验证项。若用户要求真实名单，明确当前工具没有执行选股，禁止给出股票名单。

参见 [突破窗口示例](examples/window.md)。
