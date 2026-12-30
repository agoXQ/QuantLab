# 发布准备复核记录

2026-12-30，上海时间。仅在本机读取和验证生产制品。主站只读查询，未申请生产锁。

- [基线](baseline.txt)中各远端 URL 下的数字是对应仓库工作区状态行数。主仓仅用于规格，未纳入任何主目录工作副本改动。两个仓库均执行 `git fetch origin refs/heads/dev:refs/remotes/origin/dev`、新旧远端祖先校验和本仓有效版本的 check-baseline.sh。主仓使用已复核的 origin/dev 做规格基线自检，前端验证 H 包含 dev。GitHub 只读查询 dev 分支保护和当前权限。
- [目标状态与准入](prepare.json)含准确命令和结果。验收沿用 Test 阶段的 verification.json。再次比对主干、生产修订、入口、全站静态摘要和回执，均与原验收输入一致。
- [源站只读核对](host.txt)及 [live.sha256](live.sha256) 来自已校验主机密钥的固定目标。按文件相对路径以 LC_ALL=C 排序，逐文件 SHA-256，清单使用两个空格分隔及 LF 行尾，再计算清单 SHA-256。前版 118 个原包文件与现网一致，历史分包另计。备份选用 /opt/quantlab/backups，与前次发布保持一致。
- [复建日志](preflight.log)来自隔离目录 `/private/tmp/ql-formula-release.RqP5iMmu/preflight`，设备号与 inode 见日志第二行。前端整合工作树内执行如下命令，临时副本仅作可复现性对照。

```sh
set -eo pipefail
test "$(git rev-parse HEAD)" = d7c0a1dd87a2839f6e50d3b40f1e49118a73f267
bash -n deploy/sync-web.sh
bash -n deploy/verify-web.sh
git diff --check HEAD^1 HEAD
git diff --no-ext-diff --no-textconv --binary --full-index HEAD^1 HEAD | shasum -a 256
mkdir /private/tmp/ql-formula-release.RqP5iMmu/preflight
git archive HEAD | tar -xf - -C /private/tmp/ql-formula-release.RqP5iMmu/preflight
cd /private/tmp/ql-formula-release.RqP5iMmu/preflight
stat -f '%N %d/%i' .
node -v && npm -v
shasum -a 256 package-lock.json
npm ci --offline --no-fund --no-audit
npm run lint
npm run test:formula
npm run build
diff -qr dist /private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01/dist
echo 'dist byte comparison OK'
shasum -a 256 /private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01/quantlab-fe-d7c0a1dd.tar.gz
```

- [原包检查](package.txt)。从本目录执行 `python3 check-package.py /private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-build6/quantlab-fe-246c9551.tar.gz /private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01/quantlab-fe-d7c0a1dd.tar.gz 新建空目录`。仅接受固定摘要的两个原包，检查文件路径、类型、入口引用和同源 API，定向筛查本机开发地址及常见密钥特征。用实际线上清单计算上线与回切预期清单，保留上一代附带的历史分包。两组文件重名且内容不同的仅有 index.html。该检查不等同于全面安全审计。
- [本机切换与回切](rehearsal.txt)使用 `/private/tmp/ql-formula-release.RqP5iMmu` 下解包的 old 和 new，目录身份见 package.txt。原命令为 `cd /private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-test01 && node /Users/agoxq/Documents/Project/QuantLab/openspec/changes/unify-personal-formulas/evidence/release/rehearse.mjs /private/tmp/ql-formula-release.RqP5iMmu`。脚本在隔离浏览器拦截全部请求，使用合成身份、同名云端、本机共享及暂存记录。切换原包入口，按缺少的静态资源从另一版读取，不接触现网用户。实测旧页在切换后可打开旧选股分包，新页在回切后可打开新选股分包。四次进入个人库无公式存储写入。此次未在真实服务器演练 Nginx 切链、备份还原或执行端互斥。
- 上述临时副本及原制品在准备阶段保留。生产操作前重新核对文件存在性、摘要和授权，不使用本地重建替换验收包。
