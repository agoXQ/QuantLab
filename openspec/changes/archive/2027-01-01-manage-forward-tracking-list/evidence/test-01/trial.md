# 第一轮整版验收记录

2027-01-01。初次观测见 [observed.log](observed.log) 和首次 stage 结果。原生产版本与 dev 的应用内容一致。首次试合尚未冻结时社区功能合入，故放弃旧计划。社区版本的首次部署已回退，通过 [v3 未决查询](b-v3status.out) 和 [v4 恢复后复查](b-v4status.out) 确认可以继续试合。真实基线复查见 [v4-pre-freeze.log](v4-pre-freeze.log)。两仓应用与回退前的原版本摘要一致，保留已有兼容列。v4 记录中修订使用恢复后运行的程序版本，后续回切的执行修订另见 [recovered.log](recovered.log) 与 [v5 记录](b-v5status.json)。

v4 同版包含 add-community-boards 及 manage-forward-tracking-list。[后端试合](b-v4diff.log) 与 [前端试合](f-v4diff.log) 同原提交差异，社区后端 59 个文件与前端 22 个文件均无重叠。复核新增管理路由不替换原口令重置、SQL 和运营入口。[网关与服务](stage-regression.log)、[页面](stage-ui.log) 均通过。

### QuantLab · prod/quantlab.wang/backend

- P `fe798b2f9f40417e8a89e82c29a6ac4cbb86e54e`，M `c4e49443290cf80222bcc446f8daaf26d8737269`。
- D `d31ecca24af1397c0425de6a2261efa48165fc79`，S `3a38943ed5d4612360c683fb9d0d4b5c5a3c5851`，第 1 代，评审差异 `8008e13f8a66207df4a2e37eb21b62bc7cbec16f0ca261dd6295bc0b4e14087e`。
- [清单 R](./b-v4freeze.out) `c807298d1a182b444014fc962fbe121bf8988efd1028677ccc390b94ccc043bc`，候选 H `5142eb3e7aade7bf52affded29571648499b971f`。
- 树 `93c839d6893662114080e4541df8a775d71d12dc`，P 到 H 差异 `d8dcf1f700b069365ddec40b61d67e952da437f3323025520e4644c41d95e3ba`。
- [测试运行](./b-v4test.out) `861f17b8f43d469eb97ed0789784198e` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2034/b-test`。
- [构建运行](./b-v4build.out) `be729ecdeebf41169775367d73a0a3fe` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2034/b-build`。

### QuantLab-FE · prod/quantlab.wang/web

- P `7259c8c1469c9649bce7efe3b765df0f7748489b`，M `7d624ab0169e95398eae6de1acb94d8124d05836`。
- D `7259c8c1469c9649bce7efe3b765df0f7748489b`，S `35279d8552c447a24ee7ea234f5dcdbbe405e79d`，第 1 代，评审差异 `2c3755de46eab577d36d97ec2b07f546cddcbb935f74a4e43f4adfc145d9c2a3`。
- [清单 R](./f-v4freeze.out) `150a3c4c9b6a4df2d8cdf1e426dc1069cb299db512d54f805797f8a4d114340b`，候选 H `9944369d0bbc633f18a2a12f391f5d0e2ec2af74`。
- 树 `73684a6d1bd3a9686ec32d3b0c1b82c816aaecf1`，P 到 H 差异 `72b7a312d64e93940966e70652298577e6b74df09357a815cf26254341284c56`。
- [测试运行](./f-v4test.out) `bdc88dfd2d95479a9bc786456a212fda` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2034/f-test`。
- [构建运行](./f-v4build.out) `e414dd46c7224fb696835527c99889dc` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2034/f-build`。

## 命令与复核

见 [命令](commands.md)、[预期](expectations.md)。按 v4- 加命令名查询日志，下列文件记录了初次问题与修正。

- [并发预跑](extra-warm.log) 曾断言所有调度实例同一轮都完成。TD 明确未取锁实例让出当轮。保留并发轮不重复断言，增加模拟一分钟后必须补齐两场月赛、一场人工赛和一条审计的断言。[预跑五次](extra-retry.log)、[候选三次](v4-extra.log) 均通过。
- [首次库回归](v4-community.log) 被专用库校验拒绝，更正 shell 变量后 [复跑](v4-db-community.log) 通过。未注入数据库的 [相邻包](v4-adjacent.log) 及 [迁移](v4-unit.log) 中跳过项已在 [完整夹具](v4-neighbors.log) 和 [独立迁移](v4-migrate.log) 补测。
- [跨场曲线夹具](v4-flow.log) 将服务内持仓列表误断言为解码后的切片类型，修正类型后 [复测](v4-b-flow.log) 通过。[HTTP 外挂](http-compile.log) 移除未使用的导入后再计时。以上首次失败均未计为通过，未改业务代码。
- [原社区报告](../../../archive/2027-01-01-add-community-boards/test-report.md) AC-1.1 至 AC-1.12 对照 [同版服务用例](v4-neighbors.log)、[浏览器与契约](v4-boards.log)、[管理与社区](v4-frontend.log)。覆盖公开作者、分板块与翻页、评论、旧链接、归类发布、主题、删除、投票、K 线、公式工具和移动端。原证据中的三个本地浏览器探针复制到此目录，复跑使用同版前端导出。
- [两项核心构建](v4-build-go.log)、[其余服务构建](v4-build-members.log)、[站点构建](v4-build-web.log)。本轮产物仅在本地保留。未执行发布、写入主干或接受版本。
