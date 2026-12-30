# 变更交接

- 当前阶段 Deploy 生产交付完成。2026-12-31 第 04 批已上线，三项验收通过。
- 阻塞　无。前三批结果按历史保留。
- 下一步　按流程封存和归档，核验远端后释放本变更登记。分页性能单独跟进。

| 决策 | 状态 | 依据 |
|---|---|---|
| 需求方向 | 已明确 | 用户先提出“这个过滤应该从用户开始回测或者开启模拟盘的日期开始生效”，随后要求“那就按照这个方案调整 FILTER 的计算逻辑，结合之前未上线的改动，重新梳理一下回测和模拟盘还有哪些问题需要解决。” |
| PRD v1 原稿 | 已由 v1.1 取代 | AC-01 至 AC-07，共 15 个场景。新增边界见 prd.md 末节 |
| PRD v1.1 | 已确认 | 2026-12-30 仅 P0、P1，依据见范围决定与 gates.json |
| 技术设计及任务 | 已确认 | TD v1，D1 至 D7，1.1 至 4.2 共 15 项 |
| 产品验收、生产授权 | BE6、FE4 已验收，生产未授权 | 详见末节，两项决定独立 |

## 变更与回退历史

2026-12-30 新建独立变更。新运行起点规则影响 expand-formula-backtest-coverage AC-05 中 FILTER 的起日前事件断言以及 align-forward-backtest-execution AC-5 的旧历史夹具。两项旧版审批对变更后的范围不适用。旧候选原记录、制品和审批保留，未修改历史、迁移或推送。

## PRD v1 送审时的证据与并行工作

- proposal.md、prd.md、specs/strategy-run-filter/spec.md 和 integration-review.md。严格校验通过，PRD 与规格逐条核对 7 项要求和 15 个场景，文内本地链接可解析。逐文件比较为只读调查，未合并或执行新版业务测试。
- 规格主仓 QuantLab。目标 QuantLab 及 QuantLab-FE 均为 retained-v2，默认 devflow-prd。开发从 Coding 开始另行绑定。旧两项为 retained-v1，工作区及提交见联合核查清单。
- 两仓 td 均退出 3，仅缺本版 td。待评审范围 585b6f2ca8883fad499b26b80294cdbf6b03de4ed2ad987c4e15605d5cced04f。依据 AGENTS.md 和 devflow-prd 暂停后续阶段，gates.json 保留空审批。

## 2026-12-30 范围决定

用户原文“P2不管，其他的继续”。承接上一轮提请确认的完整清单，确认 P0、P1，排除 P2。v1.1 原样沿用 AC-01 至 07，将清单中日历、错误与删除保护、指定停牌修正列为 AC-08 至 10。原 v1 待评审范围仅存历史，未记为审批。当前决定仅为需求，未授权生产写入、部署或迁移。两仓 td 范围见 gates.json。

## TD v1 交接 · 2026-12-30

- 两仓均为 retained-v2 6aff86d，默认 devflow-td。用户原话逐字对应 review.md 和 gates.json 后，两仓 td 退出 0，PRD v1.1 范围为 5d66c827e8bf194f3c102ce9983b397221b450492db08c59ad72405d80df762e。严格校验通过。两份规格与 PRD 共 10 项、20 个同名场景，均已关联设计及任务，任务编号唯一，前置依赖均有定义，文内链接正常。
- design.md SHA-256 3026e4b74fab5c11e510aebcfdf13ade1e81b76fd1ec69513813ff2141a4f42d
- tasks.md SHA-256 7600c46e0ac0e510edf4c6e7ce950e4c82e2875c12bf7dfa5284c4e2b3c113a5
- 交接时本地 origin/dev 为 QuantLab c7dd3e316db78b1d10e28fb6546c3c2764d2ac55（相对 0add5fac 为归档）、QuantLab-FE 246c95518a66d9568f3b8a589d6cc3a20efabb9e，作为拟用基线，创建前重查。前端新增交集见 D1。没有复用旧候选或继承主目录未提交文件。
- 两仓 workspace --action status 与 coding 均报告 no binding，未创建 isolation.json。新需求尚无工作树，未取得技术方案及任务决定。按 AGENTS.md 和 devflow-td 停在 TD。未改业务代码，未运行新业务测试，未写入数据库或执行部署。历史候选的版本、审批和工作区未改动。

## Coding 2026-12-30

