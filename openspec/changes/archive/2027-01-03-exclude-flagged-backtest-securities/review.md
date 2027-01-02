# 变更交接
- 当前阶段 Deploy，生产 03 已成功交付，待封存和规格同步。
- 2027-01-03 01:38:00 北京时间，prod/quantlab.wang/backend 已安装 70e84557。260 个标记、四服务、三个池、双模式八窗口、备份、清理后复查均通过。无重复发布事项。详见 [交付记录](release.md)。

|决策|状态|日期、范围、版本、用户决定依据|
|---|---|---|
|需求|已确认|2027-01-03，用户答复「260 只，全时段排除，手动解除」「确认，严格模式和研究模式都过滤」。包括预检前过滤、排除明细、全部命中拒绝、保留股继续校验和历史任务不变。|
|技术设计|已确认|2027-01-03，用户原文「确认 TD v1 和 9 项开发任务，开始编码吧」，对应下列设计、任务摘要与 gates.json 的 coding 范围。|
|产品验收|已确认|2027-01-03，用户原文「确认验收 70e84557 版本，进入发布准备阶段。」对应 QuantLab 后端唯一成员 exclude-flagged-backtest-securities，候选 70e8455775c44e334682fab01f9fc004ba4e51de，清单 d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba，[报告](test-report.md) SHA-256 bfa906bc69dfa133a6e65af1f0ae4b135c4217b773d7d07b8e91d912c5930457。仅确认验收与准备。|
|生产授权|已确认|2027-01-03 用户原文「确认将 70e84557 快进合入 dev，然后部署」。按 release.md 唯一目标 prod/quantlab.wang/backend 和已验收原包执行，先合入后部署，尝试 exclusions-70e84557-0103-01。|

## 变更与回退历史

2027-01-03 01:38 生产 03 success，回执 b7f9b474785e7ebf99b79f1a20c189e7c2f3f00813480c6ba98dc007acb86a54，原包未变。dev 已包含代码。后续仅提交本变更归档与三项规格，远端验证后释放本项绑定，保留工作树。

2027-01-03 生产 02 已停止并回切。回切看板恢复后核实 4 项旧程序、配置、5,853 行原值一致，当前 0 标记、保留 opening-v1 批次。日志重放 3 个池和 8 个窗口均符合预期。针对“若确认旧服务已恢复、全部原值未变、8 个窗口实测符合预期，是否授权第 03 次在同一生产目标部署原包 70e84557？将修正校验，并仅按第 02 次回切记录逐只恢复这 260 个标记，保留批次记录。”用户原文「确认，满足上述条件后执行第 03 次」。唯一目标 prod/quantlab.wang/backend，操作 exclusions-70e84557-0103-03，执行范围见 release.md。

2027-01-03 用户原文「确认继续部署 70e84557，执行第 02 次生产尝试。」目标 prod/quantlab.wang/backend，唯一验收版本 70e84557、原包 a6e3c666…，操作 exclusions-70e84557-0103-02。

2027-01-03 01:22 生产 02 仅准备。已按同一制品重新核对基线和计划，断网库使用正式备份验证触发器、迁移和初始化通过。[记录](release.md) 含恢复依赖和执行端修订。后续依 FLOW.md 重新授权新尝试，不重做快进。

2027-01-03 01:21 详见 [生产 01 失败与复核](release.md)。原生产尝试维持 failed，旧修订与服务复核通过。不得重复合入或重发原意图。

2027-01-03 01:05 发布准备。已按原 group 和 scope 记录整版验收，见 [准入结果](evidence/prepare-01/approval.json)。项目 deploy 覆盖指引生效。远端两次 fetch 和生产实测无变化，制品原包与指定 7 项摘要一致，8 项 AppleDouble 元数据不安装。生产单表只读流核对和本地模拟恢复通过。未创建生产备份、未发起合入或部署。下一步取得合入决定后复查基线，生产动作继续按独立授权执行。

