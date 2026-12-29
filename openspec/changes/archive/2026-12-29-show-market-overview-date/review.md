# 变更交接
- 当前阶段 Deploy，2026-12-29 19:23:58 前端 7e7b1b1 已上线，验证通过，未回切。
- 封存时无上线阻塞。接下来按[发布记录](release.md)依次同步前端 dev、归档并同步规格主仓 dev、核实远端和释放本变更占用。若同步中断，只续办未完成项。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-29，市场全景交易日默认显示。用户确认 PRD v1（AC-1.1 至 AC-1.3）原文“确认，按当前行情的实际交易日展示，继续。”|
|技术设计|已确认|2026-12-29，TD v1、任务 1.1 与前端基线 ba9bc15。用户原文“确认方案、任务及前端基线，继续编码和测试”|
|产品验收|已确认|2026-12-29，QuantLab-FE 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a 用户「确认验收前端版本 7e7b1b1，继续发布准备，正式上线前再跟我确认。」|
|生产授权|已确认|2026-12-29，QuantLab-FE 7e7b1b1，quantlab.wang，用户「确认，将前端 7e7b1b1 正式发布到 quantlab.wang，验证失败时授权回滚至 ba9bc15。」|

## 变更与回退历史

- 2026-12-29 正式授权仅覆盖 `web-market-date-7e7b1b1-01`，生产原包 SHA-256 `5ef157e17649243dbf1f359f614f5e25c1bebe6f1f431810c4b731caea8b485a`，基线与回切点 ba9bc15，审批范围 `f9bd1f82aa9d18dc89376d0bef0f6f711d60f1d6f175bbd0711fe33be81a07ce`。保留原发布准备历史。

- 2026-12-29 用户在 `/markets` 的交易日框标注“这里在用户没有选择的时候，可以把当前的实际日期展示出来吗”。示例中下方显示 2026-12-28 收盘。建议显示行情实际收盘日，保留显式选日和清空恢复默认的行为。

- 2026-12-29 用户确认默认显示实际交易日，解决 PRD v1 的待确认项。原始需求文档及对应摘要未变。
- 2026-12-29 已按原文对齐审批引用。主仓与前端仓 TD 准入通过。用户确认[技术设计](design.md)及[任务](tasks.md)，涵盖现有查询复用、选日优先、默认不写地址、桌面与 656px 回归。没有产品验收或生产授权。
- 2026-12-29 首轮 Test 准入通过。补测市场宽度启用时原夹具缺少对应数据，返回 Coding 并再次通过准入。见[首次结果](test-report.md)。不改变产品与技术范围，尚无下游审批。

## 证据索引
- 2026-12-29 [生产回执与实测](release-evidence/production.txt)确认 quantlab.wang 已交付 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a。线上 656px 和 1280px 默认显示 2026-12-28，与接口一致。已复核 ba9bc15 备份，无需回滚。
- 2026-12-29 绑定前端仓按实测 ba9bc15 通过 prepare-release，见[发布记录](release.md)。已只读核对现场、归档和静态资源并集，完成本地旧标签、切换与回滚演练。未执行任何生产变更或远端推送。
- 2026-12-29 复核产品验收范围。测试报告 SHA-256 为 `746a0c1cf358fa9f109d4e0a9a2148ad0c2de5d23e30439a331cf3540d78f8b6`。以实测前端 ba9bc15 为基线，prepare-release 范围 `7a7c5779d339e85660c7928c0f32c54ba00155167463a78089582cdf7ca81f38`。审批仅对应同一工作树、版本和测试证据。
- [变更说明](proposal.md)、[需求](prd.md)、[验收规格](specs/market-overview-date/spec.md)、[审批记录](gates.json)。
- 两仓主目录 inspect 均为 `84e82c2120f2ff780565cee6c68ed9d0c5e96bc2`，使用默认 devflow-prd、devflow-td 和 devflow schema。
- `openspec validate show-market-overview-date --strict` 通过。两仓 `check --action td` 在用户确认前返回 3，确认后通过。需求范围 `08008fd1ad3e4250dcaf3c950af337498ccfe4ae966097a8dd7c763f6ded40bf`。
- 2026-12-29 两次 Test 准入均通过，使用默认 devflow-test。首次导出 1、2 保留作历史。复验运行 3、4 同一候选 `7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a`，31 项浏览器测试通过，三个视口的本地构建预览通过。包摘要和验证边界见[报告](test-report.md)。

## 并行变更

- 规格主仓 QuantLab，目标仓 QuantLab-FE。前端主目录含未提交修改，保留原样。已核对已发布基线 `ba9bc15c476dbfdb407444ce79a18b2550cd921e` 仅比远端 dev 多一个已交付监控提交，行情页面相同。首次 status 无绑定，变更无 isolation.json。
- 第一代绑定为 `/Users/agoxq/.codex/worktrees/ql-market-date-1229/QuantLab-FE`，分支 `codex/show-market-overview-date-1`。绑定目录 inspect 为 retained-v1 v1.0.0 `aec43e9`，与前端主目录的 AGENTS.md、FLOW.md、编码指引和检查脚本一致。编码审批范围 `15173d574565ded002e1b96af345f57195e7926c1cfec13a87bd666c11dab1b6`。
- 2026-12-29 工作树 Coding 准入通过，[任务与回归证据](coding.md)已核对。候选无额外提交，工作树干净。

reviewed QuantLab-FE 1 9df4c45785ca6df3a95a67eb20df8c378fadfa0c 00579e9ac66002ca6d45f8d67a16294d1d377204a70ad83518ca0d5f546ff813 逐行检查 ba9bc15 以来唯一提交的完整差异，仅改 MarketCenter 的查询归属及日期框，添加本需求的模拟行情浏览器测试，未引入其他工作树修改或新依赖。

reviewed QuantLab-FE 1 7e7b1b113ba36906cdb9e75a4e802af7a99b6e4a 9e1bbafe88f80170cecfe097b4a800cf9b26bf33794de257041b4d31e15ced76 完整核对 ba9bc15 以来两项提交。页面差异与 9df4c45 完全一致，后续仅改本需求的浏览器测试，补齐宽度响应、限定面板并检查页面异常，无依赖和其他文件变化。