用户原文“确认以上技术方案和开发任务，进入 Coding 阶段，继续开发。” 核对原稿摘要一致，本次仅开发。远端 dev 与拟用基线一致，已按 isolation.json 绑定 ~/.devflow/worktrees/ql-filter-1230 下两仓第 1 代。

## Coding 候选复核 · 2026-12-31

用户针对 INDEX_CLOSE 决定“按实际数据覆盖开放，所需日期缺报价就明确提示，其余暂缓函数保持原状”。作为 D4 与 AC-06 的执行依据，原审批范围不变。逐项证据见 coding.md。两个持久工作树均为第 1 代，父提交和 isolation.json 一致。各一笔本地提交，完整二进制差异独立重算摘要与 candidate inspect 相同，无冲突标记。两仓暂存、未暂存和未跟踪均为 0，前端 ignored 仅 node_modules 和 dist，均为可重新生成内容，不作为交付。无迁移、无生产写入。

reviewed QuantLab 1 682e50d3b0eb634a8b36c70dc6933828006123dc 16aaddfba41c94940e620535dfd17461e55fdd78870fc19a906f46e94621e902 核对 c7dd3e31 起 272 文件完整差异及唯一提交，复用 b8af50d1..c2bede8 与 62e4835..76201bf，统一 replay_snapshot 三处冲突，新增运行状态、数据证明、日历、限定修订及测试。
reviewed QuantLab-FE 1 a77caa3823f82d4b04243a685df9a0417029ee82 7c824e5e2ef936e17772b635453a942ce10a8bc9c5a79933e342b489ddbb62c3 核对 246c9551 起 29 文件完整差异及唯一提交，复用 bef2999..3a15b44 与 0db737b..41aabd9，保留主干 ChartWorkspace，合并详情结算与研究入口懒加载，补充口径与预览。

### Coding 交接结果

2026-12-31，15 项开发任务已记录。OpenSpec 严格校验、两仓 check --action test 均通过。两仓 reviewed 均等于 HEAD。前端工作区报告 unprotected 的唯一类别为上述 ignored 构建目录，业务源码均已提交。开发隔离库已停止。Coding 无剩余阻塞。尚未开始整版 Test、产品验收或 Deploy，真实未来日历与目标批次仍待核实。

## Test 进入 · 2026-12-31

用户要求“进入 Test 阶段，继续进行整版集成测试。” 已核对两仓版本、开发准入和持久工作树，仅授权测试。

### Test 退回 Coding 并复验 · 2026-12-31

旧后端候选 5c150f4e 的数据库预检失败，停止用于验收。原始现场及首次断言保留。修复未改变需求、架构及契约。前端候选不变。

reviewed QuantLab 1 3ceb5b20e80a829fce15bc27d3ba0df19edfc54d d9e2c59ec064ec927876f57124108cc0e5935473f482dbac659e853473f7ef7e 核实 c7dd3e31 至 682e50d3 和 3ceb5b20 两笔提交完整差异。新增仅 batch_data_test.go 和 replay_snapshot.go，保留原断言，补齐指数未发布版本提示及批量预检契约。

### 第二次 Test 退回与恢复 · 2026-12-31

911fef5f 通过通用回归，附加证券历史真实数据库夹具复现当日名称失效，退出候选。修复后重复运行通过。个人公式生产切换中，重读回执后再规划前端。

reviewed QuantLab 1 cff3f5eb86cd48abf815eccbe041300ea8b89dd6 4676583798b6fd74feb2fa72949a6b445a2c121bf25bb30cbac895f63c5cfa49 从 c7dd3e31 核实 682e50d3、3ceb5b20、cff3f5eb 完整差异，最新仅改当日已可见目录的上市区间判定和对应回归测试，保留可见性及跨日隔离。

### MCP 集成用例更新 · 2026-12-31

92630e5b 的附加 integration 标签回归发现旧预期与 AC-03 冲突，已修正复验。保留原测试记录，重新试合。

reviewed QuantLab 1 e3bfbd4bb27d8e111038765350148afd790fa457 58a83d6d017b7d3661fa9265c0ac51c0a319dec8afd398c640747667c8bf5c79 从 c7dd3e31 核实 682e50d3、3ceb5b20、cff3f5eb、e3bfbd4b 四笔完整差异，末笔仅改 research_run_test.go，把旧 FILTER 历史断言移至独立 EMA，新增 MCP 口径与起点校验。

### 附加数据库性能检查 · 2026-12-31

订单投影对照缺结算列，已修正测试夹具。未触及的成交分页查询在原主干同样全表扫描。保留该可选性能失败，单列既有风险，不作性能通过声明。