2027-01-03 用户提出数据库异常标记并在预检前剔除。核对 259 只未匹配限价的证券和 600145.SH 的开盘冲突，告知 2025 年将排除 241 只，其中 236 只北交所证券，用户明确选择上述范围。PRD v1 和规格的 td 范围 1b6e92304e0d8017246bfc322a81e278e8bbfcc4b6495c8636746e036aa26f9d，严格校验通过。仅只读核对清单，未更改生产。

## 证据索引
- proposal.md、prd.md、specs/、evidence/candidates.tsv。按 ts_code 升序、每行 LF 的代码摘要 be58357fcc03eb852c53b46b0700e5ef726363c4c9ada758e3b408e55ca5cb52。QuantLab inspect 为 retained-v2，6aff86d2，默认 devflow-prd、devflow-td，尚未绑定工作树。
- gates.json 已记录 PRD 决定。2027-01-03 严格校验及 td 检查通过。设计 SHA-256 为 9c850d428b648c2f21c05711c385a0df25cf18bbf52e114d010c37a7665ea31f，任务 SHA-256 为 8c1295ed9302656cf4705c663a0a41dfb761ee7b598c80abc9cb3d7dc6d44a2d。
- 双向核对 G1 对应 D1、1.1–1.2，G2 对应 D2–D3、2.1–2.3 及 3.1，G3 对应 D4–D5、3.1–3.4。17 个场景在设计和任务均可定位，无额外实施项。实际库身份、历史窗口计数及性能尚待验证。

## 整版测试

2027-01-03 验证完成，见 [测试报告](test-report.md) 和 [验收范围](evidence/test-01/acceptance-result.json)。必要 AC 通过，专项未运行部分另列。prepare-release 缺用户验收，暂停合入及发布。待确认整版 70e84557 后再按原范围登记验收，生产环境、版本和尝试须另行授权。开发工作树仍为第 1 代 persistent，HEAD 与 reviewed 同为 e3d18445，无暂存、未暂存、未跟踪或未覆盖修改。测试及构建导出均保留。

2027-01-03 通过 retained-v2 的 devflow-test，核对 prod/quantlab.wang/backend 手动目标。生产回执 research-8b3308a9-0102-01 和运行文件摘要与上一交付一致，生产实装 8b3308a9 至远端 dev 93349de7 仅含 OpenSpec 归档。未决查询 no-changes，仅本需求试合，无文本冲突，暂存树与开发提交一致。清单 d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba，候选 70e8455775c44e334682fab01f9fc004ba4e51de。test 和 build 两次导出树均为 d4495e1cd0a51b87c637d9165d9e4cc61176d5fe。见 evidence/test-01。

## 并行变更
- 2027-01-03 已完成 QuantLab 第 1 代绑定，/Users/agoxq/.devflow/worktrees/009d1c864100035511a5a743/QuantLab，分支 codex/exclude-flagged-backtest-securities-1，起点 93349de76a73c919148d665c92d80ecc8868bb41。初始状态 clean，persistent，采用 devflow-coding，无迁移。
- 规格主仓及唯一目标 QuantLab。远端 dev 和本地 origin/dev 已核对为 93349de76a73c919148d665c92d80ecc8868bb41。初次检查工作树状态 unbound，无本项 isolation.json。主仓 coding 检查提示 no binding。首次绑定后在目标目录重新检查并取得审批范围，不能继承主目录未提交改动。

reviewed QuantLab 1 e3d184457713d8b8aeee075b3767bbb93c7c8a9a 7e85de6226397c3e627af366bd4b799cb79f7e049875150fe663a423e9566edf 已核对基线至开发提交共 35 个文件，含批准清单、增量迁移、维护命令、回测分池和证明、详情投影、MCP 校验、只读对照及回归用例。生成代码与 proto 同版，无主目录改动、其他分支提交或部署操作。
