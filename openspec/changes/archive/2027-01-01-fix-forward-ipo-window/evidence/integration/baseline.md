# 试合前实测

见 observed1.txt。生产后端按服务独立替换。Market、Gateway 与 dev 的 openspec/changes/archive/2026-12-31-align-stock-directory/evidence/gen3-release/deployed.json 在 c436ac7a 第 01 批记录一致。Backtest、Strategy、Formula 与 2026-12-31-scope-filter-to-strategy-run/evidence/production04/post-check.txt 一致，MCP 磁盘亦一致。Community 与该次 observed14.txt 一致。6a7984ba 与本轮主干的 app/backtest 树均为 3d9a5f00f38f957866b16b00ee38fb7afcd6c5c9。
从 c436ac7a 到实测 dev f9259212356fda297275a5130b7f457748ba07a5 只有 2582ccb1、f9259212 两笔文档提交，215 个路径全部在 openspec，git diff --quiet c436ac7a origin/dev -- . ':(exclude)openspec' 通过。按上次发布的生产等价映射方法，以 f9259212356fda297275a5130b7f457748ba07a5 表示生产应用基线，实际部署回执仍为 stock-directory-c436ac7a-6be5dbe3-01。两笔已交付需求的归档未改应用行为，不是待发功能。
目标沿用上次后端手动发布目标。无前端变更、合入触发部署或新增同版依赖。未进行合入或生产操作。
