---
name: deploy
description: 在 QuantLab 后端准备或执行已授权的生产交付，区分 Go 服务、行情专项和前后端联合发布，检查数据库、systemd、网关与回滚。纯前端使用 QuantLab-FE 的部署指引。
---

# QuantLab 后端发布

## 确定边界

从仓库根读 AGENTS.md、FLOW.md、deploy/production/README.md 及目标变更的 review.md、test-report.md、gates.json。先运行 python3 scripts/devflow.py inspect --json，确认 deploy 只选中本文件。核对用户验收的提交、工作区差异、目标和授权范围。配置中的默认主机不代表用户授权。

## 发布前同步最新基线（必做）

1. 每次准备发布、重试和生产执行前，在规格主仓和所有涉及的代码仓逐仓核对 origin 与工作区，保留拉取前的 origin/dev 提交号（如有），执行 `git fetch origin refs/heads/dev:refs/remotes/origin/dev`，用 `git rev-parse refs/remotes/origin/dev` 记录最新完整提交号。若有旧值，用 `git merge-base --is-ancestor "$OLD_DEV" origin/dev` 确认旧提交仍在历史中。联合发布包括脚本隐式重建的仓库。远端缺失、拉取失败或历史被改写时停止，禁止沿用缓存或直接在有其他改动的目录中 pull。
2. 发布候选必须包含最新 dev。逐仓用 `git merge-base --is-ancestor origin/dev "$CANDIDATE"` 验证代码候选（CANDIDATE 为已复核的完整提交号）。同时比对目标环境实测版本和已上线但尚未合入 dev 的改动。将远端、生产基线及候选分别记入 release.md。无法映射生产版本或发现候选遗漏已上线内容时停止，禁止覆盖。
3. 若需更新候选，在隔离工作区基于最新 dev 整合已核实的线上差异和本次改动，复核差异，重新测试、构建和验收，按新范围核实生产授权。生产执行前若基线已变化，返回准备阶段。按 FLOW.md 对隔离发布的 prepare-release 和 production 检查均追加 `--observed-base` 及实测生产提交，并在执行端加锁重读或按预期版本条件更新。纯文档交付仍需同步 dev，免生产检查。

### 合入并行改动后再部署

- 每次发布、重试都先执行上述拉取，固定本轮 DEV_SHA。对每个仓在候选导出前、取得联合发布锁后首次写入生产前，均从仓库根目录运行 `sh .devflow/skills/deploy/scripts/check-baseline.sh "$CANDIDATE" "$DEV_SHA"`。使用同一组完整提交号。脚本再次拉取远端，记录新旧值到 release.md。非零一律停止发布。任何仓变化都作废整组旧制品。退出 4 或其他异常先查明远端、历史或网络问题。
- 退出 3 时回到准备阶段，按 FLOW.md 在 review.md 记录迁移决定，执行 `workspace --action replace` 以最新 dev 建立新一代工作树。逐条核实旧基线至旧候选的本任务提交，按顺序用 `git cherry-pick -x` 合入，跳过已验证等价的提交。保留旧树和无关改动，不直接合并其他任务分支。冲突逐项核实两侧语义，生成文件合并源文件后重建。无法判定时暂停。
- 用 `git range-diff`、完整差异和回归测试核对本次功能与并行上线功能。重新复核候选、导出、测试、构建和核实对应验收与授权。重新获取联合锁后再次检查所有仓与生产实测版本，锁持续到切换验证结束。若线上领先 dev，先核实并纳入线上差异，禁止用旧基线覆盖。禁止强推、覆盖工作区或复用旧制品。

## 发布范围与检查

在每个受影响仓分别执行下列检查。ID 是变更名，SPEC_ROOT 是保存该变更的仓库绝对路径，单仓时为本仓。命令中的变量须先赋值。主仓同时执行 openspec validate "$ID" --strict。

```sh
python3 scripts/devflow.py check --root . --change-root "$SPEC_ROOT" --change "$ID" --action prepare-release --json
```

非零退出时停止相应阶段。按实际范围选择路径。

- 仅发布 Go 服务时，先确认指定服务的独立生产发布方式、制品和回滚入口。未找到时提交缺口与方案，不擅自扩大为全量发布。旧 scripts/deploy.sh 可能写入开发配置，禁用于生产。
- 全量发布使用 scripts/deploy-production.sh。该脚本会重建兄弟仓 QuantLab-FE 并切换 Nginx 静态目录，也会重启后端、更新配置和基础设施。核实两仓提交与授权，协同前端执行验证，不再重复执行 sync-web.sh。
- 行情专项先核对 deploy/production/update-market.sh 和 deploy/MARKET_BACKFILL.md。该脚本涉及 market、community、gateway、Web 及定时任务，要求现有生产布局、完整发布目录和已核实的交易日。任务运行中应等待。补历史、切换数据源和启用定时器需明确在范围内。

## 全量发布准备

