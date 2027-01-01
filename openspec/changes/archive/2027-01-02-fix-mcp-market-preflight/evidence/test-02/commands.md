# 第二轮整版验证

工作根目录为 `/Users/agoxq/.devflow/validation/preflight-0102-0115-02`。变量 x 指向该目录，e 指向本目录。使用独立启动器按 [status](status.out)、[plan](plan.out)、[stage](stage.out)、[freeze](freeze.out)、[test](test.out) 和 [build](build.out) 记录复核。候选与清单以 freeze.out 为准。

所有数据库用例使用本机独立临时 PostgreSQL 和合成记录。复验时应创建新的测试容器和验证目录，替换记录中的容器 ID、回环端口及虚拟环境路径。没有复用生产资料或第一轮数据库。Python 依赖为 psycopg 3.2.13。以下为本次实际命令记录，按用途拆分，日志只保留汇总和必要断言。

|入口|覆盖内容|证据|
|---|---|---|
|[broad.sh](broad.sh)|回测、市场、MCP、网关、公式及回放数据包和 go vet|[包结果](broad.log)和[依赖校验](broad-summary.log)|
|[pg.sh](pg.sh)|独立库轮询、授权、额度、证据、任一模式拒绝与网关调用|[汇总](pg-summary.log)、[research](research.log)、[server](server.log)、[svc](svc.log)、[forward](forward.log)、[gateway](gateway.log)、[market](market.log)、[transport](transport.log)、[oauth](oauth.log)、[control](control.log)|
|[supplement.sh](supplement.sh)|Python 规则与回滚对账、走势、缓存、冻结、历史行情和跟踪规模|[专用夹具](supplement.log)|
|[scan.sh](scan.sh)|行情同步、侧栏与 5,500 股的 242 日及 1,452 日扫描|[补充回归](scan.log)|
|[wide.sh](wide.sh)|模拟原区间 MCP 预检、提交、执行、读取报告|[结果](wide.log)|
|[race.sh](race.sh)|11 项关键证据、混合批次与审计竞态检查|[结果](race.log)|
|[build.sh](build.sh)|独立构建与静态文件核验|[制品](build.log)、[解包比对](package-verify.log)、[两轮二进制比对](binary-compare.log)|

全包结果按有测试用例的 Go 包统计，不将无测试文件、未配置外部数据或跳过的用例计作通过。pg.sh 中 market 和 svc 初次跳过的专用用例由 supplement.sh 和 scan.sh 分别补跑，见 [逐条对应](skip-recheck.log)。未接入真实授权、生产任务队列，未执行发布后冒烟。

