# 额度管理独立验证

独立测试 1、构建 2，树分别 5bba1edfd286c4d0e4dfdb704132f338b7bf592b、5075fbd83a7be1969789a435df172cd78ab9b7e8。Go 1.25、Node 24、npm 11、PostgreSQL 16 临时实例、Chromium，输出 /private/tmp/manage-mcp-account-quotas-1b85da5-99e7a08。四组退出码 0。

- AC-5.1 通过。匿名 401、伪造头无效、越权和停用阻断，非管理员看不到入口。
- AC-5.2 通过。测试库临时账号支持完整邮箱大小写及首尾空白，不接受通配查找。绑定变更 409。浏览器以模拟 API 验证大整数目标和恢复默认。回归原有日额度。
- AC-5.3 通过。并发同版本提交只有一个成功。审计异常回滚，确认前无写入。移动宽度 360px 未溢出。浏览器共 8 项通过，lint、tsc、正式打包及 Go vet 通过。
- 限制：未登录真实管理账号，未修改生产用户额度。上线后只核对服务、页面、读权限与拒绝边界。

## QuantLab 1b85da503fed05b439d25919607c6453b04a3438

go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44

```sh
GIN_MODE=release go test ./app/user/... ./app/mcp/... ./app/gateway/... && go vet -tags integration ./app/mcp/... ./app/user/internal/server ./app/gateway/interfaces/handler && GIN_MODE=release sh app/mcp/test-postgres.sh
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 COPYFILE_DISABLE=1; mkdir bin;for svc in user gateway mcp; do go build -trimpath -o bin/$svc ./app/$svc || exit 1;done;sed -n '/^CREATE TABLE IF NOT EXISTS mcp.quota_audit/,$p' app/mcp/infrastructure/oauth/schema.sql >bin/audit.sql;test -s bin/audit.sql && tar czf quota-1b85da5.tgz -C bin .
```

quota-1b85da5.tgz 8cb11f4a685b89e20e20ebe6580b398caf194410277acfd6f8bee9582c2faff8

## QuantLab-FE 99e7a083bf18cf4f2f910c137dad9a6d70c0da20

package-lock.json 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6

```sh
npm ci --offline --no-audit --no-fund && bash -n deploy/sync-web.sh && bash -n deploy/verify-web.sh && npm run lint && npm run test:formula && node --test scripts/mcp.test.mjs && PLAYWRIGHT_MODULE="$HOME/.npm/_npx/e41f203b7505f1fb/node_modules/playwright/index.mjs" node --test scripts/mcp.browser.mjs
npm ci --offline --no-audit --no-fund && npm run lint && VITE_MARKET_BREADTH=true npm run build && test -s dist/index.html && (cd dist && find . -type f | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) >WEB.sha256 && COPYFILE_DISABLE=1 tar czf web-99e7a08.tgz -C dist .
```

web-99e7a08.tgz eb0599165a7431c4d4d25398c3a2503444cf1041da21cb6717e4c2c3c700c426