reviewed QuantLab 1 4f543cfdb8f92f1e7234a512513b2e0620948dba 4dfe02f79c8b9a55bf78ee22a2df7040066a5b07a5c4aef4f2d09d6e232c73b0 从 c7dd3e31 复核五笔提交和完整差异。前四笔来源如上，末笔仅 evidence_plan_test.go 两侧补相同结算列，订单及成交分项报告，不改查询和原断言。


### Test 整版交接 · 2026-12-31

用户要求进入 Test，继续整版集成测试。此消息仅确认阶段。最新主干个人公式已交付且归档，两目标的增量均仅包含本需求。核实 observed14、observed15 一致。旧候选保留追溯。后端、前端均已独立导出测试和构建，两个临时数据库容器已停止。详见 [测试报告](test-report.md) 和 [复验说明](evidence/test/commands.md)。

AC-01 至 AC-10 必测通过。既有成交深分页计划不满足性能断言，另有 154 个条件用例未执行。跨年和停牌均为隔离验证，生产数据仍待按权限核对。prepare-release 仅查询范围，两目标均返回 3，唯一缺项为该需求对应的人工验收。未登记审批，未合入或部署。

报告 SHA-256 为 0ad71a1a38cacc4b52e23192889cf70277327c4d92d6f78a23d15cd2d11401f3。

- [BE6](evidence/test/BE6-acceptance-scope.json) 的 H 为 `6a7984bae9a56a0b7970b8e7a9040eac5a837ff4`，R 为 `fb2ef52a89e23ebee03aca78a3a9e5d903c97c38eac42de0a52303591367e0fe`
  - group `e675dca2ee5d7f930fbc280e0b4a04faafb1c059dd4386c05127966568672320`
  - scope `ec3483139dc7db2837dd2eee96ee793ef04ffa0497d9d3a3226ff71fd261d238`

- [FE4](evidence/test/FE4-acceptance-scope.json) 的 H 为 `9109c653d279317d33b3bbbf22878471ad173993`，R 为 `11187ecb74dc2977991ffcce97b2b8fe8d9006dfccfd80e3c89ac0c8a01f2635`
  - group `fd09ddd673edf0c0a80f67c41c2be5fe2c8cdb8319a019aa33334eeda06b0ce9`
  - scope `aa56c8d45a65c4b276f09387e494dc9f72ceba2c068c265a0964ede333344ec1`

## 整版验收与 Deploy 准备 · 2026-12-31

> 确认本次前后端整版验收通过，成交明细分页性能问题后续单独优化，其他三项作为本次上线的验收条件，进入 Deploy 阶段，继续。

验收仅覆盖上节两仓列出的 BE6、FE4 报告及对应 group、scope。成交明细分页另行优化。上线验收包括交易日历自动维护与 2027 覆盖、容百科技 2026-01-16 停牌单日修订和 250 日窗口复验、实际所需指数报价覆盖及缺价提示。进入 Deploy 与具体生产操作授权分开记录。

双方 prepare-release 通过。详见[发布和回滚方案 01](release.md)。已核对查询权限及技术推送权限。未执行合入或生产操作。特别注意指数需按两指数共 291 个日期核验，原始报价存在不等于按策略日可用。

01:37 前只读演算确认两个来源的收盘价匹配，按方案预计可覆盖 T02 原回测 242 个交易日的指数窗口。未在生产写入。已记录 ETF 份额、历史板块及宽度任务的既有异常，仅按当前业务范围复核。

## 2026-12-31 · 用户对方案 01 的明确授权

> 确认本次发布和回滚方案，授权后端 6a7984ba 和前端 9109c653 合入 dev 并上线到 quantlab.wang 生产环境，按方案完成数据修订和三项上线验收，失败时按方案回滚，继续。

仅对应[原方案](evidence/production01/approved-plan.md) SHA-256 e871c323e5b2f56518601d6525837afb0deb8dc1a2a82ff1bd81c194e5784388。合入和生产分别登记，生产按实际落点及制品核对范围。

### 两仓合入完成 · 01:59 CST

第一次本地 dry-run 的 refspec 被 shell 误解析，未发起外部写入。修正后按方案分别登记 merge 并快进，两仓实际落点均等于 H。[后端回执](evidence/production01/BE6-merged.json)、[前端回执](evidence/production01/FE4-merged.json) 与[远端复读](evidence/production01/post-observed.txt)一致，实测生产仍为原修订。

