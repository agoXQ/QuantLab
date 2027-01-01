## 实现版本与范围

2027-01-01 · PRD v5 与 TD v1。只在两棵持久开发树按确认基线工作。PostgreSQL 16 独立容器 ql-boards-g1 绑定本机回环，community_test 每测隔离 schema，boards_test 专用空库模拟证券与前一日记录。测试只写合成数据。Node 26、Go 1.25、Playwright Chromium。系统 protoc 缺旧版 abseil，采用本机独立 libprotoc 33.2 和现有 Go 插件重新生成。无新增应用依赖。

## 任务、AC、测试路径与 Red / Green / Refactor 证据

[原始后端失败](evidence/coding/qlb-red2) 来自 `go test ./app/gateway/interfaces/handler ./app/market/internal/server ./app/training/infrastructure/formula -run TestBoard -count=1`。初次夹具显式插 ID 后序列未推进，修正后重跑才记录。前端先将 Vite 显式绑定 127.0.0.1，再执行 `node scripts/boards.browser.mjs`，同一页面独立收集[缺失行为](evidence/coding/qlb-fe-red)。协议生成错误、连接错误及类型错误都不计作 Red。

|任务|AC-1 子项|失败行为|实现与重构后回归|
|---|---|---|---|
|1.1|2、8|非法板块 404，预期 400|服务端范围与微秒游标。TestBoardHTTP/feed、TestBoardRepositories 两种仓储验证 20+21、越权游标、同时间、删锚点及不可见数据。|
|1.2|1|详情缺署名|去重 RPC 和公开投影。TestBoardNames、TestCommunityCommentsIncludeOnlyPublicAuthorFields 验证改名、同名、缺账号和隐私。|
|1.3|5|重复均线标签仍 201|单条 JSONB、类型校验及投影。TestBoardHTTP/tags、tag_roundtrip 和 TestBoardRepositories 验证旧表两次迁移、第四项、重复、非公式及多行理由。|
|1.4|3、4、8、9|匿名删帖 404，预期 401|事务内父帖锁、撤下与本人核对，移除分离计数写法。TestBoardShared、raceDelete 检查竞态、重复、评论、分享及他人权限。|
|1.5|6、12|行情服务没有两个每日 RPC|主键沿用股票、上海日与用户，数据库二次判日。TestBoardDailyRPC、TestBoardShared 覆盖前日、空集、当日反选并发、分股及舍入。|
|1.6|5、6、9、11、12|批读返回 404|逐帖核原日和作者，按池批查，只出比例。TestBoardLegacyPrediction、TestBoardShared 检查闰日、前导零、跨日、删除不掉票。|
|1.7|5、7|未登录读来源返回 404|公开批读、原文及版本校验。TestBoardSources、TestBoardVerifyExecution 复验摘要尾行、公开转私有、表达式及代理请求体。|
|1.8|7|两口径均丢失且错误回执仍成功|沿训练链传递并核对回执，缺筛选器停止。TestBoardProfile、训练包回归。|
|2.1|1、2、3、8|无板块链接|地址、缓存和本人范围分开，浏览器检查板块、退出本人及换号。|
|2.2|1、4、5、10|署名及主题未显示，预测复述|紧凑模板、发布初值、主题、讨论返回。浏览器量得上下 6px，第四帖标题底部约 665px。|
|2.3|8、9|无我的发布|确认、锁定和结果核对。取消零写入，丢响应仅一次删除和一次核对。|
|2.4|6、12|未投不见比例|共享查询和写锁。双卡同步、无票数、截止自动关票。|
|2.5|6、11|无看 K 线|复用日线与绘图。浏览器检查原日请求、前一日收盘数据、投票后同一 canvas 与 Esc。|
|2.6|5、7|无选股入口|分离社区、策略、个人来源。boards.tools.mjs 比对两种口径、换行、版本、无自动执行与 409。|
|3.1|2、4、6、7、9、10、11、12|夹具两卡未显示四个百分比|三账号、两日数据，真实网关、社区和市场 RPC 与浏览器联合回放，投后重载一致。公式与训练另用契约夹具，不把夹具当生产服务。|

### 回归记录

- [六服务](evidence/coding/qlb-all) `go test -count=1 ./app/{gateway,community,user,formula,market,training}/...`，36 个有测试的包通过。补充来源校验、收口计数写入后再跑专项及静态检查。环境变量 COMMUNITY_TEST_DSN 与 BOARDS_TEST_DSN 指向以上两个测试库。
- [竞态](evidence/coding/qlb-race) `go test -count=1 -race ./app/community/tests ./app/gateway/interfaces/handler ./app/user/internal/server ./app/market/internal/server ./app/training/infrastructure/formula -run 'TestBoard|TestCommunityComments'`，五包通过。go vet 同六服务无输出。
- [跨仓](evidence/coding/qlb-web) `go test ./app/gateway/interfaces/handler -count=1 -run 'Test(Board|Community)' -v`。COMMUNITY_TEST_FE 与 BOARDS_TEST_FE 均指向前端，COMMUNITY_BASE_URL 指向独立 Vite。已有 community-reactions.browser.mjs 同时通过。
- [页面](evidence/coding/qlb-chart)、[公式](evidence/coding/qlb-tools)、[首屏](evidence/coding/desktop.png)、[构建](evidence/coding/qlb-build)。执行 node scripts/boards.browser.mjs、node scripts/boards.tools.mjs、npm run build、tsc -b 与变更文件 eslint。构建自带 5 项回归通过。页面修订后单独复查图表和窄屏。

## 开发来源与冲突处理

两仓分支均为 codex/add-community-boards-1，均为第 1 代。详见 review.md 复核行和 evidence/coding 下两份 candidate inspect 结果，含完整提交及差异。未提交 tsconfig.tsbuildinfo 或共享目录编辑。后端主干新增用户重置 RPC，整合目录需保留两组方法并重生成绑定。整合结果另记 test-report.md。


### 2.2 复验修复

首轮前端 73695d43 在 360px 模拟数据下[复现](evidence/test/f-tags-red.log)详情仅有「公式」而缺失三个主题。959bd13 按原序展示主题，允许窄屏换行，满三项显示取消后更换的提示。用 node scripts/boards.tags.mjs 验证[详情与发布](evidence/coding/f-tags.log)，再执行 [boards.browser.mjs](evidence/coding/f-tags-regression.log)、三个改动文件的 ESLint 与 tsc --noEmit --project tsconfig.json，均通过。修订只涉及前端，[来源复核](evidence/coding/f2-candidate.json)。旧候选保留作失败证据。
