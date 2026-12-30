# 策略运行起点与模拟盘整版集成测试

**2026-12-31 · Test 待验收**　P0、P1 的 10 项 AC 共 20 个场景在隔离环境通过。另有一项可选的成交分页性能断言失败，已在原主干复现。未合入、未发布，未调整线上账户或行情。

## 环境与版本

使用 retained-v2 独立试合与双导出。Go 1.25.0、PostgreSQL 16 Alpine、Node 26.9.0、Chromium。以 [测试前预期](evidence/test/expectations.md) 和 [PRD](prd.md) 为准。逐组命令、端口、回退和修复记录见 [复验说明](evidence/test/commands.md)。原始 Go JSON 日志保留在本机 `/Users/agoxq/.devflow/test-runs/filter-1231-01`，以下文件名均相对 [证据目录](evidence/test/)。

- 后端通过 1020 个按包名和顶层用例去重的测试，含另跑的 TestVerifiedHistorySQL、TestSupplement、TestForwardHistoryMarketScale。主回归、分库集成与带标签回归详见 [结果清单](evidence/test/results.tsv)。go vet 与四组竞态回归通过。154 个条件用例未运行，含依赖外部样本和专项环境的测试，见 [未运行清单](evidence/test/not-run.tsv)，不计通过。
- 前端 lint 通过，单元等检查 122 项，浏览器场景 56 项，兼容 3 项、旧数据升级 8 项、构建目录检查 5 项通过。测试与构建的 dist 目录一致。另用前端静态预览对接本地真实服务和数据库验证开户、查询、停止、退市提示与 MCP 保存恢复。日志 FE4-fe-unit2、FE4-combined、FE4-BE6-compatibility、FE4-BE6-upgrade、FE4-fe-build 及 linked6-{forward,delist,mcp}。
- 对照规则用临时输入和合成行情复验，未将用户策略原文写入报告。指数引用只对实际有报价的所需日期开放，其余暂缓函数维持原状。P2 不在范围内。

## AC、场景、命令、预期、实测、结论与证据

按复验说明的 Go 主回归、数据库补测、浏览器和跨仓命令执行。可在 results.tsv 按下表的测试名定位，独立日志另列。

| AC | 操作和预期 | 实测与证据 | 结论 |
|---|---|---|---|
| 01 | 起日前已满足条件，改起点并重复预览，首次收盘独立计算 | 连续七期为 1001001，换起点首日重新触发，预览不推进，最早下一开盘成交。TestRunFilterSignals、TestForwardReservation、TestForwardOpen | 通过 |
| 02 | 对照 N=1、2、0，挂单未成交及非法周期 | 连续真值分别为 1010101、1001001、1000000，未成交不重置，负数和小数拒绝。TestRunFilterSignals、TestRunFilterPlan | 通过 |
| 03 | 移除 MA250 窗口内外历史及指数报价，另测 EMA | 当日加前 249 个有效样本即可，窗口外缺失无影响。缺少必需指数时明示指数和日期，独立 EMA 仍需初始化。TestFilterWindow、TestSharedBatchFaults、TestResearchRun、TestForwardDependencyWindow | 通过 |
| 04 | 对调 REF 与 FILTER，穿插休市和停复牌 | 内层 REF 可读预热，外层首日无旧过滤结果。停牌不推进，复牌两根依次 0、1。TestFilterResultWindows、TestFilterHaltAndResume | 通过 |
| 05 | 分块、重启、并发重试、重复读取和证券隔离 | 缺数不提交，补齐后连续有效周期第 4 日再触发，无重复订单。TestForwardFilterResume、TestParallelFilter、BE6-race.log | 通过 |
| 06 | 两端同起点、行情、持仓及费率对照七日 | 五组逐日信号、仓位、订单、成交和资产一致。纯量价及指数、跨股、排名组合各为 1001001。原 T02 版本 92、宽度分仓版本 130 及组合各为 1000000，均 2 笔订单、2 笔成交。BE6-parity.log | 通过 |
| 07 | 对照旧报告、预览、读者版本及网页、批量、MCP 新运行 | 旧状态受保护，新运行起点一致，重试复用原请求。TestFrozenFilterFormats、TestDirectFrozenFilter、TestResearchRun、FE4-combined.log | 通过 |
| 08 | 注入跨年连续日历、缺日与修订 | 已知休市顺延，缺日及过期预览阻止错误排期，可补齐重试。TestPlanningCalendar、TestForwardCalendarTail、TestCalendarCorrectionBeforeProcessing | 通过 |
| 09 | 分页后删除、越权、过期及错误输入 | 拒绝误建，保留有效输入，可恢复重试。TestForwardReasons、TestForwardPicker、FE4-combined.log、linked6-forward.log | 通过 |
| 10 | 对照 688005.SH 在 2026-01-16 修订前后及 250 日窗口 | 隔离批次只修目标记录，旧修订可查。全天停牌按前收 37.35 估值，不成交，不消耗冷却，窗口恢复。TestForwardCalendarAndCorrection、TestCorrectedHalt、TestForwardLongWindowStartsHalted | 通过 |

