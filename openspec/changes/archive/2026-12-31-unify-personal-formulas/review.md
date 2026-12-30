# 变更交接
- 当前阶段 Deploy 生产交付完成，02 批次验证通过，未回滚。
- 阻塞与下一步　无生产阻塞。按[交付记录](release.md)封存，归档正式规格并单独推送至 QuantLab dev，验证后仅释放本项绑定。前端已在 dev，无需重复发布。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2026-12-30 用户原话“那就按你建议的方案统一一下公式管理，保留用户原来的本地公式，支持在我的公式里面直接删除，暂时不做用户隔离。”范围 8e62c6243f8394ca502aa0d282b3ffa99c3c6b95d1168069384675927bca9431，含 AC-3.2。|
|技术设计|已确认|2026-12-30 用户原话“确认，就按这份技术方案和开发任务清单进入 Coding 阶段，注意保留用户原来本地保存的公式。”TD v1 与任务原文摘要复核一致，范围 0d16dc73639d04a5eec384857d26d9ada6e24952f2daca734f66de9e60ab6f87。|
|产品验收|已确认|2026-12-30，前端 d7c0a1dd，范围与依据见整版交付记录。|
|生产授权 02|已执行|2026-12-31 用户原话“确认授权 02 批次重新上线 d7c0a1dd 版本，出现异常按原方案回滚。” 00:41:46 切换，00:57:09 三轮验证通过。[成功回执](evidence/production02/deployed.json)。|
|生产授权 01|已结束|2026-12-31 用户原话“确认 d7c0a1dd 版本的发布和回滚方案，上线。”仅适用于[已审方案 v1](release.md)的主站前端、指定原包、合入和本次切换失败时的回切。|

- 2026-12-30 用户明确暂不上线。2026-12-31 新指令确认方案并要求上线，覆盖按方案从 246c95518a66d9568f3b8a589d6cc3a20efabb9e 条件快进至 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267 的手工合入 merge-personal-formulas-d7c0a1dd-01，以及生产批次 personal-formulas-d7c0a1dd-01。仅此批次，原修订 web-feedback-246c9551-01@64514-2524947，原包 SHA-256 0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586。不含直接操作用户数据或调整服务器配置。

## 变更与回退历史

- 2026-12-31 用户原话“确认授权 02 批次重新上线 d7c0a1dd 版本，出现异常按原方案回滚。”[生产输入](evidence/production02/deploy.json)与[本次范围](evidence/production02/scope.json)对应 QuantLab-FE 主站 prod/quantlab.wang/web 的 personal-formulas-d7c0a1dd-02，由 246c95518a66d9568f3b8a589d6cc3a20efabb9e 的 web-feedback-246c9551-01@64514-2524947 更新至 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267。仅含 unify-personal-formulas。清单 868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6，原包 0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586。group 0fb06bc102a2b48f9e383b1fd031e1f26f7c8f230bb27230d44718c9a00836ef，scope 1ee41717e726ee1d097a71e089654a4493f5e2005f33e909107550e6fbdf936d。允许单独等待短时数据库活动至多 60 秒，仍忙即停止。出现异常按原方案回切。

- 2026-12-30 主站先更新到 246c9551，前端 dev 一度落后。首轮 status 暂停，期间完成[开发版预检](evidence/test/source-report.md)。前版同步后首次试合又因前一项归档占用暂停。待其正常释放后重新核对版本、状态和计划，继续试合。未操作前一项绑定。

- 2026-12-30 提交评审时 PRD 保留了单条删除的两个选项。后续用户确认采用 AC-3.2，保留已有可见范围，允许从个人库主动另存和确认删除。保留原始评审稿，未授权操作任何实际用户数据。

- 2026-12-30 用户提出“那就按你建议的方案统一一下公式管理，注意保留用户原来本地保存的公式，不同用户之间要做好隔离”，随后调整为“算了，先不做用户的隔离吧”。沿用已有访问范围。用户随后询问删除办法与暂存不可见原因，单条删除列为建议，未执行删除或迁移。

