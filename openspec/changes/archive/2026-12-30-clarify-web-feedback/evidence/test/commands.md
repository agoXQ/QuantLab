# 验收命令和原始输出

2026-12-30 · [正式报告](../../test-report.md) · [场景与预期](expectations.md) · [绑定及独立导出记录](../../isolation.json)

以下为本轮实际执行的本地命令。生产环境未参与。两个导出目录与制品保留供追溯。后续正式重验需要新的运行目录，不能将本次证据目录直接用作新的输出目录。外置用例保存在本索引所在目录，复制到新的独立位置后按实际路径调整变量。

## 取源与构建

[独立导出命令、返回值和文件复核](artifacts.txt)。两次导出均从原绑定工作树以主仓兼容启动器执行，采用该需求原有的 retained-v1 规则。

```sh
export ROOT=/private/tmp/ql-acceptance-feedback-1230
export FE=/private/tmp/ql-acceptance-feedback-1230/QuantLab-FE-clarify-web-feedback-a5b3acb09c-test1
export BUILD=/private/tmp/ql-acceptance-feedback-1230/QuantLab-FE-clarify-web-feedback-a5b3acb09c-build2
export G3="$ROOT/g3" G4="$ROOT/g4"
cd "$BUILD"
shasum -a 256 package-lock.json && npm ci --offline --no-fund --no-audit && npm run build && COPYFILE_DISABLE=1 tar -czf quantlab-fe-a5b3acb0.tar.gz -C dist . && shasum -a 256 quantlab-fe-a5b3acb0.tar.gz
node_modules/.bin/vite preview --host 127.0.0.1 --port 5318 --strictPort
```

## 测试目录

测试目录的 Vite 构建专用于依赖静态页的回归，制品取自运行 2。以下服务在独立终端运行。

```sh
cd "$FE"
npm ci --offline --no-fund --no-audit
npm run lint && node_modules/.bin/tsc --noEmit && node_modules/.bin/vite build && node --test scripts/*.test.mjs
node_modules/.bin/vite --host 127.0.0.1 --port 5317 --strictPort
```

## 浏览器验收

下列命令从测试目录执行。开发预览用于图表和可控的额外分支，运行 2 的构建预览用于含分包拦截的回归及指标、版本、404 补测。诊断脚本另启本机临时 Vite。所有业务操作均使用本机夹具。

```sh
cd "$FE"
QUANTLAB_BROWSER_URL=http://127.0.0.1:5318 node --test --test-concurrency=1 scripts/{loading,formula-library-state,not-found,training-records,research-language,metric-display,strategy-entry,strategy-version,formula-profile,diagnostics,workbench}.browser.mjs
TEST_URL=http://127.0.0.1:5318 node scripts/unified.browser.mjs
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5318
node "$ROOT/metrics.mjs"
node "$ROOT/versions-b.mjs"
node "$ROOT/focus.mjs"

export TRAINING_URL=http://127.0.0.1:5317
node scripts/training-workspace.browser.cjs --feedback
node -r "$ROOT/g2/capture.cjs" scripts/training-workspace.browser.cjs
node -r "$ROOT/g2/capture.cjs" scripts/training-workspace.browser.cjs --desktop
node scripts/training-quote.browser.cjs
node scripts/training-panes.browser.cjs
node "$ROOT/g2/flows3.cjs"

export QUANTLAB_BROWSER_URL=http://127.0.0.1:5317
node --test --test-concurrency=1 scripts/formula-library-state.browser.mjs scripts/training-records.browser.mjs
node --test --test-concurrency=1 "$G3"/extra-formula-final.mjs
node --test --test-concurrency=1 "$G3"/extra-training-final.mjs
node --test --test-concurrency=1 "$G3"/extra-auth.mjs
node --test --test-concurrency=1 "$G3"/extra-sources.mjs
node --test scripts/backtest-labels.test.mjs
node scripts/research-language.browser.mjs
node "$G4/branches.mjs"
node "$G4/formula.mjs"
node "$G4/profile.mjs"
```

## 对照记录

- [静态检查与 Node](static-node.log)、[构建](build.log)、[浏览器](browser.log)、[导航](cross-page.log)、[指标](metrics.log)、[版本](versions.log)、[焦点](focus.log)均保留命令和退出结果。
- [训练工作区](g2/README.md)列出 5 条原有命令及补测的检查方法。其截图重定向只影响输出路径。图表尺寸检查在浏览器侧临时暴露图表实例，未写回导出文件。
- 列表检查分别见[原有用例](g3/g3-included.log)、[公式来源](g3/formula-02.log)、[训练条件](g3/training-03.log)、[身份切换](g3/auth-01.log)、[失败来源与弹窗](g3/sources-01.log)。补测入口依次对应 extra-formula-final、extra-training-final、extra-auth、extra-sources。
- [回测与解释](g4/evidence.md)保留状态、操作、数量、语义、公式及口径切换断言。
- 首轮与诊断脚本也保留在同目录。日志清理了终端颜色和行尾空白。各次误判和复测结果参见[报告](../../test-report.md)。
