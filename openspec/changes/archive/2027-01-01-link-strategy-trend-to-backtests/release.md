# 策略资产走势联动及基线 · 发布交接

## 版本与目标环境

2027-01-01，北京时间。quantlab.wang，Ubuntu x86_64 源站，现有 Nginx 与 systemd。只切换 backtest、gateway 与 Web，保留其他服务、配置、数据库和定时任务。无数据库迁移。历史行情维护独立跟进，不在本次生产操作内。[整版测试报告](test-report.md)。

## 发布步骤及回滚条件

1. 两个目标均为 refs/heads/dev、manual，仅本需求 link-strategy-trend-to-backtests。已核对 GitHub push 权限、无保护或匹配规则、无合入触发的生产工作流。凭据预演首次未获得交互式用户名，临时使用已登录 gh 凭据助手后通过。独立启动器及主仓脚本按绑定目录通过验收门禁，旧工作树自带脚本不支持整版参数。保留共享目录所有无关修改。登记 begin 后按远端预期值核验并只做普通快进，复读实际 H 再 record。任何一仓变化停止。
2. 生产授权后复查远端、控制版本及受影响服务。取得源站 install、release、formula-release 三锁，覆盖启动至验证及必要回切。复读生产回执、磁盘与进程摘要、Web 链接、服务状态和在途回测。基线变化、在途任务无法安全避开、锁不全、备份失败或未知操作均停止。授权前不写源站。锁内在 /opt/quantlab/backups/trend-c85d8002-0101-01 保存两份旧程序、配置与 unit 清单、旧链接及静态文件清单，核实可读、哈希一致和还原路径，保留旧静态目录。无数据写入或数据库恢复计划。
3. 在锁内重新核实 dev 均为 H、生产修订与制品、production 门禁、begin 和实际执行许可。用验收原包按文件清单核验，禁止全量安装或重新构建。先回测再网关，重启有短暂请求中断风险。检查进程摘要、RPC、日志、健康、dashboard、旧报告和新 benchmark 的登录拒绝与授权访问、任务归属及日期对齐。通过后将前端解包至独立正式目录、保留旧 assets 分包，临时链接原子替换 current。检查首页、策略 95、回测、训练、旧标签页、新资源、走势联动与缺价断线。执行端保留回执，独立核对后再登记成功。验证后只处理本次已核对身份的临时文件。
4. 任一关键验证失败立即停发。获得回切授权且确认仍为本次落点时，先恢复已切换的 Web 到 /var/www/quantlab/releases/web-boards-7d624ab0-0101-03，再恢复本轮已换的旧程序并按依赖顺序启动，复测原摘要、页面、接口、日志。未知结果先查原操作，不重发，不覆盖第三方版本。

## 授权记录

用户原文「可以，后端版本 c85d8002、前端版本 7269807a 产品验收通过，进入 Deploy 阶段吧。」仅覆盖本轮产品验收与进入 Deploy，生产及回切尚未授权。

## 执行结果与冒烟验证

[源站基线](evidence/test-01/deploy-pre.log)与[健康检查](evidence/deploy-01/host.log)确认实装后端 c4e49443290cf80222bcc446f8daaf26d8737269，等价 P 为 981c99bf（仅多社区规格归档），前端 P 为 7d624ab0。源站回测、网关 active，重启次数均为 0，Nginx 配置正常，健康与面板 HTTP 200，原 benchmark 404。首次公网循环误用了 zsh 的 path 变量，另见[单独复核](evidence/deploy-01/public.log)。以上均为发布前检查，本次未创建生产备份、未执行生产操作、未进行上线冒烟，未封存。

## 整版交付记录（retained-v2 生产交付）

### QuantLab · prod/quantlab.wang/backend

- 清单 0a4f09d290bb51c57fcf8a473a77f9fd4e3df5b1e67f2fd14da7cc66a59417ec
- 候选 c85d80021914a745384a5e5783bf53e70b70c6b0
- 合入前首次同步的 dev 为 981c99bf189d4f48ce815e49e3636b642f35dac4，生产修订 boards-c4e49443-0101-03。
- 构建目录 /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/b-c85d8002-build，包名 trend-c85d8002.tar.gz。SHA-256 29626872789f718bde4c15da241f76a36d0f3630d449a31693dd62ed5554d68e。已从保留的验收包逐字节复制到原 build 目录内并重算。
- 合入操作号 merge-trend-c85d8002-0101-01，拟生产尝试号 trend-c85d8002-0101-01。
- [基线](evidence/deploy-01/b-sync.log) · [验收](evidence/deploy-01/b-check.json) · [门禁](evidence/deploy-01/b-main-check.json) · [权限](evidence/deploy-01/b-rights.log) · [快进预演](evidence/deploy-01/b-preflight.log) · [包校验](evidence/deploy-01/b-artifact.log)

### QuantLab-FE · prod/quantlab.wang/web