## 证据索引
- 2026-12-30 重新核对主站、dev、清单与验收输入，独立启动器及前端有效版本脚本的 [prepare-release 检查](evidence/release/prepare.json)均通过。原包、独立复建、双向旧页切换和回滚后存储原文检查见[准备记录](evidence/release/methods.md)。生产与远端 dev 均为 246c9551，未发起合入、部署、回切或封存。
- 2026-12-30 用户要求“那就进入 Test 阶段吧，重点验证用户原来本地保存的公式是否都能正常显示和使用，删除本地公式是否会影响云端公式。”沿用原需求及设计，主仓与业务仓核对 retained-v2、严格校验及 Test 准入。独立预期见 [expectations.md](evidence/test/expectations.md)。本次决定仅进入测试，未确认验收或生产操作。
- 2026-12-30 Coding 交接时 `openspec validate unify-personal-formulas --strict` 通过，OpenSpec 进度 6/8。前端绑定目录使用独立启动器和有效主仓脚本执行 `check --action test` 均返回 allowed=true、missing=[]，需求和技术范围均未变化。仅完成准入，正式 Test 和 Deploy 尚未执行。
- proposal.md、prd.md、specs/personal-formula-sources/spec.md。规格主仓 QuantLab，预期业务目标 QuantLab-FE。两仓 inspect 均为 retained-v2 6aff86d29d63b9fce0ba5d10b5f851d7bd053126，PRD 均选 .agents/skills/devflow-prd/SKILL.md。
- 2026-12-30 openspec validate unify-personal-formulas --strict 通过。两仓 check --action td 均返回 3，仅缺 td 决定。待审范围 8e62c6243f8394ca502aa0d282b3ffa99c3c6b95d1168069384675927bca9431，gates.json 未记录审批。
- 核对本地源码与前端 origin/dev 快照 926455a，未访问真实账号或浏览器数据，未修改业务代码，未进行运行时验证。
- 2026-12-30 用户确认需求后按原文和上述范围记入 gates.json。两仓 td 检查通过，均选择 .agents/skills/devflow-td/SKILL.md。OpenSpec 严格校验通过，逐项核对规格、设计及任务，13 个场景均有对应任务，10 个任务编号唯一。此处为文档核对，不计作业务测试。
- 待审文档 SHA-256 为 design.md 4ab70443ce5a91d14d9a106780701dd0e13b366d23b3be6a778fbcdeb1feac57、tasks.md 90d7800942a164cb316769d3a3f7348974562ebc419b179b91258f70c74ef4f9。待前端绑定后使用实际 check 返回的 coding scope 核对同一版决定。

## 并行变更（适用时）
- 2026-12-30 通过 git ls-remote 核对前端 dev 与 origin/dev 同为 926455abf8874c4606466f4b774c7cb6608ce57d。前端第 1 代 codex/unify-personal-formulas-1 绑定 /Users/agoxq/.devflow/worktrees/4c9897e643832b9363df0eaa/QuantLab-FE，初始工作树干净。使用独立启动器解析前端主仓的 retained-v2 和 devflow-coding 指引。
- 规格主仓 QuantLab，唯一业务目标 QuantLab-FE。2026-12-30 workspace status 为 unbound，未建立 isolation.json，主目录 coding 预检因没有工作树绑定返回 3。前端本地 origin/dev 926455abf8874c4606466f4b774c7cb6608ce57d 为调研快照。用户确认设计后重新核对实际主干及其他并行变更，不能沿用主目录未提交修改。
- 2026-12-30 绑定后使用独立启动器和前端主仓版本的流程脚本完成 Coding 准入，技术审批范围与确认时文档一致。任务原文仅调整勾选状态。逐项失败断言、最小修复与回归见 coding.md 和 gates.json。单测 23/23、开发与构建后专项各 18/18、构建内置检查 4/4。未迁移实际数据或发布制品。

reviewed QuantLab-FE 1 6a05fdbb14df03fb0bf5e129f9d3648b10f75f8f 3df3e56d2d3339f609137fad86acf2616ebbe682174a87410340391e4d0925e5 核对从 926455a 起唯一提交和完整差异，8 个业务文件限于来源读写、工坊、选择器和社区回退，另有 2 个专项测试。独立 Git 差异与候选一致，未混入其他改动，工作树干净。

