# 生产应用等价基线

2026-12-31 实测见 observed1.txt。服务分批交付，无全站单个 Git 指针。按七项进程和磁盘摘要、回执与已交付来源树核对。

- Gateway、Formula、Community 和第 02 批回执匹配归档 2026-12-30-fix-core-web-workflows 的 d6fe46c7。行情匹配 41287977，回测及 MCP 匹配 3172430f。strategy 匹配 align-forward-backtest-execution/release.md 的原应用。3172430 到 d6fe46c7 在 app/strategy、app/mcp、app/backtest 无差异。
- git diff d6fe46c7 c7dd3e31 在 app、api、cmd、pkg、go.mod、go.sum 无差异。仅新增 openspec 和 deploy/production/market-space/core。后者与已交付的 1afd8656 完全相同，见归档 2026-12-30-move-market-core-tables/release.md。故用 c7dd3e31 表示实测组件合成的等价代码基线，不表示每个进程都由该提交构建。两个旧候选未合入，复用差异由本次提交承担，未复用其审批。
- 前端 current 和源站、站外入口校验与已交付 246c9551 相符。远端多一笔 d7c0a1dd，个人公式同版回归。两仓针对相同功能分别冻结，交付时后端先行，前端随后。手动生产交付。未执行合入或部署。

## 最终候选基线更新

- observed11、12 核对个人公式第 02 批交付后，前端 current 已指向 personal-formulas-d7c0a1dd-02，1603 个文件，站外及源站入口一致。归档 2026-12-31-unify-personal-formulas/evidence/production02/deployed.json 和同批记录供追溯。因此 d7c0a1dd 已属生产，FE4 不再包含个人公式待发项。
- observed13 记录后端远端 dev 前进到 77d7635f，observed14 冻结前复读相同。git diff --quiet c7dd3e31 77d7635f -- . ':(exclude)openspec' 退出 0，207 个变动文件全部属于归档资料。服务及制品未变，沿用上面的组件核对方法，用 77d7635f 表示生产等价代码。BE6 的主干到候选差异摘要与来源一致。两目标各自的 out-status.json 均无未决操作。此前基线、试合和测试记录只供追溯。