### 生产授权范围 · 方案 01

- BE6 · filter-be-6a7984ba-01 · prod/quantlab.wang/backend · 6a7984bae9a56a0b7970b8e7a9040eac5a837ff4 · group `64142bac54409124cce31d8efb3c6c82a8ae7f5051c35085cd0cc379258f1311` · scope `c5012aad840aacc845e48929de7001c021a51ddbf95896ae676c1ed0e1f874e1`。仅适用上文授权及 [执行输入](evidence/production01/BE6-deploy.json)。

- FE4 · filter-web-9109c653-01 · prod/quantlab.wang/web · 9109c653d279317d33b3bbbf22878471ad173993 · group `948be68522b5998e08cb55883454d76cfc32a433b82e57c8f51e321285dbfce4` · scope `f7c12871fd9af5efc59ab49cf0a89ba278b6db455586ed2f4560a60c8aebf806`。仅适用上文授权及 [执行输入](evidence/production01/FE4-deploy.json)。

### 02:10 生产前复核

见 [发布记录末节](release.md)。已通过的生产检查仅对应原授权，未启动生产操作。补充授权只涉及两条新增历史收盘版本。成交明细分页仍单独处理。

### 2026-12-31 02:16 · 补充授权

> 确认追加 2025 年 9 月 25 日的两条指数行情记录，其他发布和回滚方案保持不变，继续上线。

基于上一条生产授权，唯一调整为增加 2025-09-25 的沪深 300、上证指数收盘各一条。起止日为 2025-09-25 到 2026-12-11，292 个交易日，最多 584 个收盘版本。两仓程序、原包、主干落点、目标、单日停牌、跨年日历及回滚条件不变。原生产检查留作历史记录，执行取最新批准范围。

### 追加两条后的生产授权范围

- BE6 · filter-be-6a7984ba-01 · prod/quantlab.wang/backend · 6a7984bae9a56a0b7970b8e7a9040eac5a837ff4 · group `6b3c394315376f1b3bf6604f3583dd612e929827d3841b4d047589eed02fe835` · scope `ec8452582782d4566c5eab8771c1b097e64261c7fe1321f57b0b6cef6fdf35fd`。以上两条用户决定共同覆盖 [执行输入](evidence/production01/BE6-supp-deploy.json)。

- FE4 · filter-web-9109c653-01 · prod/quantlab.wang/web · 9109c653d279317d33b3bbbf22878471ad173993 · group `ca4e72a7d64431287d12c0bb423b9d7836e0362bfe7e80eaecccabdf65c57315` · scope `1ada7a2cb070da1bdede712203657999db429ddbe61f310b642ab14a77983fbc`。以上两条用户决定共同覆盖 [执行输入](evidence/production01/FE4-supp-deploy.json)。

### 2026-12-31 · 第 01 批失败，原站复验通过

- 批次 filter-6a7984ba-9109c653-01。[执行记录](evidence/production01/live.jsonl) 显示 02:18:38 持锁，原包及旧程序、配置和 1603 个站点文件备份核验完成。02:24:58 在停服前恢复行情备份时，隔离 PostgreSQL 创建 ql_events 失败。原因是本批恢复命令漏配生产已有的 shared_preload_libraries=monitor。未切换程序或入口，未迁移，未写计划日历、停牌、指数或用户数据。三项新版本验收均未执行。
- 02:24:59 按授权停止扩大范围，停止隔离容器并恢复调度。[主机复查](evidence/production01/recovery-readback.txt) 与 [原基线](evidence/production01/post-observed.txt) 对比，六个服务的 PID、可执行文件及原站目录身份、入口摘要未变。11 个定时器已恢复，原停牌修订仍为 5515，目标区间无新增收盘修订。旧版 [公网路由](evidence/production01/web-recovered.txt)、Nginx、健康和工作台均通过。两仓均保留 failed 并记录恢复 pass，[后端回执](evidence/production01/BE6-recovered-result.json)、[前端回执](evidence/production01/FE4-recovered-result.json) 下一步均为 plan。生产未上线，不归档。
- [断网诊断](evidence/production01/restore-diagnosis.log) 使用相同镜像及本批行情备份，补齐预加载后恢复通过。30914 个历史修订、62760 条停牌投影，5515 的 16 行及指纹一致，两指数各有 292 个源日期。02:26:14 已确认独立诊断容器消失。该诊断只验证行情备份可恢复。原脚本在迁移预演前会提前停止隔离库，辅助检查因恢复失败未触发，后续改为迁移预演结束再停库。
- 依失败保留规则，未清理本批现场。VM-0-11-ubuntu 设备 64514，/opt/quantlab/backups/filter-6a7984ba-9109c653-01 inode 1311497、/opt/quantlab/.stage-filter-6a7984ba-9109c653-01 inode 142985、/var/www/quantlab/releases/filter-6a7984ba-9109c653-01 inode 2624659，另有数据盘同批备份目录和已停止的断网演练容器。未使用其备份覆盖生产。