1. 查看 git status --short 和 git rev-parse HEAD，核实 Go 版本、Node/npm、Python、tar、前端锁文件及目标 Ubuntu x86_64。检查受影响模块的测试结果和接口兼容性。确认 QUANTLAB_FRONTEND_DIR 指向已验收前端，避免覆盖开发中的 node_modules 或构建缓存。
2. 在隔离构建目录中检查 TUSHARE_TOKEN 是否可用，禁止输出值。用私有、唯一的绝对路径设置 QUANTLAB_RELEASE_FILE。按需运行 bash scripts/deploy-production.sh --prepare-only，交叉编译 Linux amd64 服务、行情命令并执行前端 npm ci 和构建。归档内含令牌，核对权限 600，只记录摘要，不上传公共制品库或提交到 Git。
3. 写入主仓变更目录 release.md。列出双仓提交、制品摘要、迁移顺序、停机窗口、数据库备份与恢复验证、旧二进制和配置、systemd 单元及 timer 状态、旧 Web 链接、监控基线和停止条件。新装还需核对默认 Nginx 站点替换风险。确认备份可读，禁止记录凭据。
4. 正式脚本会重新构建，预构建包的哈希不能证明最终上传内容。若授权限定到精确包，必须使用经审核的同包发布路径，无法保证时停止。不得把构建验证写成发布成功。

## 执行和验证

核对两仓 gates.json 中对应仓名的环境、制品及真实生产授权，分别重跑上面的 check，将动作改为 production。检查提交、目标和计划均未变。只有授权覆盖完整脚本行为时，明确设置 QUANTLAB_SERVER、QUANTLAB_SSH_PORT 后执行 bash scripts/deploy-production.sh。不得与行情专项或前端发布并行切换。记录实际制品摘要、时间和退出状态。

在获授权的服务器上核对以下只读检查。安装脚本还会检查核心 RPC 监听端口。检查失败不能因首页可访问而忽略。

```sh
systemctl list-units 'quantlab@*' --no-pager
systemctl list-timers 'quantlab-*' --all --no-pager
nginx -t
curl -fsS http://127.0.0.1:8000/healthz
curl -fsS http://127.0.0.1/healthz
curl -fsS http://127.0.0.1/api/v1/dashboard/metrics | python3 -c 'import json,sys; r=json.load(sys.stdin); assert r["code"] == 0 and "today_backtests" in r["data"]'
```

逐个比对目标服务与发布前清单，查看受影响单元的 journal，核实启动错误、数据库连接和定时任务恢复情况。验证本次改动对应的只读业务场景。联合发布还需前端完成页面与资源检查。

## 失败与交接

任一关键服务、RPC、网关、业务或 Web 检查失败，暂停后续操作并保留脱敏证据。先判断数据库是否兼容旧程序。在授权范围内恢复旧二进制、配置和单元，按依赖顺序启动并复查；如 Web 已切换，协调恢复旧链接。迁移不会自动回滚，涉及数据恢复须核实备份时间点与授权，禁止删除数据卷重试。

记录各仓实际版本、目标、检查结果、异常与恢复状态到 release.md、review.md 和 gates.json。失败保留变更。成功后按下节完成归档和远端验证。

## 归档并发布到 dev（必做）

1. 生产验证通过或纯文档交付验证完成后，逐仓重新拉取 origin/dev。在制作归档提交及每次推送前也按上述方式拉取并检查历史。只纳入本次交付和已核实的依赖，检查提交范围、文件差异及敏感信息。若 dev 已前进，在隔离目录保留双方历史并验证整合结果。冲突、包含无关改动或无法证明已发布功能完整时暂停，禁止覆盖他人提交。
2. 补齐交接记录、实际交付提交和推送计划，逐仓通过 archive 检查。隔离流程按 FLOW.md 追加回执并逐仓执行 `check --action archive --seal`，确认 allSealed 为 true。封存后不改证据。
3. 逐仓将已验证的代码提交发布到远端 dev。PUBLISH_SHA 为已审查的待推完整提交号。先确认它包含交付提交和最新 origin/dev，再执行 `git push origin "${PUBLISH_SHA}:refs/heads/dev"`。若远端已包含目标提交，跳过重复推送。每次都重新 fetch 并用 `git merge-base --is-ancestor "$PUBLISH_SHA" origin/dev` 验证。禁止强推或仅推功能分支。
4. 所有代码仓远端验证通过后，仅在规格主仓执行 `openspec archive "$ID"`，复核正式规格并运行 `openspec validate --all --strict`。从最新 dev 单独提交本次归档目录、对应活动目录的移除和正式规格差异，按上一步推送并验证规格主仓 dev。纯文档变更同样提交并推送交付内容和归档结果。
5. 在交付报告中逐仓列出推送提交和远端核验结果。推送被拒、校验失败或仅部分成功时保留工作区和绑定，注明已上线和待同步的范围，从未完成处恢复，避免重复部署或重复归档。全部验证通过后才按 FLOW.md 释放本变更的隔离占用，保留分支和工作区。