## 整版交付（retained-v2 生产交付时按目标填写）
- 2026-12-30 [目标](releases/targets.json) QuantLab-FE dev 手工交付 prod/quantlab.wang/web。主干与线上均为 246c95518a66d9568f3b8a589d6cc3a20efabb9e，修订 web-feedback-246c9551-01@64514-2524947。无未决操作，无待发合入或其他依赖。整版仅含 unify-personal-formulas。
- [冻结清单](evidence/test/out-freeze.json) 868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6，试合候选 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267，树 9073cec5ceca254ac850f70a98b7940147c4ef54。唯一冲突工坊，库与训练回归 37/37。[命令和证据](evidence/test/commands.md)含测试、构建、制品核验和各次失败。交接留存两次导出与试合目录。
- [待审范围](evidence/test/acceptance-scope.json) group c420104a85ac94a62907adf7314b08c8c41b7c5393f0e1a227a4f8130342f374，本项 scope 4a673eb60f241baf4f6452bd2ba90ae5e191757e48a45a498eda9e53d7061e33。仅记录检查结果，未登记验收或生产授权。没有合入或发布尝试。
- 2026-12-30 用户原话“确认验收 d7c0a1dd 版本，进入发布准备阶段，整理一下发布和回滚方案给我确认，暂不上线。”本次验收绑定 QuantLab-FE、prod/quantlab.wang/web、候选 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267、清单 868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6，唯一成员 unify-personal-formulas。group c420104a85ac94a62907adf7314b08c8c41b7c5393f0e1a227a4f8130342f374，本项 scope 4a673eb60f241baf4f6452bd2ba90ae5e191757e48a45a498eda9e53d7061e33。沿用验收时的[报告](test-report.md)及其已披露的 3 项旧脚本失败，不改写历史报告。方案评审与生产执行另行决定。
- 2026-12-31 用户原话“确认 d7c0a1dd 版本的发布和回滚方案，上线。”已核对[本批生产输入](evidence/production/deploy.json)，唯一成员 unify-personal-formulas，清单 868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6。主站前端 prod/quantlab.wang/web 由 246c95518a66d9568f3b8a589d6cc3a20efabb9e 的 web-feedback-246c9551-01@64514-2524947 切至 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267，原包 0fd08e1bdf43fcd91348e26acc792eff6ffa51a67d3a49a60211e193a076a586，操作号和尝试均为 personal-formulas-d7c0a1dd-01，按原计划备份和失败回切。group ec7191c41f3f9f315d69a051810e8f0623766fd1b09181759e841c17e6fcf75c，scope d0943dc86539799645f68a4dc6f7ffe2600a1432f48a1d9a541cec457418aa0d。
- 2026-12-31 首次合入因 HTTPS 未取到用户名，经两侧核对未执行并按原号登记。GitHub CLI 预演通过后再核对两仓及现网，使用 merge-personal-formulas-d7c0a1dd-02 完成唯一一次远端快进。已读回 dev 等于 H。未改变生产批次。
- 2026-12-31 00:13:39 生产 personal-formulas-d7c0a1dd-01 在备份和制品核验后因数据库活动计数非零停止，current 始终为原修订。已保留原失败及恢复复验通过两项事实。无未决操作。新版生产验证未执行。仅合入 1 次，无需再次推送前端。personal-formulas-d7c0a1dd-02 尚未获授权。[核验范围](evidence/production/next-scope.json)仅缺新的 production 决定，group 0fb06bc102a2b48f9e383b1fd031e1f26f7c8f230bb27230d44718c9a00836ef，scope 1ee41717e726ee1d097a71e089654a4493f5e2005f33e909107550e6fbdf936d。原验收未变化。
- 2026-12-31 02 独立授权见上。生产及远端 dev 均为 d7c0a1dd87a2839f6e50d3b40f1e49118a73f267，实测 personal-formulas-d7c0a1dd-02@64514-2621441。台账 delivered。当前前端绑定第 1 代，源提交 6a05fdbb，工作树无已跟踪或普通未跟踪改动，ignored 的 dist 和 node_modules 不作交付输入。保留工作树、分支和试合导出。
