# 本轮执行记录 · 运行 5 和 6

2026-12-30 · 上海时间 · [实测报告](../../../test-report.md) · [导出与基线](artifacts.txt) · [分文件摘要](web.sha256) · [附加脚本摘要](fixtures.sha256) · [独立试合](../joint/summary.md)

从主仓保留版本启动器导出已复核前端提交，测试和构建目录初始无差异。下列命令从各自导出根执行，每组独立启动。运行 5 的本地服务监听 5317，运行 6 的构建预览监听 5318。命令中路径和端口是此次取值。复测须使用新导出与脚本副本。临时脚本目录内的截图与结果每次重新生成。未用生产会话或线上写接口。

```sh
set -o pipefail
set -u
export ROOT=/private/tmp/ql-fb-retest-nhCYZZtv/final FE=/private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-test5 BUILD=/private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-build6 FX=/private/tmp/ql-fb-retest-nhCYZZtv/final/fixtures
unset QUICK SIDEBAR_ORIGIN SIDEBAR_LIVE QUANTLAB_BROWSER_URL TEST_URL TRAINING_URL VITE_MARKET_BREADTH
export NO_COLOR=1 GOPROXY=off GIN_MODE=release
# 单独的开发和静态服务终端
# 在 FE 执行 node_modules/.bin/vite --host 127.0.0.1 --port 5317 --strictPort
# 在 BUILD 执行 node_modules/.bin/vite preview --host 127.0.0.1 --port 5318 --strictPort
```

## 实际命令

### [static](./static.log) · 测试目录 · 退出 0

```sh
set -e
npm ci --offline --no-fund --no-audit
npm run lint
node_modules/.bin/tsc --noEmit --pretty false
node_modules/.bin/vite build
npm run test:formula
node --test scripts/*.test.mjs
```

### [build](./build.log) · 构建目录 · 退出 0

```sh
set -ex
npm ci --offline --no-fund --no-audit
npm run build
COPYFILE_DISABLE=1 tar -czf quantlab-fe-246c9551.tar.gz -C dist .
shasum -a 256 quantlab-fe-246c9551.tar.gz
```

### [web](./web.log) · 测试目录 · 退出 0

```sh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5318 node --test --test-concurrency=1 scripts/{loading,formula-library-state,not-found,training-records,research-language,metric-display,strategy-entry,strategy-version,formula-profile,diagnostics,workbench}.browser.mjs
```

### [cross](./cross.log) · 测试目录 · 退出 0

```sh
TEST_URL=http://127.0.0.1:5318 node scripts/unified.browser.mjs
```

### [g1](./g1.log) · 测试目录 · 退出 0

```sh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5318 node "$FX/metrics.mjs"
```

### [g5](./g5.log) · 测试目录 · 退出 0

```sh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5318 node "$FX/versions-b.mjs"
```

### [g6](./g6.log) · 测试目录 · 退出 0

```sh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5318 node "$FX/focus.mjs"
```

### [g2](./g2.log) · 测试目录 · 退出 0

```sh
export TRAINING_URL=http://127.0.0.1:5317
set -ex
node scripts/training-workspace.browser.cjs --feedback
node -r "$FX/g2/capture.cjs" scripts/training-workspace.browser.cjs
node -r "$FX/g2/capture.cjs" scripts/training-workspace.browser.cjs --desktop
node scripts/training-quote.browser.cjs
node scripts/training-panes.browser.cjs
```

### [g2flows](./g2flows.log) · 测试目录 · 退出 0

```sh
TRAINING_URL=http://127.0.0.1:5317 node "$FX/g2/flows3.cjs"
```

### [g3](./g3.log) · 测试目录 · 退出 0

```sh
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5317
set -ex
node --test --test-concurrency=1 scripts/formula-library-state.browser.mjs scripts/training-records.browser.mjs 
node --test --test-concurrency=1 "$FX"/g3/extra-{formula-final,training-final,auth,sources}.mjs
```

### [g4](./g4.log) · 测试目录 · 退出 0

