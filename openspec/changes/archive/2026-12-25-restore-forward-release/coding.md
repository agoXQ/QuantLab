## 实现版本与范围
QuantLab-FE 6342eac，基线 5df1e93，任务与场景见 tasks.md。Node 24.11.1、Playwright 1.61.0、Chromium。未纳入编译缓存。
## 任务、AC、测试路径与 Red / Green / Refactor 证据
1.1 AC-3 node --test scripts/forward-config.test.mjs 初次 3 失败，undefined 与 true 不同，false 和空值未拒绝。提交生产环境值与 configResolved 断言后 3 通过，含开发模式。
1.2 AC-2、AC-3 在隔离副本删除 arena 路由，原 npm run build 错误退出 0。将 preview 和浏览器夹具接入 build 后，同一损坏 dist 公开赛内容断言超时，正常成品 4 组通过。核对 sync-web.sh 和 deploy-production.sh 均 set -e 在上传前构建。
1.3 AC-1 至 AC-3 原 verify-web.sh 接受全 200 空站，empty 200 wrongly accepted，原流程无历史缺行检查。扩展匿名访问、只读 SQL 和比较。空站在登录跳转断言被拒，正常站通过。只读生产基线重复输入通过。历史异常及模拟回切通过。
重构回归 npm run build 4/4，node --test scripts/forward-*.test.mjs 9/9，git diff --check 通过。日志在 /private/tmp/ql-forward-fix-1225 的 red1、red2、neg、reg、regbuild。
