# AKShare 股票资料与 BaoStock 除权事件（独立维护）

不停止或重新部署 `quantlab-market-sync.service`。新的 Python 维护任务只写股票资料和独立来源事件表，不更新 market_bar，也不会自动改变训练、查询或回测的价格口径。

## 已验证范围

AKShare 1.18.88 的沪市主板、科创板、深圳和北交所名单，更新代码、名称、交易所与当前上市状态；不把名单里未出现的股票自动改成退市，不删除历史股票。当前同步不覆盖行业/上市日期，避免不同来源字段差异造成错误覆盖；旧的退市资料任务可按权限单独保留。

BaoStock 0.9.4 的沪深股票除权事件，保留 `foreAdjustFactor/backAdjustFactor/adjustFactor` 原始字段，以 provider、version、stock_code、effective_date 为唯一键，原始响应也保存。只接受有限正数并校验代码和重复日期。北交所及其他代码暂不处理，不能声称全市场因子覆盖。

事件存于 `external_adjustment_event`，来源 `baostock`，版本 `baostock-adjust-events-v1`。它是稀疏事件，不是 Tushare 每日累计因子的直接替代品。仍需验证事件生效日、基准和累计方式后才能派生逐日复权价格；不能与现有 Tushare 因子混写。

## 更新服务器（不用重传前后端）

Mac 项目根目录：

```bash
bash scripts/package-external-market.sh
scp /tmp/quantlab-external-data.tar.gz root@43.139.151.228:/tmp/
```

服务器 root 终端：

```bash
tar -xzf /tmp/quantlab-external-data.tar.gz -C /tmp
bash /tmp/quantlab-external-data/install-server.sh
```

安装器创建独立 `/opt/quantlab/market-data-venv`，安装固定直接依赖，注册新单位但不启用 timer，不修改现有日线服务。pip 默认使用服务器已有索引设置；如 PyPI 无法连接，可显式指定可信软件包镜像，例如 `PIP_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple bash ...`。保持正常 TLS 证书校验。

## 先做服务器小批量验收

在 root 终端读取现有数据库配置（不要把内容发到聊天里）：

```bash
set -a
source /opt/quantlab/market-sync.env
set +a
```

先预览：

```bash
runuser -u quantlab -- /opt/quantlab/market-data-venv/bin/python \
  /opt/quantlab/deploy/production/external-data/maintain.py --task securities
runuser -u quantlab -- /opt/quantlab/market-data-venv/bin/python \
  /opt/quantlab/deploy/production/external-data/maintain.py --task factors --limit 3
```

默认不写入资料或事件。需行情库已有沪深股票日线才有可测代码；`--symbols 600000,000002` 可以定向选择已存在的代码。某只股票没有事件会留待后续处理，不伪造因子 1。

预览通过后写入：

```bash
runuser -u quantlab -- /opt/quantlab/market-data-venv/bin/python \
  /opt/quantlab/deploy/production/external-data/maintain.py --task securities --write
runuser -u quantlab -- /opt/quantlab/market-data-venv/bin/python \
  /opt/quantlab/deploy/production/external-data/maintain.py --task factors --limit 3 --write
```

## 后续自动维护

确认来源数据与服务器网络表现符合预期，再启用：

```bash
systemctl enable --now quantlab-external-securities.timer quantlab-external-factors.timer
systemctl start --no-block quantlab-external@factors.service
journalctl -u quantlab-external@factors.service -n 30 -f
```

股票资料每周日北京时间 20:00，因子事件每天 23:00。每批最多 100 只，优先未完成股票，再刷新超过七天的记录。每只股票成功事务提交后记录进度，来源失败时停止本批，下次继续；BaoStock 登录限时 30 秒、单只股票调用限时 45 秒、退出限时 5 秒，防止上游断连后库内部循环卡住；股票没有事件会占一次尝试预算，记录一天冷却并排在从未尝试的代码之后，避免反复占满批次。库调用和 AKShare 内部 requests 分页请求间隔至少 5 秒，并不代表上游无访问限制。不同任务使用独立数据库锁；相同任务不会并发，原日线可继续运行。

旧 Tushare 因子任务保持关闭，避免两个来源和预算混淆：

```bash
systemctl disable --now quantlab-maintain-factors.timer
systemctl stop quantlab-maintain@factors.service
```

名称任务与原 `stock_basic` 上市名称任务二选一即可，避免多来源来回覆盖；旧退市/P 状态资料可保留但仍受账号额度限制。

## 测试

```bash
python3 -m unittest discover -s scripts/market-data -p 'test_*.py'
```

归一化校验覆盖错代码、错误日期、非有限数、非正数、重复事件及沪深代码映射。真实入库验收使用可丢弃 PostgreSQL，服务器生产数据不用于测试。新库不会自动接入复权计算，先保留来源语义再做后续价格一致性验收。


本次本地真实验收：独立 PostgreSQL 中更新 5580 条股票名称；万科/浦发银行分别保存 46/27 条历史除权事件，provider/version 隔离，原有两条测试日线未写入任何因子。重复执行跳过已完成股票。另发现并修复 BaoStock 长连接调用可能卡住的问题，新增调用级超时测试。此次不是复权价格准确性验收，尚未在服务器部署。
