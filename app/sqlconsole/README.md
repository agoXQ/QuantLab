# SQL 控制台执行器

本模块通过专用 Unix socket 接收 Gateway 已验证的身份。访问入口、管理员范围和目标写开关分别控制。默认不开启。服务使用 Linux 对端凭据，非 Linux 环境只运行开发检查。

## 本地验证

在本目录使用 Go 1.25、cgo 工具链、Python 3 和 Docker。执行器使用独立 go.mod，单独调用 Go 命令时设置 `GOWORK=off`。下列命令会在回环地址启动临时 PG16，使用合成数据，退出时停止本次实例。连接信息只在本次测试环境中传递。

```sh
python3 -B scripts/check_local.py
```

浏览器联调另需已构建的 QuantLab-FE、该仓锁文件对应的依赖和 Playwright Chromium。以下命令把参数解析为前端仓根目录，测试仅模拟网关身份，真实走执行器、控制库与目标库。请将路径替换为本地构建目录所在仓库。

```sh
python3 -B scripts/check_local.py --frontend /path/to/QuantLab-FE
```

完整网关联调在后端仓根执行 `python3 -B deploy/production/sql-console/isolated.py`，使用本地的 PG16 监控镜像和临时 TLS 网络，具体前提见[部署检查说明](../../deploy/production/sql-console/README.md)。用户 RPC 由测试桩提供。

## 独立压力测试

在本模块目录运行 `python3 -B scripts/pressure.py /path/to/new-output-directory`。输出目录必须尚不存在。默认在 Linux 容器内运行测试程序，每个客户端与其专用 PG16 共享独立的回环网络，数据库没有宿主机端口。客户端与数据库分别限额，PG16 为 1 CPU 和 1 GiB，客户端为 1 CPU 和 256 MiB。添加 `--host-client` 可独立排查宿主机端口转发带来的差异。使用三个临时 PG16 实例，轮换关闭、只读和短写三种负载，每轮预热两分钟、测量十分钟，共三轮。可加 `--smoke` 做一次短时检查，短测不能用于验收。完整测试会另外启用默认测试集不运行的 TestSQLPressure。

逐轮查看 report.json 及各组原始测量文件。业务 p95 恶化或 TPS 下降超过 5%、业务失败、回执数量不一致、连接或持锁超额、残留事务均需调查。隔离对照结果只能反映这组数据和负载。

## 代码与运维边界

- `internal/engine` 解析受限 SQL 并生成参数化语句。普通表、受审列及内置类型按白名单开放。未审核的默认表达式、分区和级联不开放写入。
- `internal/console` 在只读事务生成预览。确认用单独的短事务复核工作会话、权限、表定义、主键集合和行版本。目标变更与成功回执同事务。失去提交答复时按原操作编号核实，禁止用重发 DML 探测结果。
- 审计连接中断后，当前操作者未受理的确认凭证失效。单实例执行器重启也会使尚未受理的旧凭证失效。先按原操作编号核实，确定未提交后再重新预览。已受理的操作继续按目标库回执查证。
- `migrations/pins.sql` 供部署者核准结构，也嵌入执行器复检。应用不会自行创建或修改授权、控制库、实例证明或业务表。首次启用、换主和恢复均需独立核实目标。实际安装与停用流程见[部署检查说明](../../deploy/production/sql-console/README.md)。