### 第 02 批准备 · 未启动

两仓 [后端状态](evidence/production01/BE6-status-recovered.json) 和 [前端状态](evidence/production01/FE4-status-recovered.json) 都已回到 merged / plan。按 FLOW.md「结果、恢复与归档」，失败后重试须新尝试和新授权。已请求第 02 批重试，未登记新生产授权或 begin。第 01 批的授权仅保留为历史。

拟用 filter-be-6a7984ba-02、filter-web-9109c653-02，批次 filter-6a7984ba-9109c653-02。两仓沿用已合入原包，SHA-256 复核通过。重新持锁、重新做新目录备份，旧现场保留。数据范围仍为 292 日两个指数各一条、容百科技单日及计划日历，验收与回切条件沿用已确认方案及补充范围。仅调整发布工具，隔离库预加载 monitor，明确核验启动配置，预演 0007 和 0008 后再停隔离库，生产迁移先于行情变更。历史修订按同一快照分两段取互斥集合，[只读查询计划](evidence/production01/query-review.txt) 证实命中索引。两脚本通过语法及顺序静态检查，未据此认定上线成功。若获授权，重新核对远端、线上基线、实际运行时刻、上游日历及操作窗口，重新生成两仓执行输入和范围，启动本地预览库并检查就绪，再逐仓通过生产检查。禁止沿用旧批次号或重发合入。

### 2026-12-31 · 第 02 批联合重试授权

> 确认授权第 02 批重试上线，后端 6a7984ba 和前端 9109c653 版本不变，数据修订范围、三项上线验收及回滚方案保持不变，继续。

在 quantlab.wang 使用上节两仓新操作号。范围依据[原方案](evidence/production01/approved-plan.md)、[补充两条](evidence/production02/approved-supplement.json)和[本批决定](evidence/production02/retry-decision.json)。[两仓 dev](evidence/production02/post-fetch.log) 拉取前后一致，为原 BE6 和 FE4。原制品、[权限](evidence/production02/post-permission.log)、[生产旧版](evidence/production02/post-observed.txt)和[305 个交易日](evidence/production02/window61-dates.txt)已复核。第 01 批结果保持 failed，未重新合入。

- filter-be-6a7984ba-02 · prod/quantlab.wang/backend · 6a7984bae9a56a0b7970b8e7a9040eac5a837ff4 · group c3026ee47d9de08af1f741c6e638447fae33b8172f67e32c0336e7f74ef80057 · scope c481e1c1857e17f7c9c4c5cdce0fba147c49a7bfaaebecc6a5727dbe495fd7f4 · [执行输入](evidence/production02/BE6-supp-deploy.json)
- filter-web-9109c653-02 · prod/quantlab.wang/web · 9109c653d279317d33b3bbbf22878471ad173993 · group dc8feb026742c9ff023b260e2a5342f032dda27e44aa184b771529518adb15c8 · scope 3665ebf4a3629852b5b5bd784705cb717fd53b9d6a86560abbb9f2027de2a4db · [执行输入](evidence/production02/FE4-supp-deploy.json)

### 2026-12-31 · 第 02 批在停服前中止，原版复验通过

