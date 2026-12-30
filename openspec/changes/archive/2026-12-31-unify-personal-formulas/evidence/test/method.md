# 独立测试方法

## 试验边界

所有操作使用 Chromium 新上下文。升级数据由旧提交 926455ab 的实际 Zustand 模块在空白同源页写入。保留默认示例，改写其中一条，增加七种规则及一条无口径选股记录，再按旧格式添加一条账号暂存。新页面首次加载前记录两个存储键的原文并拦截写入。正式浏览器测试脚本为 [upgrade.mjs](upgrade.mjs)。

公式服务测试在回环地址运行独立进程。使用 [library.go](library.go) 建立项目自带的 HTTP、公式引擎、内存仓库及合成行情。只有测试身份 71。浏览器转接层仅封装网关响应和路由，本地删除如果发出服务端请求，测试会记录并断言失败。独立请求分别复查服务端整页与目标详情，不依赖界面缓存。每个进程退出后数据丢弃。训练只核对提交载荷，未启动真实训练。未读取任何生产用户的公式、行情或账号。

## 复现方式

在规格仓导出后端基准 `0add5fac1b8d53e079023f3e52d281ad8282930b` 的 go.mod、go.sum、pkg、app、api 到独立目录。在该目录执行 `GOWORK=off GOPROXY=off go build -mod=readonly -o eval-fixture "$EVIDENCE/library.go"`。Go 1.25.0。测试前端依赖锁 SHA-256 为 `5dd20627e415b9f4afd6d4607321c54995f281bb6ff84400a1e5a67a2f7b831c`。SOURCE 指向可用 git show 取到旧版本的前端仓库，EVIDENCE 是本目录，FIXTURE 为编译出的 eval-fixture 绝对路径。导出前端根目录运行本地服务，设置 QUANTLAB_BROWSER_URL 后执行 `node "$EVIDENCE/upgrade.mjs"`。脚本通过前端依赖解析 esbuild 和 Playwright。

## 开发来源预检

- [首次运行](source-precheck.log)确认原文未变、两次删除及同名云端选用正确。试算下拉只渲染可视范围，增加滚动后[载入与策略替换](source-tools.log)通过。
- [服务端重名测试](source-go.log)使用内存仓库。首次试算浏览器定位没有匹配带图标按钮，修正可访问名称匹配后[计算验证](source-engine2.log)通过。
- [合并执行](source-complete.log)通过 7 项，最后一项因前一确认框未关闭出现两个按钮。等待其关闭后[重复与缺失编号](source-ambiguous.log)通过。以上均为测试定位问题，未更改产品逻辑或放宽断言。
- [现网代码对照](compare-246.log)在 246c9551 的干净导出运行 `node scripts/formula-dsl.browser.mjs`、`node scripts/research.browser.mjs performance contrast`、`QUICK=1 node scripts/unified.browser.mjs`。DSL 旧标题、选股 stale selection 和对比度检查仍失败，组合脚本通过。
- 主站前版回执的交付提交、目录与完整清单摘要见 [live-version.json](live-version.json)。[首次读取](before.txt)与前版回执相符，远端 dev 落后。按 [首次 status 输入](status-before.json) 检查，因生产提交不是远端主干祖先，退出 3。未使用本地分支补充远端历史。
