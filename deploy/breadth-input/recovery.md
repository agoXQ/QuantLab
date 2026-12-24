# 日算依赖与九日补算

## 隔离复验

仅在空白、可丢弃的 PG16 集群运行。test_lookup.sql 使用 psql 的 installed=true 和 ON_ERROR_STOP=1，事务结束回滚。重叠校验顺序为 market_ingest/schema.sql、breadth/daily.sql、bootstrap.sql、guard.sql、test_overlap.sql，库名 breadth_stage，传入预期封存摘要和目标库。Go 集成测试使用独立的 breadth_test，串行运行 breadth 存储包、命令和采集包。

在 breadth_rehearsal 先加载 market_ingest/schema.sql 和 breadth/daily.sql，再用 psql 加载 rehearsal.sql。参数 stocks=5573、ballast=82306704 需要数十 GB 临时空间。该合成案例使用连续工作日、单行业、递增价格、固定正因子和模拟历史主档，不表示真实市场。冲突函数在这里返回空值，另用 test_overlap.sql 验证冲突。保持正式库的边界检查。用基线普通构建在独立库对相同日期、价格、原生修订计算 12 月 11 日和 24 日。每轮将 11 日的 breadth 数据恢复到隔离库，使用 rehearsal_worker 和 breadthfeed 构建执行 -daily -to 2026-12-24。确认执行了投影，检查 verify-nine.sql 和六张结果表按主键排序的逐行摘要。相同输入再次执行时应保持版本。

## 上线前核对

生产操作需要单独授权。核实制品、原单元及 drop-in、受限角色、数据库名、服务账号和备份可恢复性。暂停本任务自动触发，等待在途结束，记录旧版本、数据摘要和源修订。保留其余 OnSuccess 和队列配置。先在事务中以专门的受限函数所有者执行 lookup.sql，指定 runner，所有者仅需两个明细表与可见修订头的读取权限及目标 schema 权限。核验 PUBLIC 无执行权限、runner 无共享表直读权限，检查回看窗口及尾部执行计划。禁止使用超级用户作为函数所有者。

生产采集账号与发布账号分离。原来源确认更正后，补采参数为 -mode backfill -datasets adj_factor -start 2026-12-18 -end 2026-12-18 -repair-factor。采集程序按原有凭据、预算、分页和写锁重取，验证后可能直接追加修订，禁止用于只读探测。来源仍缺、撤回、已有值变化或价格覆盖不足则停止。24 日优先等待正常采集。对照修订前后行数、来源和时间，禁止补造数据。

锁内确认目标日期未过期，显式运行 -daily -to 2026-12-24。以 ON_ERROR_STOP=1 执行 verify-nine.sql 并核对旧日摘要、真实成分和接口。再切换到 -daily -when-ready 和同名 timer，撤销 90-breadth-v9.conf 的旧宽度关联，保留其他触发器。核实下一次触发、定时器时区与截止轮错误。

回退时暂停 timer 并核对实际提交结果。切回原程序及单元。若已发布，锁内校验当前版本，事务恢复备份的宽度七张表及指针；先在隔离环境复验。禁止覆盖共享行情库或删除历史修订。仅在无依赖时撤销函数，补采修订单独核对。

## D6 版本兼容和再次切换

确认线上 market 使用普通构建、UTC 和 ISO 日期显示。首次尝试已安装 revision_rows 后，单独以原非登录所有者安装 reader-frontier.sql。事务内临时授予该所有者 breadth_feed 的 CREATE，授予 market_ingest.batch、daily_revision 的 SELECT，执行后撤销 CREATE。仅 runner 可调用新函数，禁止将底表权限交给 runner。核对 UTC 下的原始前缀和逻辑来源摘要。已有 69 日时先重新备份，确认六指数与因子完整，跳过重取。用修订版完整重算并核对六表、普通构建的九日 ready、详情及三个指数。保留旧 OnSuccess 文件备份，在其位置换入 90-breadth-ready.conf，使用已验证支持 --breadth-indices 的原始采集程序及既有队列。不可同时保留旧触发器。启用 timer 后检查重复执行跳过及下次触发。

独立 PG16 演练使用 25 只股票的小库和 5573 只股票的大库，分别设置 D6_DSN。先以旧 feed 二进制发布，再以新版本重算。普通构建和带 breadthfeed 标签分别执行 go test -count=1 -run TestMixed。并发撤回测试只能用于专用 25 只股票的合成库。正式切换不得套用演练数据。