- 清单 473b55159687775a590b2c7ce8146dfb5ced7e1b4e0370f59cc8db4407c84236
- 候选 7269807aa4487def04df58217e592728908dcd11
- 合入前首次同步的 dev 为 7d624ab0169e95398eae6de1acb94d8124d05836，生产修订 web-boards-7d624ab0-0101-03。
- 构建目录 /Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-build，包名 trend-7269807a.tar.gz。SHA-256 cf54abb6cfae96a068f38b9d33914af1ab73f810b07197f2f761563307b35be3。已从保留的验收包逐字节复制到原 build 目录内并重算。
- 合入操作号 merge-web-trend-7269807a-0101-01，拟生产尝试号 web-trend-7269807a-0101-01。
- [基线](evidence/deploy-01/f-sync.log) · [验收](evidence/deploy-01/f-check.json) · [门禁](evidence/deploy-01/f-main-check.json) · [权限](evidence/deploy-01/f-rights.log) · [快进预演](evidence/deploy-01/f-preflight.log) · [包校验](evidence/deploy-01/f-artifact.log)

### 2027-01-01 合入完成，生产待授权

- 后端 [意图](evidence/deploy-01/b-begin.json) → [GitHub 读回](evidence/deploy-01/b-readback.log) → [登记](evidence/deploy-01/b-merged.json) → [再拉取](evidence/deploy-01/b-post.log)。实际 dev 由 981c99bf 快进至 c85d80021914a745384a5e5783bf53e70b70c6b0。
- 前端 [意图](evidence/deploy-01/f-begin.json) → [GitHub 读回](evidence/deploy-01/f-readback.log) → [登记](evidence/deploy-01/f-merged.json) → [再拉取](evidence/deploy-01/f-post.log)。实际 dev 由 7d624ab0 快进至 7269807aa4487def04df58217e592728908dcd11。
- [21:26:27 源站实测](evidence/deploy-01/post-observed.log)仍是原修订。静态包入口脚本与图标存在，包含相对 API 前缀及 benchmark，未命中开发地址或所查凭据标记。源站旧备份未用作新版本恢复证明，批准后须在切换前另存并验证当前实装。
- [后端生产输入](evidence/deploy-01/b-prod.json)及[范围](evidence/deploy-01/b-prod-scope.json)，[前端生产输入](evidence/deploy-01/f-prod.json)及[范围](evidence/deploy-01/f-prod-scope.json)。检查只缺 production 决定，未发起生产 begin。需用户明确授权这两个尝试及失败时回切。若授权前 dev 或生产已变化，重新核实实际范围与验收，禁止沿用旧条件。

### 生产授权 · 2027-01-01

用户原文「可以，授权将本次后端版本 c85d8002、前端版本 7269807a 发布到 quantlab.wang 生产环境，上线验证失败时回切至原后端版本 c4e49443、前端版本 7d624ab0。」尝试号与上节相同。[生产重读](evidence/deploy-01/authorized-read.log)确认两仓远端、线上回执和程序摘要未变，当时无排队或运行中的回测任务。

### 发布结果 · 2027-01-01 北京时间

**上线验证通过，无回切。** 21:31:53 在源站取得三把互斥锁，重新同步两仓、核对生产门禁及实际落点，备份 5 个文件及旧站 2219 项清单并复读。两仓仅一次新 begin。21:32:11 两个服务端口、进程和网关就绪，21:32:12 切换 Web。21:33:37 完成锁内验证并签收。

|目标|尝试号|已上线及远端快进|证据|
|---|---|---|---|
|后端|trend-c85d8002-0101-01|c85d80021914a745384a5e5783bf53e70b70c6b0|[开始](evidence/deploy-01/b-deploy-begin.json) · [成功登记](evidence/deploy-01/b-delivered.json) · [远端](evidence/deploy-01/b-preseal.log)|
|前端|web-trend-7269807a-0101-01|7269807aa4487def04df58217e592728908dcd11|[开始](evidence/deploy-01/f-deploy-begin.json) · [成功登记](evidence/deploy-01/f-delivered.json) · [远端](evidence/deploy-01/f-preseal.log)|

[发布记录](evidence/deploy-01/execute.log) · [浏览器核验](evidence/deploy-01/live-ui.md) · [独立复查](evidence/deploy-01/confirmed.log)。源站 /opt/quantlab/backups/trend-c85d8002-0101-01/receipt.json 摘要 0364196703ffa7e21449993a5f880199591c5103b8b7f5e3bf9cc048dad8fcba。旧链接目标保留。进程二进制与验收包一致，重启计数 0，未见启动致命错误。源站与公网健康、面板、匿名请求拒绝、页面路由、静态入口与分包、访客跳转和竞技场正常。用户已登录旧标签页可打开报告，刷新可查看和切换 #269 与 #243，基线三态和逐日读数通过。线上没有故意撤销行情。历史缺日仍按独立维护核验。

清理复核。未建本地临时打包目录或落盘上传包，源站内存校验原包。两份替换临时文件和临时链接均已原子改名，设备号与 inode 见执行记录。临时路径已不存在，无待清理上传项。源站同盘可用字节锁前后为 18194575360、18001199104，独立复查 18001154048。保留受保护备份、正式目录、验收制品、分支及工作树。未改配置、数据库结构或调度。

双仓状态已成功登记。逐仓封存见 archive-seals.json。主仓仅提交本次归档和 strategy-detail-review 正式规格，从最新 dev 保留其他交付历史，推送核对后释放本项绑定。
