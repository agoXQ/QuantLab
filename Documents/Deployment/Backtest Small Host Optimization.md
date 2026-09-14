# 回测性能优化与 2 核 2GB 部署说明

本次修改减少公式计算中的内存分配和窗口重复扫描，并将异步回测默认并发降至 1。尚未在目标服务器运行全栈压测；以下计算基准不能替代包含行情查询、数据库写入和任务排队的完整回测耗时。

## 已实现

- `Series.WithValues` 复用已有序列私有、不可变的时间轴，数值仍防御性复制。指标和二元表达式不再先导出时间轴副本、再复制进新序列。原有对外构造器和访问器继续保持不可变语义。
- HHV、LLV、HHVBARS、LLVBARS 使用单调队列；COUNT 使用滑动计数。复杂度由 O(K 线数 × 窗口长度) 降为 O(K 线数)。只有不足 9 个完整窗口时直接扫描，避免短历史构建队列的额外开销。
- 保留预热期 NaN、窗口内 NaN、无穷值、正负零以及重复极值的原有规则。数值极值保留最早的相等值，极值距离保留最近的相等值。MA、SUM 等浮点累计顺序没有改动。
- YAML、配置结构默认值和 worker 兜底均改为单 worker。已有部署若显式配置 `Workers: 2`，需要同步更新。单 worker 降低同时执行任务的内存压力；多任务会排队，并不缩短排队等待时间。HTTP 同步 Run 不经过 worker 池，这个配置不限制同步请求并发。

## 本地基准

2026-09-14，Apple M5 Pro / darwin arm64，`-cpu=2`，固定 500 只股票、每只提供 250 根合成日 K；公式服务按实际公式推导所需历史长度，每次使用新的当日运行缓存。包括公式服务和指标执行，不包括网络、SQL、订单撮合和报告写入。采用三次运行的耗时中位数，MB 为十进制分配字节数，不是进程峰值 RSS。

| 公式 | 修改前 | 修改后 | 耗时减少 | 每次分配修改前 → 修改后 |
| --- | ---: | ---: | ---: | ---: |
| `MA(C,5) > MA(C,20)` | 1.515 ms | 1.279 ms | 16% | 4.71 → 3.17 MB（-33%） |
| `HHV(C,120) - LLV(C,120)` | 3.715 ms | 2.596 ms | 30% | 20.67 → 11.45 MB（-45%） |
| `COUNT(C > MA(C,20),120)` | 5.476 ms | 3.578 ms | 35% | 23.02 → 12.66 MB（-45%） |

隔离最高价指标、固定 1000 根 K 线的基准，20/120/500 窗口分别从 23.5/134.7/349.6 μs 降到约 5.1/4.6/4.7 μs。这是指标局部收益，不能解释为完整回测提速 5–75 倍。

最初的分配回归测试在旧实现失败：`one rolling indicator allocated 4 objects; budget 3`。优化后通过。冻结旧窗口算法用于逐点、位级差分验证（NaN 统一按缺失值对比），覆盖随机、单调、重复、缺失、无穷、正负零和极大窗口。

复测时在 QuantLab 根目录执行，避免与编译或其他负载同时运行基准：

```sh
go test ./app/formula/... ./app/backtest/... -cpu=2
go test ./app/formula/tests -run '^$' -bench BenchmarkBacktestFormulaDay -benchmem -benchtime=500ms -count=3 -cpu=2
go test ./app/formula/infrastructure/indicators -run '^$' -bench BenchmarkRollingWindow -benchmem -cpu=2
```

公式及回测测试通过。依赖 `BACKTEST_TEST_DSN` / `MARKET_TEST_DSN` 的数据库测试未配置运行环境而跳过。当前机器没有 Docker，因此未验证容器或 systemd 的实际资源占用。

## 2 核 2GB 配置

回测使用 `Queue.Workers: 1` 和已有的 `Formula.Mode: inprocess`。新增的 `deploy/backtest-small-host.conf` 是可选的 systemd 配置样例，尚未应用到任何服务器：

```sh
sudo mkdir -p /etc/systemd/system/quantlab@backtest.service.d
sudo cp deploy/backtest-small-host.conf /etc/systemd/system/quantlab@backtest.service.d/resources.conf
sudo systemctl daemon-reload
sudo systemctl restart quantlab@backtest
```

在没有运行中回测的维护窗口应用。该样例将回测 CPU 上限设为一个核、Go 运行时软内存目标设为 320MiB，进程高水位/硬上限为 384/512MiB。软目标不保证 RSS；突破硬上限时系统可能终止回测进程，大股票池和复杂公式必须实测。检查公共 `/opt/quantlab/.env` 是否已有 `GOMAXPROCS` 或 `GOMEMLIMIT`，EnvironmentFile 中同名值会覆盖样例中的 Environment。回滚时移除此 drop-in，然后重新加载和重启服务。

当前基础设施 Compose 中数据库上限为 2GB，全部长期运行容器的上限合计约 4.75GiB；这些是上限，不代表实测常驻内存。初始化脚本还会启动 12 个后端进程。因此本次计算优化并不证明默认全栈能够稳定装入 2GB。

部署验收应使用真实慢策略记录：股票池、日期、公式、排队/运行耗时、回测进程峰值 RSS、各容器内存、系统可用内存及 swap 读写；至少分别测单个任务和两个连续提交任务。把前端构建放在开发机或 CI，服务器提供构建后的静态文件。若必须保留 Kafka、MinIO 及所有业务服务，需要在上述实测基础上分配剩余内存；尚无证据支持直接给它们设置很小的硬上限。当前改动没有关闭事件或存储依赖，也没有修改现有 Docker 部署。
