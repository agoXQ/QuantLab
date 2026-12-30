# 第二轮现状核验 · 2026-12-30

[返回 PRD](../prd.md)　·　[首轮发布记录](../../archive/2026-12-30-fix-core-web-workflows/release.md)　·　[浏览器观察摘录](browser.txt)

依据为用户提供的《QuantLab 全站功能测试报告》问题编号、首轮分轮建议和首轮第 02 批交付版本。前端为 QuantLab-FE `926455ab`，后端为 QuantLab `d6fe46c7`。这些是对照版本，后续技术设计仍需复核届时的并行工作。

## 在首轮前端包上观察到的结果

使用 Chromium 149.0.7827.55 加载本地 build4 产物，浏览器请求全部拦截，静态文件来自本地，接口使用合成响应。账号、策略、订单与日期均为演示值，不使用线上登录或业务数据。以下记录只说明对应输入下首轮网页的行为。正式验收尚未执行。

| 原编号 | 重现路径和输入 | 观察结果 |
| --- | --- | --- |
| #10 | `/rankings`，回撤 0.146，收益 0.092，切换收益、回撤、综合，再看训练榜 | 两榜最大回撤均为绿色 `+14.60%`。三个策略子榜表头都是“综合评分” |
| #10 | 训练榜最佳单局 −5，个人最近一局 −5 元、收益率 −1% | 训练榜的 −5 已为红色。个人训练的最佳一栏显示绿色 `-5.00 · -1.00%`，两者不能混为同一问题 |
| #11 | `/formulas`，我的公式无条目、未筛选 | 显示“没有匹配的公式”和“清空筛选”。已复现空库状态，未在线执行删除 |
| #11 | `/trainings`，已有标的 600000 的记录，输入 000001 后点击查询，返回零条 | 显示“暂无训练记录”并引导创建，没有按筛选情况区分 |
| #12 | `/strategies/7`，可见版本 ID 42、版本号 v1，关联任务 #9 已完成 | 版本表现对比、关联回测记录均显示 `vv1`，任务状态为 `COMPLETED` |
| #15 | 访客打开未知地址，宽度 1366、851、390，查看说明和祖先背景，桌面点返回 | 说明色为 rgba(230,237,243,0.45)，各层背景透明。在默认白色画布上约为 #F4F7FA，对比度约 1.08∶1。访客点击后到达首页 |
| #5 | 以上三个宽度下对比社区标题右缘与说明首行左缘 | 水平间距均为 0 CSS 像素。边界相接不足以证明字形叠在一起，作为排版候选保留 |

## 源码和现有规格说明的边界

以下路径均相对各自仓库，行号指向首轮提交。未在上表列出的分支依据源码或现有规格判断。

| 主题 | 核对位置 | 已有能力与差距 |
| --- | --- | --- |
| 指标 | 前端 `src/pages/Rankings.tsx` 44–110、`src/pages/Trainings.tsx` 1042–1055。后端 `app/ranking/infrastructure/repository/postgres/ranking_repository.go` 620–655、`app/gateway/interfaces/handler/trainings.go` 352–399 | 回撤复用收益显示。五个策略子榜的分值计算不同，例如回撤 0.146 对应回撤控制评分 85.4。个人两项取最大与最小盈亏金额，最小金额也可能为正。协议数值可省略零，见 `app/ranking/pb/ranking.pb.go` 228、360 |
| 训练 | 前端 `src/pages/TrainingWorkspace.tsx` 215–301、316–320、431–465。后端 `app/training/application/training/service.go` 289–305。[训练工作区](../../../specs/training-workspace/spec.md) AC-03、05、06、07、08 | 开盘到当日收盘，收盘到下一交易日开盘或结算。提示已按当前状态重算下一步，容易被理解成对刚才操作的承诺。已有核对和仅恢复推进能力 |
| 空状态 | 前端 `src/pages/FormulaWorkshop.tsx` 83–145、363–398，`src/pages/Trainings.tsx` 543–548、784–786、865–879、1209–1255。[加载反馈](../../../specs/web-loading-feedback/spec.md) AC-4.2、4.3 与[研究导航](../../../specs/unified-research-navigation/spec.md) AC-08 | 我的公式含本机暂存，广场含平台示例。已有末页回退和筛选。训练表单需查询才生效，记录接口无结果对象时会回用概览近况。不能拿近况替代失败的查询 |
| 中文状态及交易原因 | 前端 `src/pages/Backtests.tsx` 19–25、`src/pages/StrategyDetail.tsx` 66–74、177、`src/pages/BacktestDetail.tsx` 158–207、270、`src/features/research/editor/Results.tsx` 120–148。后端 `app/backtest/application/backtest/decision.go` 303–308、381–386 | 已有部分中文名称，详情仍透传代码。分批计划产生的 entry、add、trim 后缀表示批次，目标股数另有标识 |
| 公式解释 | 前端 `src/components/FormulaExplainPanel.tsx` 44–49。后端 `app/formula/interfaces/http/explain.go` 150–165、207–224、`app/formula/domain/compiler/plan.go` | 函数按大写名称去重，摘要可表达种类。两次 MA 并不能推出漏算。类别为 FILTER、SIGNAL、SORT、VALUE，本轮不增加新的计算指标 |
| 策略版本 | 后端 `app/strategy/application/strategy/lifecycle.go` 46、243。前端 `src/pages/StrategyDetail.tsx` 176–200、215–218、237、320，`src/pages/FormulaScreener.tsx` 536、`src/pages/Trainings.tsx` 1076、`src/pages/BacktestCreate.tsx` 198、`src/pages/PortfolioEditor.tsx` 97 | 版本号本身可带 v，部分入口又加 v。创建回测已有部分处理，缺号时仍易将 ID 当作版本号。限制在策略版本，不影响公式语言版本或数据版本 |
| 404 | 前端 `src/pages/NotFound.tsx` 9–13、`src/App.tsx` 72–73、105–157 | 通配页面独立于常用布局，四边固定留白 120 像素。首页已有访客与登录用户分流。对比度与最窄窗口是拟验收标准，未声称现网已有达标保证 |

## 原报告分流与并行边界

- #1、#2、#3、#4、#7 已由首轮交付。#11 扩展到公式和训练入口，沿用首轮区分加载、权限和失败的规则。
- #5 见上表。#6 示例曲线和 #9 侧栏双选在首轮前的核验中未证实缺失或重复选中，本轮没有重复验证。#12 的“社区帖子表”如能提供具体页面、可见身份和文本位置，再区分系统文案与用户内容。
- #13 涉及内容与回测公开权限。#16 涉及筛选范围、结果上限、评分与沙盒解释。#17 涉及内容治理和榜单口径。这些需要独立判断。#14 和 #15 的首页部分按原建议留给第三轮。
- `improve-strategy-versioning` 已涉及公式筛选、失败与本机暂存。按其既有方向补齐无筛选空库与来源差异，不重定义版本生命周期。与 `improve-performance-metrics` 的计算口径、`expose-research-failure-reasons` 的错误详情，以及 `expand-formula-backtest-coverage` 的能力范围分开。技术设计时按届时基线复核交叉入口。