- 03:03:27 三把锁内复核 dev，后端 6a7984ba、前端 9109c653 与批准版本一致。[执行日志](evidence/production02/live.jsonl) 显示两仓原包核验通过，备份旧站 1603 个文件。隔离库已预加载 monitor，03:04:37 行情备份隔离恢复及异盘核验通过。生产未进入停服窗口，业务库未备份，未执行迁移、数据修订、服务或站点切换。三项生产验收均未执行。
- 03:04:40 控制器在 begin 之后误将 prepare-release 作为切换前复查。该检查会拒绝所有未决尝试，包括当前尝试。[后端复现](evidence/production02/BE6-prepare-release-diagnosis.json) 和 [前端复现](evidence/production02/FE4-prepare-release-diagnosis.json) 均返回 pending。未发出 switch。03:04:42 已停止隔离容器并恢复 11 个定时器。原站 [六项服务、进程、磁盘、旧入口、网关和数据库状态](evidence/production02/recovery-readback.txt) 及 [公网复测](evidence/production02/web-recovered.txt) 一致。账户数仍为 10，原停牌修订 5515 未变，未新增指数或计划日历数据。[后端恢复回执](evidence/production02/BE6-recovered-result.json)、[前端恢复回执](evidence/production02/FE4-recovered-result.json) 均保持 failed、recovery pass。两仓复查为 merged / plan。
- 失败现场保留在 VM-0-11-ubuntu。设备 64514 上，/opt/quantlab/backups/filter-6a7984ba-9109c653-02 inode 1311634、/opt/quantlab/.stage-filter-6a7984ba-9109c653-02 inode 146170、/var/www/quantlab/releases/filter-6a7984ba-9109c653-02 inode 2626344。保留异盘副本及已停止的隔离恢复环境。未清理失败现场或写入成功交付。
- [修正后的控制器](evidence/production02/controller-check.py) 在开始前及持锁登记前继续逐仓完整检查。登记后先复查 dev，此时只执行 release status，并逐项验证当前操作号、发布号、成员、授权范围、原意图、基线及制品摘要。在登记失败回执之前用本批真实未决状态 [复验通过](evidence/production02/controller-recheck.txt)。对两仓分别注入 11 种不匹配，全部 [拒绝通过](evidence/production02/controller-negative.txt)。未改 DevFlow 框架。第 02 批[上游日历](evidence/production02/calendar-source.log)与[独立预览](evidence/production02/preview-pre.txt)通过。随后用相同镜像在无网络、无生产卷的临时库恢复本批行情备份，用两项原包命令完成 [数据修订预演](evidence/production02/isolated-rehearsal.log)，两指数各 292 日的价格、摘要、可见性逐条通过，单日停牌改为全天，再次预览无需修订。预演修订号仅存在于临时库，03:07:20 确认诊断容器已移除。

### 第 03 批准备 · 尚未执行

已准备独立脚本和批次号 filter-6a7984ba-9109c653-03，拟用 filter-be-6a7984ba-03 和 filter-web-9109c653-03。按 FLOW.md「结果、恢复与归档」，新尝试需另获用户授权。保留前两批回执，不重复合入。获得授权后复核当前时间与基线、日历及实际窗口、服务和任务、原包及权限，重新生成两仓输入及状态查询文件，按第 03 批新授权范围执行生产检查。若已跨日，先重验受影响的日期边界和日历同步范围。三项上线验收及回切规则保持原方案及补充范围。

### 2026-12-31 · 第 03 批联合重试授权

> 确认授权第 03 批重试上线，后端 6a7984ba 和前端 9109c653 版本不变，数据修订范围、三项上线验收及回滚方案保持不变，继续。

在 quantlab.wang 使用上节两仓新操作号。范围依据[原方案](evidence/production01/approved-plan.md)、[补充两条](evidence/production03/approved-supplement.json)和[本批决定](evidence/production03/retry-decision.json)。[两仓 dev](evidence/production03/post-fetch.log) 拉取前后一致，为原 BE6 和 FE4。原制品、[权限](evidence/production03/post-permission.log)、[生产旧版](evidence/production03/post-observed.txt)和[305 个交易日](evidence/production03/window61-dates.txt)已复核。前两批结果保持 failed，未重新合入。

- filter-be-6a7984ba-03 · prod/quantlab.wang/backend · 6a7984bae9a56a0b7970b8e7a9040eac5a837ff4 · group df7d552da9cdc2775fee424e9afe01d2ea67fb3af649c332fdca7cb863bd1cc2 · scope aff6d5fb9a2d6b4f75c1e428fbc0cf34cf54d58bc1bdf60482640bd3106c32c0 · [执行输入](evidence/production03/BE6-supp-deploy.json)
- filter-web-9109c653-03 · prod/quantlab.wang/web · 9109c653d279317d33b3bbbf22878471ad173993 · group 34f28a91fe6ce12aa8ea568e8667e806a0e38fac0767867b819b8dbf83c0fb49 · scope 218e2e8f6942fb107f71197fdf046665046993f86410597113662f49268881a9 · [执行输入](evidence/production03/FE4-supp-deploy.json)

### 2026-12-31 · 第 03 批失败，旧程序恢复，数据部分生效

