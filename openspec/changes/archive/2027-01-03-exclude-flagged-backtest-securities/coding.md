## 实现版本与范围

2027-01-03，QuantLab 第 1 代，基线 93349de76a73c919148d665c92d80ecc8868bb41，分支 codex/exclude-flagged-backtest-securities-1。按 TD v1 做 9 项改动。规格主仓的受管脚本与独立启动器均对绑定目录检查 coding 通过。基线自带脚本直接执行会提示 Invalid version history，按 FLOW.md 使用有效版本 6aff86d2 的启动器，未更改框架或迁移。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

用独立 PostgreSQL 16 容器，QL_TEST_PG 仅指向该库。下表测试均使用 go test -count=1。仅列出真实行为差异。首次 gRPC 直调缺入站鉴权、测试辅助客户端重置签名密钥等夹具问题已修复，不计入 Red。

| 任务与规格 | 测试位置与 Red | 实现与 Green |
| --- | --- | --- |
| 1.1 AC-7.1 | app/market/cmd/backtest-exclusions TestImport 期望 1 个非空默认 false 的标记列，实际 0 | 增量迁移和开发自举，校验清单、身份、条件写入与事务登记。空库、篡改、错所、并发重复初始化和名单外原有标记测试通过 |
| 1.2 AC-7.1 | TestManual 无维护动作，无法建立可解除的初始标记 | 增加 release、mark 和[维护说明](../../../app/market/cmd/backtest-exclusions/README.md)。错误市场、旧值不符、解除后初始化和 Upsert、重新标记均通过 |
| 2.1 AC-7.2、AC-2.2 | app/backtest/internal/server TestFlagPool 严格模式返回 PRICE_GAP，internal/svc TestDirectFrozenFilter 同样被拦 | 历史成员确定后在行情事务批查，普通直接创建与快照创建均过滤。两模式、普通创建 TestFlagOrdinaryCreate 及引用公式快照用例通过 |
| 2.2 AC-7.2 | TestFlagEmpty 收到 PRICE_GAP，发生两次扫描，删列后仍允许预检 | 全部命中提前拒绝、读失败不可用，同批其他池仍独立，扫描降为一次 |
| 2.3 AC-7.2、AC-03 | TestFlagCoverage 日线缺口误含 000792 | 仅行情池进入原覆盖检查。名单和日线分离，PRICE_GAP、允许提交、OPENING_EVIDENCE_MISSING 和 NO_COMPLETE_SAMPLE 均符合预期 |
| 3.1 AC-7.3、AC-2.2 | TestFlagDisclosure 缺明细，MCP TestExclusionPartition 拒绝合法三组划分，internal/logic TestJobExclusionDetail 未返回明细 | 预检摘要、MCP 集合校验、任务详情只读字段。原有鉴权后投影，只在详情附加。单项、批量、严格及研究、重叠拒绝、跨用户不可读通过 |
| 3.2 AC-7.3、AC-03 | TestFlagSubmit 修改 000001 或 000792 后命令仍 committed | 还原原始候选并在提交快照重查。相关修改拒绝且未建任务，无关修改提交成功。新输入证明绑定名单，TestFlagRestore 验证篡改与重叠拒绝 |
| 3.3 AC-7.3、AC-03 | TestFlagReport 已冻结任务无排除记录 | 任务、报告及重试使用冻结明细。TestFlagSubmit 在接收后移除实时列再重试，仍取原样本。旧快照和旧报告兼容性由 TestOriginalVersionRetry、TestReportOpeningScope、TestWithdrawnPreview 复核 |
| 3.4 AC-7.3 | app/backtest/cmd/exclusion-audit TestWindowEvidence 初始无法对账三组数量 | 增加只读对照工具，覆盖缺证明、样本不守恒及真实冲突未归零。四窗口实测见下表 |

### 复核方法与限制

