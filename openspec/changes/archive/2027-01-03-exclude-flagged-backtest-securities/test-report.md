# 回测异常证券排除 · 整版测试 01

## 环境与版本

2027-01-03，本次 9 项任务的验收场景通过，尚待用户验收。生产未加列、未导入名单、未切换服务。按 [PRD](prd.md) 和 [TD](design.md) 验证两个模式、三个入口、冻结样本、维护命令和原始数据边界。Go 1.25.0 darwin/arm64，独立 PostgreSQL 16.16 数据库。Linux amd64 维护命令在临时容器中复测。

## AC、场景、命令、预期、实测、结论与证据

| 规格与预期 | 结果 | 证据 |
| --- | --- | --- |
| AC-7.1 初始化与复跑、名单冲突、人工解除与同步 | 通过。迁移可重复。错所 600145 触发整批回滚，标记和批次均为零。修正后标记 260 只，解除 000792 后重跑仍 259 只，重新标记恢复 260。目录同步保留人工值 | [成品演练](evidence/test-01/migration.log)、TestImport、TestManual |
| AC-7.2 全市场与历史成员、指定池部分命中、全部命中、读取失败、双模式余股检查 | 通过。命中项不进入行情扫描。空池明确拒绝，读失败暂不可用。混合池只查余股，普通创建和带引用创建均生效 | TestFlagPool、TestFlagEmpty、TestFlagOrdinaryCreate、TestDirectFrozenFilter、历史复核 |
| AC-03 仅剔除股缺限价、保留股缺限价、严格或空样本、提交和执行一致 | 通过。研究模式只剔除日线缺口股，余股不明仍报 OPENING_EVIDENCE_MISSING。PRICE_GAP 和 NO_COMPLETE_SAMPLE 保持原义。快照拒绝被改写的样本 | TestFlagCoverage、TestEffectiveLimits、TestPreparedRejectsChangedSelection、TestFlagRestore |
| AC-2.2 提交 | 通过。原选择、两类剔除和实际样本分别披露。严格与研究均验证集合，重叠或漏项不可确认 | TestFlagDisclosure、TestExclusionPartition、TestStrictExclusionPartition、TestJobExclusionDetail |
| AC-7.3 入口一致、预检后调整、存量与重试 | 通过。相关增删导致 PREVIEW_CHANGED 且无任务。无关变化允许创建。实时列不可读时原任务仍可重试。旧报告不增加虚构记录，非本人无法读取详情 | TestFlagSubmit、TestFlagReport、TestOriginalVersionRetry、TestReportOpeningScope、TestJobExclusionDetail |
| AC-7.3 历史窗口复核 | 通过。四个研究窗口有效池开盘未知均为零，严格模式仍按日线拒绝 | [只读测量、耗时与边界](coding.md)、TestWindowEvidence |

| 区间 | 研究候选 | 名单排除 | 日线排除 | 有效池 | 开盘未知证券日 | 严格日线缺口 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 2021–2022 | 5200 | 172 | 0 | 5028 | 0 | 820 |
| 2023–2024 | 5550 | 241 | 0 | 5309 | 0 | 97 |
| 2025 | 5569 | 241 | 1 | 5327 | 0 | 31 |
| 2026 自然年 | 5588 | 241 | 401 | 4946 | 0 | 1691 |

历史复核来自开发阶段同一代码树的隔离只读模拟，以固定 260 只清单在内存分池，线上目录 260 个身份均匹配。数据库实际列和命令另在隔离库验证。严格模式使用在市默认池，四窗各排除 241 只，剩余 5,347 只，出现 PRICE_GAP 时提前停止，未计算开盘证据。2026 自然年供对照。

## 整版清单与验证

- [唯一成员与清单](releases/5a767c108cd04d34c4efbdc8dfd54d1a6e91879299e7311a919bc344424f2e82/d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba/manifest.json) 为 exclude-flagged-backtest-securities，标识 `d96e6ec3e3e3e80af2d666d5430eeb8a6459a7d810fcf23c623c144db00637ba`。目标 prod/quantlab.wang/backend，手动发布。实装 8b3308a9941bbb140443e82dfcf1cf44cab67c4e，修订 research-8b3308a9-0102-01。至远端 dev 93349de76a73c919148d665c92d80ecc8868bb41 只有 OpenSpec 归档，应用树等价。[首查](evidence/test-01/observed.txt)与[复查](evidence/test-01/final-observed.txt)一致。
- 开发来源 e3d184457713d8b8aeee075b3767bbb93c7c8a9a，仅此一项。无待发关联、跨项依赖和冲突。候选 `70e8455775c44e334682fab01f9fc004ba4e51de`，树 d4495e1cd0a51b87c637d9165d9e4cc61176d5fe，与来源一致。发布时先迁移及核准标记，再协调回测、MCP、网关和行情服务版本。未执行合入。
- [测试导出](evidence/test-01/test-result.json) bfbfb840a8df476080545f00e5bd68f3，位于 `/Users/agoxq/.devflow/test-runs/exclusions-009d-0103-01-test`。运行 `go test -count=1 -p 1 -json ./app/backtest/... ./app/market/... ./app/mcp/interfaces/transport ./app/gateway/interfaces/handler`，同范围 go vet 通过。常规库使用 QL_TEST_PG，汇总另用 QL_RESEARCH_TEST_DSN。
- 专项均为 go test -count=1 -json。QL41_PG 和 FORWARD_TEST_DSN 下跑 internal/svc 的 TestFlag 和 TestDirectFrozenFilter。COVERAGE_SCAN_TEST_DSN 下串行跑 frozen 和 market/infrastructure/postgres。REPLAY_TEST_DSN 独立库分别跑 TestVerifiedHistorySQL、TestSupplement。另用 -race 跑初始化、解除、预检共享、提交复核与 MCP 集合检查，15 个测试及子测试通过。
- [逐项日志索引](evidence/test-01/tests.log) 列出 38 个有测试结果的包及专项合并后去重的 1050 个通过项，包含子测试，顶层 579 个。测试目录保留 results、direct、race、proofs、history、supplement 的 JSONL 原始日志。两次导出[依赖锁](evidence/test-01/test.lock)一致。
- [构建导出](evidence/test-01/build-result.json) fd618acb0e4648fd89a847a7133a0c58，位于 `/Users/agoxq/.devflow/test-runs/exclusions-009d-0103-01-build`。运行 `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o artifacts/ ./app/backtest ./app/mcp ./app/gateway ./app/market ./app/market/cmd/backtest-exclusions ./app/backtest/cmd/exclusion-audit`，加入 0002 增量 SQL，生成 quantlab-exclusions-70e84557.tar.gz。包 SHA-256 为 `a6e3c666ee4d616d0055d6ac2f1ddd79b715eff66ae45dd0d02a863dee0e1aca`。[七个文件摘要](evidence/test-01/files.sha256) 均核对通过。

## 遗留风险及复验

- [未运行清单](evidence/test-01/tests.log) 中 SKIP only 的 271 个环境专项含转发、外部行情样本、采集、市场宽度等，未作为通过证据。本次未实际发布、扣费、提交生产策略或测试收益。
- 全时段排除改变截面。2025 年名单命中 241 只，其中北交所 236 只。原数据缺口仍在，解除前须核实该证券的历史报价。正式切换前备份、校验清单和进行中的任务，发布后验证同一组窗口、两个模式和权限。出现冲突停止切换，按维护说明逐行恢复。