- 上海时间 03:15:43 取得三把发布锁，两仓 dev、生产旧程序、切换前状态与原制品分别复核。03:16:52 行情库备份隔离恢复通过。切换前分别复核 [后端登记](evidence/production03/BE6-preswitch-query.json) 和 [前端登记](evidence/production03/FE4-preswitch-query.json)。03:17:04 进入停写，03:18:31 策略、公式、MCP、回测四库全部隔离恢复完成。[第 03 批执行记录](evidence/production03/live.jsonl) 记录了每库摘要、时间与结果。
- 03:18:35 迁移 0007、0008 已在隔离及生产库复核。03:18:48 日历单次与重复同步验证通过。03:18:57 两指数核验通过，容百科技由 5515 发布新修订 31499。原修订可追溯，同批另外 15 行保持原样。随后 remote.py 第 258 行对相邻停牌日的校验中止。未安装新应用、未切换前端、未启用新定时器、未生成三日停牌核验证据。两仓均未交付，不能归档。
- 03:19:06 按授权恢复旧版服务与 11 个定时器，保留扩列和新修订。[主机复读](evidence/production03/recovery-readback.txt) 对照[原站](evidence/production03/post-observed.txt)，六个进程已重启，二进制与原版逐一相符，入口 SHA-256、原站目录身份未变，Nginx、健康、监控与 [公网路由](evidence/production03/web-recovered.txt) 通过。维护前后账户数、账户版本总和、订单、成交、快照、回测数均为 10、24、56、38、10、372。无新建真实账户。后端 [失败及恢复](evidence/production03/BE6-recovered-result.json)、前端 [失败及恢复](evidence/production03/FE4-recovered-result.json) 都为 failed 且 recovery pass。两仓状态已回到 merged / plan。
- 保留 VM-0-11-ubuntu 第 03 批现场。设备 64514。备份 /opt/quantlab/backups/filter-6a7984ba-9109c653-03 inode 1335600，backup-sha.json SHA-256 bf92690f1d3eb1be4257b77662d2520ce3a5c6b7a72c2f9c75934630b872d9dc。另有数据盘副本、已停止的演练容器、/opt/quantlab/.stage-filter-6a7984ba-9109c653-03 inode 146172 和未生效的 /var/www/quantlab/releases/filter-6a7984ba-9109c653-03 inode 2628027。未覆盖生产库，未删除失败现场。

#### 三项上线验收的实际进度

| 条件 | 已验证 | 尚缺 |
|---|---|---|
| 跨年日历 | 2026-12-31 至 2027-12-31 共 366 日、244 个开市日，重复同步保持版本。[原包同源隔离预览](evidence/production03/preview-live.txt) 使用生产同步返回的交易日，首收盘 12 月 31 日 15:00、次开盘 1 月 4 日 09:30 | 每日 06:20 任务未启用，需验证下一次触发 |
| 指数报价 | 上证指数与沪深 300 各 292 条含 2025-09-25，收盘价、摘要、日末可见性逐条一致。305 个日期均有报价，原回测 242 日的 61 期窗口和模拟盘前 60 日齐全。缺首个报价的负例仍报 REFERENCE_WARMUP_GAP | 应用未切换，未做新版线上用户路径验收 |
| 单日停牌 | 688005.SH 在 2026-01-16 的投影和修订 31499 为全天。1 月 13 日收盘 37.35，19 日有成交且收盘 33.18 | 14、15、16 日均缺核验证据，250 根有效 K 线场景未通过 |

#### 03:23 诊断及第 04 批建议，未执行