- 在临时库将 0002_backtest_exclusion.sql 连续应用两次，载入 260 个真实身份及 1 个对照代码。依次运行 backtest-exclusions init、release 000792.SZ、init、mark 000792.SZ，初次 changed=260，再次报告 currently released: 000792。扩为 5,561 行后，EXPLAIN ANALYZE 两股和 5,500 股各一次集合查询，索引扫描耗时 0.023 ms 和 4.873 ms，后者含候选生成。不是线上延迟承诺。
- 生产目录只读按代码、交易所、市场和资产类型求交，260 条均匹配。未执行生产迁移或初始化。只读隔离进程使用冻结历史和退市文件、未复权默认池、60 日预热、价格及成交量，内存应用同一清单并调用 PreviewInView。每窗独立可重复读事务。严格模式原本使用当前上市池，研究模式按原规则重建历史成员。只验证行情证据，不代表完整策略运行或实盘结果。
- 研究模式模拟程序 SHA-256 为 090ce7420937004cd14a642c98698cfea29f7acc463c5f780b35e2b56061adea。初次严格复核在首窗报 missing opening proof (PRICE_GAP)，检查 coverage.go 确认宽池严格日线失败时按设计不加载限价。修正诊断工具显式报告未执行后单跑严格，程序 SHA-256 为 8457dd9750f4c464bc60daa246d54899791d53ef4dc82e3c74ca149ffe3740cc。两次均已清理临时进程文件。

| 窗口 | 研究候选 | 名单 | 行情池 | 日线剔除 | 有效池 | 已核实证券日 | 未核实 | 研究耗时 | 严格日线缺口 | 严格耗时 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 2021–2022 | 5200 | 172 | 5028 | 0 | 5028 | 2208314 | 0 | 48.00 s | 820 | 21.55 s |
| 2023–2024 | 5550 | 241 | 5309 | 0 | 5309 | 2450119 | 0 | 39.95 s | 97 | 28.66 s |
| 2025 | 5569 | 241 | 5328 | 1 | 5327 | 1255768 | 0 | 31.13 s | 31 | 21.38 s |
| 2026 自然年 | 5588 | 241 | 5347 | 401 | 4946 | 1180498 | 0 | 27.58 s | 1691 | 17.90 s |

研究模式新增排除摘要为 1,839 或 2,460 字节。严格四窗均为 5,588 减去 241 得 5,347，因 PRICE_GAP 提前拒绝，开盘证据未执行。排除造成样本偏差，不能将未知数归零解释为原始数据补齐。

## 开发来源与冲突处理

主目录未提交业务修改未带入。共享超时回归曾让第二个同池项重新查询，已在同一读视图和同组内共享命中与失败结果。旧预览测试夹具增加默认 false 的标记列。多包并行测试曾争用同一临时库的 market_ingest schema，改为串行，不改断言。系统 protoc 缺少动态库，使用现有独立 protoc 33.2 和 protoc-gen-go v1.36.11 生成同版本投影。

开发提交 e3d184457713d8b8aeee075b3767bbb93c7c8a9a，candidate inspect 与完整二进制差异 SHA-256 均为 7e85de6226397c3e627af366bd4b799cb79f7e049875150fe663a423e9566edf，唯一提交，35 文件，工作树干净。

- go test -count=1 -p 1 ./app/backtest/... ./app/market/... ./app/mcp/interfaces/transport ./app/gateway/interfaces/handler，38 个包通过。未启用的其他专项环境测试不计入实际验证。
- QL41_PG、FORWARD_TEST_DSN 指向隔离库，go test ./app/backtest/internal/svc -count=1 -run 'TestFlag|TestDirectFrozenFilter' 通过。QL_RESEARCH_TEST_DSN 单独新建隔离库，TestResearchSummaries 通过。
- 保留无名单旧报告原提示后，go test -count=1 -v ./app/backtest/internal/server ./app/backtest/internal/logic ./app/mcp/interfaces/transport 通过。go vet ./app/backtest/... ./app/market/... ./app/mcp/interfaces/transport ./app/gateway/interfaces/handler 和 git diff --cached --check 通过。