**容量复验**　独立 1 GiB 容器下 5,577 只证券，单日计算 57.89 ms，250 日窗口计算 2.245 秒，测试共 17.58 秒，低于 150 秒预算。峰值 204,001,280 字节，检查点 1,015,089 字节，含准备和清理记录 386 条 SQL，无 OOM。见 [负载日志](evidence/test/scale7-clean.log) 和 [预览耗时](evidence/test/preview-timing.txt)。

## 遗留风险及复验

1. **额外性能项失败**　TestEvidencePlans/trades#01 在 10 万条成交、已有索引时仍为计算持仓周期盈亏扫描大量历史。分页结果及水位对照通过，执行计划未达到有界扫描要求。订单两个分支及无索引成交分支通过。[主干](evidence/test/plan-baseline.log) 与 [候选](evidence/test/probe7native.log) 同样失败。本次未改成交查询。按已确认 AC 将此项单列为既有风险，建议另行优化并复测深分页，未将该性能断言计为通过。
2. 首轮缺指数版本的批量错误、当日可见证券名称已修复。更新了过期 MCP 断言及订单对照夹具，保留独立 EMA 拒绝和性能断言。失败原件与复验对应关系见 commands.md 和 [Coding 记录](coding.md)。
3. 跨年日历和停牌修订均在隔离数据演练。生产前需复核 2027 日历连续覆盖、实际指数日期及容百科技旧批次，按授权执行单日修订后核验新版 HALT_MATCH 和 250 日窗口。尚未在生产执行这些操作，不保证任意账户的真实所需日期均有报价。

## 整版清单与验证（retained-v2 生产交付）

两个目标均指向 refs/heads/dev，手动交付，成员均仅 scope-filter-to-strategy-run。个人公式已经独立交付，后端最新归档未改应用，见 [生产映射](evidence/test/baseline.md)。无其他待发项、撤销或新增跨需求依赖。后端应先于前端，需保留旧快照及可选字段兼容性。下列 P 为实测生产映射，M 为远端主干，H 为冻结候选，R 为整版清单。历史候选不在此次验收范围。

### 后端 · prod/quantlab.wang/backend

- P 和 M 均为 `77d7635f15d1ee962df9e768b8c164eab1ca201c`，生产修订 `core-web-d6fe46c-926455a-02@fb1122e841af6df2`
- 开发提交 `4f543cfdb8f92f1e7234a512513b2e0620948dba`
- H `6a7984bae9a56a0b7970b8e7a9040eac5a837ff4`
- R `fb2ef52a89e23ebee03aca78a3a9e5d903c97c38eac42de0a52303591367e0fe`
- 树 `41299372cde417b8fc473d6f4eb4a2cb7c9a95cd`，差异 SHA-256 `4dfe02f79c8b9a55bf78ee22a2df7040066a5b07a5c4aef4f2d09d6e232c73b0`
- test `0dadce30871c47f5a7cb27f6ae0f7247`，目录 `/Users/agoxq/.devflow/test-runs/filter-1231-01/BE6-test`
- build `943db5d93bbb41f8b14c4cad2247d64f`，目录 `/Users/agoxq/.devflow/test-runs/filter-1231-01/BE6-build`
- 构建目录内 `filter-backend-linux-amd64.tgz`，SHA-256 `0303640eb4dacf63a0d8371055a8bc28d72f0344e6a1a5c6405d00fb3ddae85b`
- [清单](evidence/test/BE6-out-freeze.json) · [依赖锁摘要](evidence/test/BE6-locks.txt) · [验证输入](evidence/test/BE6-verification.json) · [验收范围](evidence/test/BE6-acceptance-scope.json)

### 前端 · prod/quantlab.wang/web

- P 和 M 均为 `d7c0a1dd87a2839f6e50d3b40f1e49118a73f267`，生产修订 `personal-formulas-d7c0a1dd-02@64514-2621441`
- 开发提交 `a77caa3823f82d4b04243a685df9a0417029ee82`
- H `9109c653d279317d33b3bbbf22878471ad173993`
- R `11187ecb74dc2977991ffcce97b2b8fe8d9006dfccfd80e3c89ac0c8a01f2635`
- 树 `4afde3a5a016af33af41ef75f0bebfb1c71be6d5`，差异 SHA-256 `7c824e5e2ef936e17772b635453a942ce10a8bc9c5a79933e342b489ddbb62c3`
- test `d6c7c30b64f64a95bcc1c9fdfb9951ca`，目录 `/Users/agoxq/.devflow/test-runs/filter-1231-01/FE4-test`
- build `26fe50a3646f468089024ab3254c8048`，目录 `/Users/agoxq/.devflow/test-runs/filter-1231-01/FE4-build`
- 构建目录内 `filter-web.tgz`，SHA-256 `97fa9f41134d5de60f5d35b9e86187c545b265a90bf56561b92cec61800a0d21`
- [清单](evidence/test/FE4-out-freeze.json) · [依赖锁摘要](evidence/test/FE4-locks.txt) · [验证输入](evidence/test/FE4-verification.json) · [验收范围](evidence/test/FE4-acceptance-scope.json)

整版验收仅适用于以上两个候选及本报告。合入及生产执行需另行核对权限和授权。
