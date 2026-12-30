# 整版复现与证据索引

2026-12-30，上海时间。参见[独立预期](expectations.md)、[样本生成与 Go 内存服务](method.md)、[实际运行编号和目录](runs.json)。

## 试合和候选

首次状态查询因生产领先主干返回 3。主干同步后首次申请试合时前一变更已归档但占用尚未释放，同样返回 3。未修改前一变更的工作树、分支或指针。释放完成后重新查询，未发现未决操作，重复规划得到相同摘要。各动作使用保留版本启动器 `devflow release --root . --change-root /Users/agoxq/Documents/Project/QuantLab --change unify-personal-formulas --action 动作 --input 对应文件 --json`，在绑定前端工作树执行。

|动作|输入|输出|
|---|---|---|
|status|[同步后事实](status.json)|[无待处理差异](out-status.json)|
|plan|[已复核的源提交](plan.json)|[计划](out-plan.json)|
|stage|[计划和来源](stage.json)，另传 --path|[试合目录和冲突](out-stage.json)|
|freeze|[差异复核](freeze.json)，[再次观测](freeze-observation.txt)|[本地候选和清单](out-freeze.json)|
|export|[测试](test.json)与[构建](build.json)，分别传 --release 和全新 --path|[两次运行](runs.json)|

整合目录 `/Users/agoxq/.devflow/worktrees/4c9897e643832b9363df0eaa/QuantLab-FE-integration-6a05fdb-01`。三个重叠文件中，FormulaScreener.tsx、Trainings.tsx 两个页面相对开发提交的变更与线上相对旧基线的改动，用 git patch-id --stable 复核均为 df5e8deef4b529ca1f417309b1a68296e41db2a1。唯一冲突 FormulaWorkshop.tsx 保留 queryDisplay 的加载、独立重试、晚到响应、权限和空态规则，增加来源组合、无权时隐藏混合视图中的个人暂存与私有云端、保留共享记录、本地独立读取及单条操作。未改两个版本的测试断言。相对主干 10 个路径，完整暂存差异与冻结清单相同。执行 git diff --cached --check、TypeScript 检查、对本次 10 个文件执行 ESLint，并在 5353 开发服务运行 personal-formulas、formula-library-state、training-records 三个浏览器脚本，[37/37 通过](trial.log)。

## 两次导出

前端 Node 26.9.0、npm 11.19.1、Playwright 使用 Chromium。运行前 diff -qr 完全一致，437 个源文件，依赖锁 SHA-256 5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c。

- [测试目录](static.log) `/private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-test01`。运行 `npm ci --offline --no-audit --no-fund`、`npm run lint`、`node_modules/.bin/tsc --noEmit`、`node_modules/.bin/vite build`、`node --test scripts/*.test.mjs`。
- [构建目录](build.log) `/private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01`。同样离线安装后执行 `npm run build`、`COPYFILE_DISABLE=1 tar -czf quantlab-fe-d7c0a1dd.tar.gz -C dist .` 和 `shasum -a 256 quantlab-fe-d7c0a1dd.tar.gz`。两份 dist 和包内普通文件逐一 SHA-256 比对，[结果](artifact.txt)及[静态清单](web.sha256)。编译仅改变构建目录中的 tsconfig.tsbuildinfo。
- 本地服务用 `node_modules/.bin/vite preview --host 127.0.0.1 --port 端口 --strictPort`，开发模式省略 preview。每次将 QUANTLAB_BROWSER_URL 和 TRAINING_URL 指向相应的本机地址。各进程运行后关闭。

|目录与端口|命令与记录|
|---|---|
|构建 5354|[8 项升级](accepted-upgrade.log) · `FIXTURE=/private/tmp/ql-formula-tests.9jXvAIln/eval-fixture SOURCE=/Users/agoxq/.devflow/worktrees/4c9897e643832b9363df0eaa/QuantLab-FE node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/unify-personal-formulas/evidence/test/upgrade.mjs`|
|测试 5355|[48 项](combined.log) · `node --test --test-concurrency=2 scripts/{personal-formulas,formula-library-state,training-records,studio,formula-profile}.browser.mjs`|
|测试 5357|[首次 15/17](cross.log) · `node --test --test-concurrency=2 scripts/strategy-version.browser.mjs scripts/strategy-entry.browser.mjs scripts/training-workspace.browser.cjs scripts/research-language.browser.mjs`|
|测试 5359|[下拉框展开时首次点击超时，原脚本单独重跑通过](picker.log) · `node scripts/strategy-entry.browser.mjs picker`|
|测试 5358 开发模式|[编辑器 9/9 与训练各窗口通过](cross2.log) · `node scripts/research.browser.mjs 3.1 3.2 3.3 3.4 3.5 3.6 3.7 mobile keyboard` 和 `node scripts/training-workspace.browser.cjs`。后者需要开发环境的图表实例，预览环境读取 timeScale 失败，未将该次记为通过|
|现网源码 5346 与测试 5356，均为开发模式|[现网代码](compare-246.log)和[候选](compare-d7.log) · `node scripts/formula-dsl.browser.mjs`、`node scripts/research.browser.mjs performance contrast`、`TEST_URL=$QUANTLAB_BROWSER_URL QUICK=1 node scripts/unified.browser.mjs`。两轮退出值依次为 1、1、0|
|测试 5360|[现有行为独立验证 3/3](compatibility.log) · `node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/unify-personal-formulas/evidence/test/compatibility.mjs`。脚本见 [compatibility.mjs](compatibility.mjs)|

以上仅在本地核对整版 `868f119635fff5305232c5a876d05a14c06f95d829420a37de35358e3fbbf0c6`，未执行主干合入或生产操作。