[只读复核](evidence/production03/halt-readback.txt) 和 [分类追踪](evidence/production03/halt-trace.txt) 确认 1 月 15 日同一源修订 5514 同时有 R、S，通用校验器按歧义返回 CONFLICT。此前的写入预演覆盖了修订命令，未覆盖这一相邻日校验。第 03 批原方案只允许写入 16 日的证据。1 月 15 日的 [公司公告 2026-004](https://paper.cnstock.com/html/2026-01/15/content_2170059.htm) 和 [公司公告 2026-005](https://star.sse.com.cn/disclosure/listedinfo/announcement/c/new/2026-01-16/688005_20260116_ZIG4.pdf) 证实 14 至 16 日连续停牌。三天均无本地成交，独立行情显示均未交易、收盘延续 37.35。

[日历核查](evidence/production03/calendar-history-check.txt) 通过。2025-12-11 至 2026-12-25 涵盖 253 个开市日及 250 根日线，三个缺口均没有 HALT_MATCH。早先仅按停牌投影计数会误判。原测试样本预置了 14、15 日核验证据。[本次隔离对照](evidence/production03/coverage-rehearsal.log) 采用 BE6 原代码、生产日期、同样的双事件分布及合成价格。仅加入 16 日仍缺两天，再加入 14 日还缺 15 日，三日齐全后 ready=true，撤销目标修订后又拒绝通过。最初仅导入开市日的对照样本缺少日历证明，补全闭市日后重跑。未将演练记作生产验收。

[候选证据预览](evidence/production03/evidence-preview.log) 使用只读事务，按 5513、5514、31499 验证三日来源。建议在原目标上追加 14、15 日两条衍生证据，15 日保留原始两事件、冲突结论和两份公告依据，只对这一次已核实的连续停牌作明确处理，不改原始行情和通用规则。尚未取得新增范围和新批次授权。按 FLOW.md 重新规划，不能复用旧尝试。新批需重读包含兼容迁移、31499、指数和日历的实际基线，备份已有修订及受影响对象，按既有版本校验并跳过已完成写入，不能原样重跑第 03 批。只在授权后追加所需证据并验证覆盖、估值、不可成交及复牌。仍须执行新版程序和页面切换、日历定时器、worker 恢复与外部验证。原包、失败处置和验收标准保持不变。

### 2026-12-31 · 第 04 批联合重试授权

> 第 03 批已回滚到旧版程序。实测只补 1 月 16 日仍会缺 14、15 日两条停牌证据，公司公告和行情确认三天均未交易。是否授权第 04 批在 quantlab.wang 使用原前后端版本，追加生成容百科技 2026 年 1 月 14、15 日两条停牌核验证据，与原定 16 日一并验收？15 日保留停复牌两条原始记录并附公告依据，已提交日历、指数和停牌修订不重复写。项目 FLOW.md 要求失败重试新授权，新增两天也超出原单日范围。

> 授权第 04 批，按上述范围补齐三日证据并上线，沿用原验收及回滚方案

在 quantlab.wang 使用 filter-be-6a7984ba-04 和 filter-web-9109c653-04，备份和发布批次 filter-6a7984ba-9109c653-04。仅补充 AC-10 的三日衍生证据，保留 15 日源事件、冲突和公告，不变更业务规则、前后端、契约或历史源修订。原计划的程序、worker 和定时器切换及失败处置保持不变。新基线含第 03 批保留数据，复核后跳过已有写入。备份新增覆盖 5513、5514、31499、日历、收盘版本及审计。范围依据[原方案](evidence/production01/approved-plan.md)、[补充两条](evidence/production04/approved-supplement.json)和[本批决定](evidence/production04/retry-decision.json)。[两仓 dev](evidence/production04/post-fetch.log) 拉取前后一致，为原 BE6 和 FE4。原制品、[权限](evidence/production04/post-permission.log)、[生产旧版](evidence/production04/post-observed.txt)和[305 个交易日](evidence/production04/window61-dates.txt)已复核。前三批结果保持 failed，未重新合入。

- filter-be-6a7984ba-04 · prod/quantlab.wang/backend · 6a7984bae9a56a0b7970b8e7a9040eac5a837ff4 · group 48b16f29581a250543d63154851ae8990794020999e43a3b447dad5a1cee3d4b · scope 08dcd45780b827b36232146b3a2af5380a2dbf2bc96420084b824315281569ac · [执行输入](evidence/production03/BE6-supp-deploy.json)
- filter-web-9109c653-04 · prod/quantlab.wang/web · 9109c653d279317d33b3bbbf22878471ad173993 · group a921b13e5293c57db74243ce9f1d41cb423b2bd03ff0fac0c46bc798dbb43d46 · scope c8178bb20e9d3d901fd5b0bfd45b3c485257390396b38da0d7365da719d5033b · [执行输入](evidence/production03/FE4-supp-deploy.json)

### 2026-12-31 · 第 04 批交付结果

后端 6a7984ba 和前端 9109c653 已上线 quantlab.wang，filter-be-6a7984ba-04 与 filter-web-9109c653-04 的结果均为 success。已核验日历和跨年预览、指数 61 期窗口与容百科技三日证据及 250 根有效日线。生产未新建跟踪账户。详见 [发布记录](release.md)、[生产回执](evidence/production04/deployed.json)、[清理结果](evidence/production04/cleanup.log)与[两仓远端验证](evidence/production04/post-publish-fetch.log)。实际归档提交另行核验。
