# 研究模式首批交付

## 版本与目标环境

唯一成员 fix-mcp-market-preflight。目标 prod/quantlab.wang/backend，QuantLab refs/heads/dev，manual。仅更新 backtest 和独立的 mcp，不改前端、数据库结构、线上配置、采集或严格模式。源工作树 5a7964b5，整版候选 `8b3308a9941bbb140443e82dfcf1cf44cab67c4e`，清单 `cb8fdd79e326312b35d4a5b0dba8a6c2bed8d9de778c5153db0d3695c4cb6bcf`。验收包 research-preflight.tar.gz 的 SHA-256 为 `aa6da014317a63d932f8cdad689a3a883de97270072efabc310ac70916c59cfd`。

## 发布步骤及回滚条件

1. 按当前主干 bb72bc373e5373f03914de6b0c1aff9e78650219 条件快进。生产实装 715083bed3a89bfcd1b4749dfe269f10043966bf，修订 tracking-715083be-0101-02，应用版本与该主干相同。核对上次回执和正在运行的二进制。实际分支落点必须与验收候选相同。
2. 按已有独立 Go 服务原子切换方式，通过内存接收同一验收包，核验包和内容。在服务器安装、发布和公式锁内重新核对版本、授权、队列、租约、预检、定时任务、服务和环境。备份旧程序及权限到 /opt/quantlab/backups/research-8b3308a9-0102-01，在服务器核对恢复文件摘要。保留原配置和单元，不迁移、复制或恢复业务库。没有在途工作时短暂停止 MCP，排空并重启 backtest，再启动 MCP。期间相关接口可能短暂不可用。
3. 验证进程、端口、网关、面板、授权发现、未授权拒绝、跟踪调度、日志和模式证据。关键项失败停止扩大范围。仅在本次切换且尚未产生新格式预检或任务、没有新在途写入时，锁内可从已核验旧程序恢复服务并复测。已有新任务或状态未知时保持兼容读取，停止新提交并核查。禁止回滚数据库或重置账号数据。

## 授权记录

2027-01-02 用户「确认验收通过，进入 Deploy 阶段，先把研究模式的改动上线，严格模式保持不变。」对应本版和上述指定目标。见[整版报告](test-report.md)和[验收检查](evidence/deploy-01/approved.json)。仅按该版和范围执行。

## 执行结果与冒烟验证

准备阶段 [基线](evidence/deploy-01/sync.log)、[实装](evidence/deploy-01/preflight.log)及[队列](evidence/deploy-01/services.log)查验通过。dev 允许写入、无自动工作流。首次预演的本地参数拼接错误，未写远端，[纠正后预演](evidence/deploy-01/push-check.log)通过。

## 整版交付记录（retained-v2 生产交付）

计划合入 merge-research-8b3308a9-0102-01，生产尝试 research-8b3308a9-0102-01，两次分别记录，以下按实测补充。

首次实际推送也在本地解析参数失败，已[证明远端未变](evidence/deploy-01/unchanged.log)并[核销](evidence/deploy-01/unused-result.json)。merge-research-8b3308a9-0102-01-b 快进成功，实际落点与验收完全一致，见[回读](evidence/deploy-01/merge-readback.log)和[合入结果](evidence/deploy-01/merged.out)。生产基线维持原状。

### 生产执行

北京时间 2027-01-02 01:42:58 完成，退出码 0。只执行一次研究模式生产尝试 research-8b3308a9-0102-01。[锁内授权](evidence/deploy-01/locked-check.json)和[操作登记](evidence/deploy-01/prod-begin.json)对应本页清单。用[本机驱动](evidence/deploy-01/driver.py)和[服务端切换程序](evidence/deploy-01/host.py)完成，详见[切换日志](evidence/deploy-01/switch.log)，时间为 UTC。

- 旧程序备份目录 /opt/quantlab/backups/research-8b3308a9-0102-01，已复核两份文件可读、权限及摘要。没有迁移或业务库备份，未回切。新进程 backtest、mcp 摘要分别为 f55eb84df0f9f1a9ba76e6001f37d6e63872f86f329ddc254e331abe267d82c9、ad4114b38ad82fda283994bfb974ddc6a7126f0891e03dfd5632e71933ed0b48。回执 receipt.json 摘要 dc5193b218a2e6882ea77916ba01dce0f41778af4e1d5976468a880d823b2c60。
- [额度核查](evidence/deploy-01/held-status.log)发现 6 条旧 held 记录，均超过一天，已派发且回测 FAILED，[结算决定](evidence/deploy-01/settlements.log)均为 pending。既有结算轮询可恢复。本次未改结算代码或调整额度。切换时要求全部历史保留都满足上述条件、没有新占用、活动任务、待派发记录或可用预检。前后均为 6 条旧保留。
- [独立复核](evidence/deploy-01/after.log)确认两进程与验收程序一致、端口就绪、自动重启数 0，启动日志无错误，网关、Nginx、面板、调度和保留服务通过。15 个定时器。配置、单元和 Web 链接未变。[公网](evidence/deploy-01/external.log)健康与 MCP 资源发现通过，未授权返回 401。
- 由 test 导出构建[只读探针](evidence/deploy-01/smoke.go.txt)，[执行环境](evidence/deploy-01/probe.sh)无网络，服务器本地行情库只读、可重复读。抽取 2026-12-16 一只当天有交易的北交所股票，同一事务运行两次 Prepare。[切换前](evidence/deploy-01/modes-before.log)及[切换后](evidence/deploy-01/modes-after.log)均为研究 v4 限价核实 1、严格 v0 未核实 1，无日线缺口。均已回滚并清理探针。该项为同版代码的独立检查，没有通过用户账号提交生产回测。旧快照、提交和报告见[整版测试](test-report.md)，原策略全流程见[隔离复验](evidence/ac06-server.md)。
- [回执登记](evidence/deploy-01/delivered.out)成功。[远端复核](evidence/deploy-01/after-fetch.log)确认 dev 已包含生产版本。仅余归档，计划从该提交单独纳入本项归档和正式规格，严格校验后条件快进并核对祖先关系。保留工作树、分支和验收包。