```sh
export QUANTLAB_BROWSER_URL=http://127.0.0.1:5317
set -ex
node --test scripts/backtest-labels.test.mjs
node scripts/research-language.browser.mjs
node "$FX/g4/branches.mjs"
node "$FX/g4/formula.mjs"
node "$FX/g4/profile.mjs"
```

### [sunit](./sunit.log) · 测试目录 · 退出 0

```sh
node --test scripts/stock-*.test.mjs scripts/screen-navigation.test.mjs scripts/query-display.test.mjs scripts/screen-session.test.mjs
```

### [legacy](./legacy.log) · 测试目录 · 退出 0

```sh
QUANTLAB_BROWSER_URL=http://127.0.0.1:5318 node --input-type=module < "$FX/legacy-refresh.mjs"
```

### [panels](./panels.log) · 测试目录 · 退出 0

```sh
node --input-type=module < "$FX/panels.mjs"
```

### [stocks](./stocks.log) · 测试目录 · 退出 0

```sh
SIDEBAR_LIVE=http://127.0.0.1:63829 node --test --test-concurrency=2 scripts/{stock-navigation,stock-sidebar,stock-data}.browser.mjs
```

### [adjacent](./adjacent.log) · 测试目录 · 退出 0

```sh
node --test --test-concurrency=2 scripts/{market-overview-date,screen-return,fund-rankings}.browser.mjs
```

### [breadth](./breadth.log) · 测试目录 · 退出 0

```sh
set -ex
VITE_MARKET_BREADTH=true node --test scripts/breadth.browser.mjs
VITE_MARKET_BREADTH=false node --test --test-name-pattern='disabled flag' scripts/breadth.browser.mjs
```

### [tabs](./tabs.log) · 构建目录 · 退出 0

```sh
OLD_DIST=/private/tmp/ql-acceptance-1230/QuantLab-FE-fix-core-web-workflows-926455abf8-build4/dist node --input-type=module < "$FX/tabs.mjs"
```

### [panels-dist](./panels-dist.log) · 测试目录 · 退出 0

```sh
node --input-type=module < "$FX/panels-dist.mjs"
```

## 数据库联调

本机 Docker 查询镜像遇到 I/O 错误，未改动共享服务。从本机 npm 缓存按 SHA-512 检查并提取 @embedded-postgres/darwin-arm64 16.16.0-beta.19。离线打包命令未命中缓存，改用本地实际 tar 文件。首次初始化遇沙箱共享内存限制，在私有目录独立初始化成功。仅以专用 Unix 套接字监听，拒绝 TCP 访问。未使用原容器或业务表。未把环境错误记为产品测试失败。

```sh
set -eo pipefail
mkdir /private/tmp/ql-fb-retest-nhCYZZtv/current-server
git archive d6fe46c78845f964f252b2305978d3b06daacee7 | tar -xf - -C /private/tmp/ql-fb-retest-nhCYZZtv/current-server
cp /private/tmp/ql-fb-retest-nhCYZZtv/fixtures/stock/live5266.py /private/tmp/ql-fb-retest-nhCYZZtv/current-server/
cd /private/tmp/ql-fb-retest-nhCYZZtv/current-server
export SIDEBAR_TEST_DSN="host=/private/tmp/ql-fb-retest-nhCYZZtv port=58571 user=postgres dbname=postgres sslmode=disable"
GIN_MODE=release GOPROXY=off python3 live5266.py
```

上述 Git 导出在主仓执行，[联调脚本](../first/live5266.py)通过 Go overlay 启动 Market 和 Gateway。该后端版本与旧 Market 来源 `41287977` 在 app/market 下无差异。测试调用本机网关，以 TEMP TABLE 提供 5,266 行。实际网关端口来自本次运行的 http 文件，详见 [Market](market-5266.log)、[Gateway](gateway-5266.log)。服务收到本批 stop 文件后正常退出。原始四副图诊断和转绿证据参见[修复记录](../../../coding.md)。
