# 设置与后台验收报告

独立导出测试 1、构建 2。两次后端树 034ee120749e819b03f217fe8668c74a401fec35，前端树 7b3f9ade45aa610b3a9f166a31d5ca7c0830b161。Go 1.25、Node 24、npm 11、Chromium、PostgreSQL 16。输出 /private/tmp/ql-split-mcp-settings-cb25427-3f8b9b6，四组命令退出均为 0。
- AC-6.1 通过。匿名 401、停用 403、伪造查询目标无效，控制面拒绝覆盖主体。真实隔离账本验证默认、个人暂停、跨客户端计量。模拟 20/5/15，低余额、用尽、失败不显示虚假余额和手动刷新。
- AC-6.2 通过。旧链接落在个人设置的 MCP 页签，授权加载重试、撤权、记录搜索及个人资料入口保留。跨服务 Chromium 另在同一候选工作树通过。
- AC-6.3 通过。浏览器验证管理员经独立首页进入工具页，普通用户直达两个地址均被拒绝。原管理 API 负例通过。移动布局、编译、lint、8 项浏览器测试和 Go vet 均通过。
- 未使用生产账号登录或写入。生产将验证页面、分包、匿名拒绝和相关服务。

## QuantLab cb25427dad119fe34f129df2f98cbb56ddf779c4

go.sum a4a05f77d4f65d917b8f7bc4c426392f9c6b74a3048982dce7ddd875add72c44

```sh
GIN_MODE=release go test ./app/user/... ./app/mcp/... ./app/gateway/... && go vet -tags integration ./app/mcp/... ./app/user/internal/server ./app/gateway/interfaces/handler && GIN_MODE=release sh app/mcp/test-postgres.sh
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 COPYFILE_DISABLE=1; mkdir bin;for svc in gateway mcp; do go build -trimpath -o bin/$svc ./app/$svc || exit 1;done;tar czf settings-cb25427.tgz -C bin .
```

settings-cb25427.tgz 8cc001b18f15f129de661c9c3d478539c96e0cee2abff3e3d90ddbb183a6a525

## QuantLab-FE 3f8b9b6c4ab80f411025f54e04367c1f58bdfb78

package-lock.json 173bcd11e021d50047453bcd367aaa139318c7e7010df8119b99bb2a1066f1f6

```sh
npm ci --offline --no-audit --no-fund && bash -n deploy/sync-web.sh && bash -n deploy/verify-web.sh && npm run lint && npm run test:formula && node --test scripts/mcp.test.mjs && PLAYWRIGHT_MODULE="$HOME/.npm/_npx/e41f203b7505f1fb/node_modules/playwright/index.mjs" node --test scripts/mcp.browser.mjs
npm ci --offline --no-audit --no-fund && npm run lint && VITE_MARKET_BREADTH=true npm run build && test -s dist/index.html && (cd dist && find . -type f | LC_ALL=C sort | while read -r f; do shasum -a 256 "$f"; done) >WEB.sha256 && COPYFILE_DISABLE=1 tar czf web-3f8b9b6.tgz -C dist .
```

web-3f8b9b6.tgz d0e4eb14fa48f22fe49f2bf261a62c5e091d539c9b3fce6ee20e49d8822de8fb
