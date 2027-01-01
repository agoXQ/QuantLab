# 策略跟踪列表和赛事排期验收报告

## 环境与版本

2027-01-01，北京时间。按 PRD v4、TD v1 和 retained-v2 在两仓独立目录验证。最终候选仅含 manage-forward-tracking-list，后端 715083be、前端 5861ea01。AC-10 至 AC-19 合计 42 个场景均通过，待用户验收。未合入、推送或发布本项。

- macOS arm64，Go 1.25.0，Node 24.11.1，npm 11.6.2，Playwright 1.61.0 Chromium。两仓测试和构建分别导出，逐项核对提交、树、用途、运行编号和[依赖摘要](evidence/test-03/locks.log)。后端目标 linux/amd64，前端构建开启 VITE_FORWARD_ENABLED。
- 临时 PostgreSQL 16 仅绑定回环地址，启用 pg_stat_statements。每个模拟盘用例使用独立 schema，升级用例从旧结构开始并重复迁移。社区另用两个专用数据库。签名、HTTP、交易库、调度循环和浏览器操作真实运行。用户身份、策略版本与交易日历上游使用测试夹具，未写入线上。
- [命令和环境](evidence/test-03/commands.md)及[验收前置预期](evidence/test-03/expectations.md)。日志按命令名加 v9- 前缀存放。补充断言位于同目录的 Go overlay 和浏览器脚本，独立于业务提交。
- 截图使用合成数据，见 [375 像素](evidence/test-03/list-375.png)、[1095 像素](evidence/test-03/list-1095.png)和 [1366 像素](evidence/test-03/list-1366.png)。

## AC、场景、命令、预期、实测、结论与证据

每行证据链接对应命令和具体用例。布局、授权和状态转换采用分层验证，其中跨仓主流程见 [live](evidence/test-03/v9-live.log)。断言不重复计为独立场景。

| 场景 | 预期 | 实测 | 命令与证据 | 结论 |
|---|---|---|---|---|
| AC-10 · 默认列表 | 默认跟踪中，三行独立且有数量、已用和开启入口 | 同策略三户分别编号，默认跟踪组显示用量，展开不导航。 | [boundary](evidence/test-03/v9-boundary.log)、[browser](evidence/test-03/v9-browser.log) | 通过 |
| AC-10 · 状态归组 | 两组各三条，等待补数只出现一次 | 预约中、运行中、补数中共用名额，退赛、终止和完赛只进历史组。 | [unit](evidence/test-03/v9-unit.log) TrackingSummary、[live](evidence/test-03/v9-live.log)、[flow](evidence/test-03/v9-flow.log) | 通过 |
| AC-10 · 空列表 | 分别引导开启和切换，历史可选 | 空账户显示开启入口，空组可切换，删除最后一条后仍在原组。 | [browser](evidence/test-03/v9-browser.log) 3.1、[live](evidence/test-03/v9-live.log)、[flow](evidence/test-03/v9-flow.log) | 通过 |
| AC-10 · 加载与恢复 | 依次加载、报错、原组恢复，用量不伪造为零 | 列表故障没有把名额显示为零，可在原组重试。 | [browser](evidence/test-03/v9-browser.log) 3.1 | 通过 |
| AC-10 · 小屏查看 | 名称换行，正负值和操作可达，无页面溢出 | 超长标题、大额正负数和展开区未造成横向滚动。 | [viewport](evidence/test-03/v9-viewport.log)、[boundary](evidence/test-03/v9-boundary.log) | 通过 |
| AC-11 · 已结算 | 同日 +1.00%、−1,000.00、101,000.00，回撤与日期相同 | 详情与列表的同日快照相同，累计 +1.00%、当日 −1,000.00、权益 101,000.00，回撤取原值。 | [unit](evidence/test-03/v9-unit.log) TrackingSummary、[browser](evidence/test-03/v9-browser.log) 3.1 | 通过 |
| AC-11 · 未结算与零收益 | null 显示尚未结算，零显示 0.00% | 未结算显示短横线和说明，已结算零收益显示 0.00%。 | [boundary](evidence/test-03/v9-boundary.log)、[unit](evidence/test-03/v9-unit.log) TrackingSummary | 通过 |
| AC-11 · 等待与停止 | 保留原日期和值，避免显示为今日变动 | 补数时仍显示 12 月 21 日快照，停止后历史记录可读。 | [boundary](evidence/test-03/v9-boundary.log)、[unit](evidence/test-03/v9-unit.log) TrackingSummary | 通过 |
| AC-12 · 打开与返回 | 行及详情链接按编号进入，返回原组定位，展开不跳转 | 主行和详情链接进入对应编号，从历史组返回仍在原组。 | [browser](evidence/test-03/v9-browser.log) 3.3、[viewport](evidence/test-03/v9-viewport.log)、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-12 · 直达与开启 | 指定账户直接打开，可返回和再开启 | 编号直达与开通后详情均可用，返回后能再次开启。 | [browser](evidence/test-03/v9-browser.log)、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-12 · 不可访问 | 个人三接口拒绝，延迟响应和旧重放均不泄露 | 不存在编号显示账户不可用，外用户及已移除记录的明细、订单、日结和旧命令均不能读取。 | [browser](evidence/test-03/v9-browser.log) 3.3、[extra](evidence/test-03/v9-extra.log) Owner、[unit](evidence/test-03/v9-unit.log) TrackingRemove | 通过 |
| AC-13 · 正常占用 | 提交后 1/2/10，预览与失败无增量 | 两场各占一个名额，预约和补数均计数，预览不产生账户。 | [live](evidence/test-03/v9-live.log)、[unit](evidence/test-03/v9-unit.log) TrackingLastSlot、[extra](evidence/test-03/v9-extra.log) Owner | 通过 |
| AC-13 · 满额拒绝 | 拒绝且无残留，保留输入，可管理后重试 | 到 10 个后前端禁用预览且能进入管理，服务拒绝新增，未留下额外快照。 | [browser](evidence/test-03/v9-browser.log) 3.5、[live](evidence/test-03/v9-live.log)、[unit](evidence/test-03/v9-unit.log) TrackingLastSlot | 通过 |
| AC-13 · 并发与重试 | 一成一拒，重放原编号，账户及快照各增一 | 私密和参赛并发抢最后名额只有一个成功，同键回放返回原编号，16 路抢占未越限。 | [race](evidence/test-03/v9-race.log) TrackingAdmissionRace、TrackingLastSlot | 通过 |
| AC-13 · 存量超额 | 11 和 10 拒绝，9 可开一个，原任务继续 | 11 个存量保留，降到 10 仍拒绝，降到 9 才能新增。 | [unit](evidence/test-03/v9-unit.log) TrackingUpgradeLoad、TrackingLastSlot | 通过 |
| AC-14 · 确认停止 | 取消计划，转 stopped 只释放一次，旧租约提交失败 | 停止转入历史，原租约不能写入，旧命令重放不重复释放。 | [unit](evidence/test-03/v9-unit.log) Stop、StoppedLease、TrackingRemove | 通过 |
| AC-14 · 取消或失败 | 前两者无变化，后者先核实状态 | 取消零请求，409 冲突保留原行，结果不明须先核实。 | [viewport](evidence/test-03/v9-viewport.log)、[browser](evidence/test-03/v9-browser.log) 3.4 | 通过 |
| AC-14 · 比赛终止 | 一户只入一次终态，保留参赛资格限制 | 退赛后不重复参赛，完赛前等待共同收盘，结束后不重复入榜。 | [unit](evidence/test-03/v9-unit.log) TrackingPublicProjection、SeasonClosure、[flow](evidence/test-03/v9-flow.log) | 通过 |
| AC-15 · 确认删除 | 只移除确认的编号，原组数量减一，私有明细不可见 | 仅移除指定记录，历史数减少，原账户行及数据保留，私有入口拒绝。 | [browser](evidence/test-03/v9-browser.log) 3.4、[unit](evidence/test-03/v9-unit.log) TrackingRemove | 通过 |
| AC-15 · 移除退赛与完赛记录 | 确认提示保留公开成绩，移除前后榜单及曲线一致 | 退赛和完赛各移除一条，前后榜单和公开曲线深比较一致。 | [flow](evidence/test-03/v9-flow.log)、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-15 · 取消与重试 | 原行保留或核实后只消失一次 | 取消删除无写入，结果未知先核实，同键回放仍为一次移除。 | [browser](evidence/test-03/v9-browser.log) 3.4、[unit](evidence/test-03/v9-unit.log) TrackingRemove | 通过 |
| AC-15 · 越权与状态保护 | 无按钮，直接请求分别冲突和不可见 | 活动账户删除冲突，遍历他人 11 户的读取和写操作均不可见。 | [extra](evidence/test-03/v9-extra.log) Owner、[unit](evidence/test-03/v9-unit.log) TrackingRemove | 通过 |
| AC-16 · 手机紧凑列表 | 每户一行，收益盈亏上下排列，展开可见其余字段与管理 | 手机一户一行，收益和盈亏上下显示，展开可操作。 | [viewport](evidence/test-03/v9-viewport.log)、[browser](evidence/test-03/v9-browser.log) 3.2 | 通过 |
| AC-16 · 宽屏指标对齐 | 按三道边界新增列，右对齐，无指标丢失 | 容器 540、800、945 像素边界分别显示独立盈亏、资产与回撤、结算日期。 | [browser](evidence/test-03/v9-browser.log) 3.2、[viewport](evidence/test-03/v9-viewport.log) | 通过 |
| AC-16 · 保持操作上下文 | 编号、版本、输入和焦点保留，无写请求 | 调整窗口后行展开状态、焦点、赛事、版本与昵称未丢失，未触发表单提交。 | [boundary](evidence/test-03/v9-boundary.log)、[browser](evidence/test-03/v9-browser.log) 3.4 | 通过 |
| AC-16 · 窄屏可操作 | 列表、详情、竞技场均无横向滚动，键盘可操作 | 320 像素列表和竞技场、360 像素详情无横向滚动，键盘可展开和进入详情。 | [boundary](evidence/test-03/v9-boundary.log)、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-17 · 首次无赛季 | 立即可报，取合格首日和月末，不补历史 | 从空库同时生成首期和下一期，满 48 小时的开盘时点有效，选至月底最后开市日。 | [unit](evidence/test-03/v9-unit.log) MonthlyScheduling、[flow](evidence/test-03/v9-flow.log) | 通过 |
| AC-17 · 不足两日或跨月 | 跳过临界开盘及单日月，选择下个合格月 | 比临界时点晚一分钟延后，剩一个合格日则跨月跨年。 | [unit](evidence/test-03/v9-unit.log) MonthlyScheduling | 通过 |
| AC-17 · 滚动开放 | 首期及其下一月可报，后续接续且无自动报名 | 到开盘时间滚动补下一期，不产生报名账户。 | [unit](evidence/test-03/v9-unit.log) MonthlyScheduling、[extra](evidence/test-03/v9-extra.log) Deadline | 通过 |
| AC-17 · 重启和漏排 | 月键唯一，无追溯，无可报时重新留足 48 小时 | 停机模拟跳至次年 5 月，未追补已过去月份，3 次重跑只增 5 月 13 日和 6 月 1 日两期。 | [flow](evidence/test-03/v9-flow.log)、[race](evidence/test-03/v9-race.log) | 通过 |
| AC-17 · 日历不足 | 缺口可见，不猜日期，恢复按实际时点排期 | 日历缺口不建假赛，修复后恢复，下一期异常时当期仍可报。 | [unit](evidence/test-03/v9-unit.log) TrackingRecovery、MonthlyScheduling | 通过 |
| AC-18 · 多场可报 | 可报按开始升序，每场信息完整，报名锁定所点场次 | 可报名场次按起日排列，跳转携带所选场次。 | [browser](evidence/test-03/v9-browser.log) 4.1、[boundary](evidence/test-03/v9-boundary.log) | 通过 |
| AC-18 · 确认报名 | 独立两户均空仓 100 万，锁定各自场次与版本 | 同策略可报两个独立赛事，初始空仓且各为 1,000,000.00 元。 | [flow](evidence/test-03/v9-flow.log)、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-18 · 截止和拒绝 | 分因拒绝，无孤立记录，不能自动改报 | 截止前预览、09:30 整提交被拒且零新增，重复报名和错误版本分别拒绝。 | [extra](evidence/test-03/v9-extra.log) Deadline、[unit](evidence/test-03/v9-unit.log) SeasonGuards、ForwardHTTP | 通过 |
| AC-18 · 自动开赛与收官 | 首日无旧信号，未齐显示结算中，共同日推进后冻结 | 首日处理及共同交易日发布通过，末日未齐显示结算中，补齐后冻结。 | [unit](evidence/test-03/v9-unit.log) Season、CommonDay、SeasonClosure | 通过 |
| AC-18 · 无有效选手 | 末日收盘分因关闭，无假排名或虚构日结 | 空场和全员退赛分别以 empty、all_withdrawn 结束，无虚假日期或排名。 | [unit](evidence/test-03/v9-unit.log) SeasonClosure | 通过 |
| AC-18 · 无场次与读取失败 | 分态提示，失败可重试，无过期报名入口 | 待排期、已结束、读取失败分别展示，无失效报名链接，失败可重试。 | [browser](evidence/test-03/v9-browser.log) 4.1、[boundary](evidence/test-03/v9-boundary.log) | 通过 |
| AC-19 · 权限隔离 | 入口隐藏且查询、预览、发布、核对均拒绝 | 签名缺失被拒，普通用户和撤权后管理操作被拒，其他管理员不能查询原键。 | [live](evidence/test-03/v9-live.log)、[extra](evidence/test-03/v9-extra.log) Publish | 通过 |
| AC-19 · 创建并发布 | 预览零写，发布一场立即可报，发布人及审计可查 | 预览无写入，确认后可报名，核对创建人、金额和一条审计。 | [unit](evidence/test-03/v9-unit.log) AdminSeason、[extra](evidence/test-03/v9-extra.log) Publish、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-19 · 独立排期 | 两个编号独立报名和出榜，月赛照常接续 | 同日起止的人工赛和月赛独立报名并分别出榜，月赛继续滚动。 | [flow](evidence/test-03/v9-flow.log)、[live](evidence/test-03/v9-live.log) | 通过 |
| AC-19 · 无效或重复 | 预览和确认均拒绝，无写入，保留有效输入，重复可定位 | 无效名称、日期、日历、提前量和额外资金字段未写入，重复预览及发布拒绝。 | [extra](evidence/test-03/v9-extra.log) Publish、[unit](evidence/test-03/v9-unit.log) AdminSeason | 通过 |
| AC-19 · 取消与不确定结果 | 取消与回滚无发布，未知查原键，至多一场一次成功审计 | 取消保留输入，审计异常时回滚，并发重试一场一审计，超时按原键查询。 | [extra](evidence/test-03/v9-extra.log) Publish、[browser](evidence/test-03/v9-browser.log) 4.2 | 通过 |

### 回归验证

- [后端](evidence/test-03/v9-unit.log) 69 项通过，[迁移](evidence/test-03/v9-migrate.log) 7 项单独复跑。[四轮竞态](evidence/test-03/v9-race.log) 共 44 次通过。[补充发布、截止和权限](evidence/test-03/v9-extra.log)三轮 9 次通过。[规模用例](evidence/test-03/v9-scale.log)覆盖 5,577 只标的、1 日和 250 日预热、恢复与租约预算。[go vet](evidence/test-03/v9-vet.log) 通过。
- [浏览器](evidence/test-03/v9-browser.log) 16 项，加 [12 个真实视口](evidence/test-03/v9-viewport.log)和 [3 项边界验证](evidence/test-03/v9-boundary.log)。窗口、容器、弹窗分别检查，未见页面横向溢出。回归[管理权限与重置](evidence/test-03/v9-frontend.log)、[社区网关](evidence/test-03/v9-neighbors.log)和[两库浏览器集成](evidence/test-03/v9-community.log)。[社区与公式](evidence/test-03/v9-boards.log)覆盖作者、主题、公式、投票、删除、键盘和行情关联。
- [真实调度循环](evidence/test-03/v9-tick.log) 首轮人为持锁两秒，未建赛。下轮在启动后 60.168 秒观察到两期，轮询间隔 200 毫秒，随后取消成功。未将此观测解释为生产调度上限。
- 用只读导出的[交易日历](evidence/test-03/calendar-days.tsv)在隔离库[复演](evidence/test-03/v9-calendar.log)首期及下一期。1 月 2 日 09:30:00 开放会在 1 月 4 日开赛，晚一秒则改为 1 月 5 日，均在 1 月 29 日结束。2 月 1 至 26 日为下一期。每期初始资金 100 万元，可立即报名。以上是测试时钟下的结果。
- 主干走势[后端 6 项](evidence/test-03/v9-trend.log)覆盖指数读数、任务归属和授权。前端消费[同一网关响应](evidence/test-03/benchmark.json)，[策略走势 29 项与原策略 45 项](evidence/test-03/v9-strategy.log)均通过。
- 首次执行完整前端套件时测试导出尚未构建，Vite preview 返回 404，[143/144](evidence/test-03/v9-lint.log)。未修改业务代码，按「先构建再预览」在同一测试导出重跑，[lint、构建预览 5 项和全部 144 项通过](evidence/test-03/v9-web-test.log)。[复验清单](evidence/test-03/dist-test.sha256)与构建目录逐文件相同。

### 性能与并发

[统计表](evidence/test-03/performance.md)按毫秒列出三轮 p50 和 p95。[服务测量](evidence/test-03/load.log)在同一隔离数据库对比线上原查询与分页实现。[HTTP 测量](evidence/test-03/http.log)通过本机 HTTP、签名 gRPC 和 PostgreSQL 比较同一候选的兼容全量入口与分组入口，计至读完响应。旧入口使用相同可见性过滤，未运行生产二进制。两组测量分别预热，每轮 5 分钟，每 5 秒交替先后顺序，每个组合每轮 60 个样本。覆盖单用户及四用户并发，数据分别为空组、10 户、11 户和万条历史，每户 3 个结算日。

- 两套各 2,880 次列表测量均无请求失败，540 次并发调度调用未发现重复。万条历史的首屏从 1,809,015 字节降至 7,641 字节。单用户 HTTP p95 三轮从 363.32、73.04、83.90 毫秒降至 46.63、5.24、6.50 毫秒。
- 小列表增加分组计数和结算读取，延迟有上升。10 户单用户 p95 从 16.55、2.37、2.68 毫秒增至 41.11、4.33、5.73 毫秒。空组 p95 前两轮增加 25.52 和 2.50 毫秒，第三轮减少 0.62 毫秒。每页固定两条数据 SQL，未逐户发 RPC。EXPLAIN ANALYZE BUFFERS 显示 10,000 条历史的计数扫描及至多 21 行的分页查询，最近结算走 forward_daily_pkey。建议上线观察小列表与计数的 p95，未设新生产阈值。
- [锁统计](evidence/test-03/lockstats.log)含同一临时库上并行的竞态和故障注入。10 毫秒门限记录 181 条等待、178 条随后获锁的日志，已记录的最长获锁耗时 662.14 毫秒，未记录死锁。两类日志不是逐条配对的追踪，未将差额推算为失败或成功。本机同时编译和执行回归，数值仅作同环境比较。

## 遗留风险及复验

- 本次测试覆盖修改路径和相邻主干行为，未跑全平台所有外部集成，也未用真实资金、真实账号、完整交易所日历或生产负载执行写入。测试环境的登录身份和上游由夹具提供。首次试合的预跑及失效记录见[首轮说明](evidence/test-01/trial.md)，未沿用旧验收或生产授权。
- [只读检查](evidence/test-03/calendar.log)显示 2027 年 1、2、3 月日历分别覆盖 31、28、31 个自然日，开市日分别为 20、14、23。模拟盘服务和 worker 已开启。生产切换前需重查日历、告警接收人、赛事管理员名单和月赛开关，已按用户指示[核对 ID 1](evidence/test-03/check-admin.log)有效，当前没有为本项建赛或授予权限。只有实际开放时间确定后才能计算首个符合 48 小时条件的开盘。
- 后端先应用 0009_forward_tracking.sql，按 TD 排空旧写入与 worker，确认新实例权限与额度后再启用网页和月赛调度。验证两期、告警与首个交易日结算。已有个人移除后禁止直接退回忽略 removed_at 的版本。待发布前仍须复核远端、生产修订、备份和回滚条件。

- [生产监控只读核对](evidence/test-03/monitor.log)显示 Grafana 运行，预置 3 条规则和 1 个联系点，未发现模拟盘或月赛排期专属预置规则。未验证实际收件人或发送外部消息。上线窗口需人工检查调度心跳、缺失日和日志。赛事管理权限默认拒绝，不自动继承现有管理员资格。

## 整版清单与验证（retained-v2 生产交付）

两仓目标均为 dev，manual，见 [targets.json](releases/targets.json)。原 [Test v1](evidence/deploy-01/accepted-report.md) 通过用户验收后，推送预演发现主干加入策略走势。[第一次组合试合](evidence/test-03/v8-regression.log)后，走势独立上线并归档，未使用该组合发布。原候选和批准不适用于本次 Test v2。

- [生产与主干](evidence/test-03/baseline.log)、[冻结复核](evidence/test-03/freeze.log)和[交接复核](evidence/test-03/final.log)对照[走势回执](../archive/2027-01-01-link-strategy-trend-to-backtests/evidence/deploy-01/confirmed.log)。后端实装 c85d80021914a745384a5e5783bf53e70b70c6b0，修订 trend-c85d8002-0101-01。后续仅添加 OpenSpec 归档，排除 openspec 后应用完全相同，取归档提交为等价 P。前端实装 7269807aa4487def04df58217e592728908dcd11，修订 web-trend-7269807a-0101-01。
- 重查[后端](evidence/test-03/b-v9status.out)和[前端](evidence/test-03/f-v9status.out)，均无未决操作。仅本需求，未引入额外依赖、撤销项或其他待发变更。无文本冲突，[后端 23 文件](evidence/test-03/b-v9diff.log)和[前端 11 文件](evidence/test-03/f-v9diff.log)暂存差异与评审逐字节相同。[试合回归](evidence/test-03/v9-regression.log)验证模拟盘、走势、管理入口和社区网关。
- [比较新旧 H](evidence/test-03/compare.log)并核对父链。排除 openspec 后，两仓新旧候选之间的完整差异分别等于对应主干新增的 16 和 14 个文件的差异。本需求开发提交未变。测试及构建分别使用本轮全新导出。

### QuantLab · prod/quantlab.wang/backend

- P `84a352908d3a7437745ba2ed6a74434a02cc881a`，M `84a352908d3a7437745ba2ed6a74434a02cc881a`。
- D `d31ecca24af1397c0425de6a2261efa48165fc79`，S `3a38943ed5d4612360c683fb9d0d4b5c5a3c5851`，第 1 代，评审差异 `8008e13f8a66207df4a2e37eb21b62bc7cbec16f0ca261dd6295bc0b4e14087e`。
- [清单 R](evidence/test-03/b-v9freeze.out) `d4342ee4e7b3a502b3a30a75e29709b8b8e853774fe874c437379477d8aa126c`，候选 H `715083bed3a89bfcd1b4749dfe269f10043966bf`。
- 树 `8c970a5b28b09a332634a03265c4ebbe9f3c499f`，P 到 H 差异 `8008e13f8a66207df4a2e37eb21b62bc7cbec16f0ca261dd6295bc0b4e14087e`。
- [测试运行](evidence/test-03/b-v9test.out) `5c810ecfbc634522955ae2e5c78e34fa` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2130/b-test`。
- [构建运行](evidence/test-03/b-v9build.out) `a6697fc3c3e8405496690bd9d06cb961` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2130/b-build`。

### QuantLab-FE · prod/quantlab.wang/web

- P `7269807aa4487def04df58217e592728908dcd11`，M `7269807aa4487def04df58217e592728908dcd11`。
- D `7259c8c1469c9649bce7efe3b765df0f7748489b`，S `35279d8552c447a24ee7ea234f5dcdbbe405e79d`，第 1 代，评审差异 `2c3755de46eab577d36d97ec2b07f546cddcbb935f74a4e43f4adfc145d9c2a3`。
- [清单 R](evidence/test-03/f-v9freeze.out) `c9283eb2e43114d67487d95575b071c947d0cf3568d548d3052ea3df17090e91`，候选 H `5861ea01db05fdfa9d4bd283f2c9fda5e1c8b608`。
- 树 `a7465455331c3ee5345062b2fcce894b9ae6ebb5`，P 到 H 差异 `2c3755de46eab577d36d97ec2b07f546cddcbb935f74a4e43f4adfc145d9c2a3`。
- [测试运行](evidence/test-03/f-v9test.out) `07d3ab93bd0242bb8b4fd80e243081ed` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2130/f-test`。
- [构建运行](evidence/test-03/f-v9build.out) `2605b2c7fdd24ef9954f981fc0c5ab41` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2130/f-build`。

### 制品与依赖

[后端构建](evidence/test-03/v9-build-go.log)与[前端构建](evidence/test-03/v9-build-web.log)均通过，前端含 5 项 dist 浏览器用例及 9 项配置、历史、页面契约断言。npm 按同一锁文件分别[测试安装](evidence/test-03/v9-f-test-ci.log)与[构建安装](evidence/test-03/v9-f-build-ci.log)。仅保留本地制品，未上传。

| 文件 | SHA-256 |
|---|---|
| gateway | `0710a6b0b426f285c4936ae041efdfd90c5d82d7f759494a1e4ea6eac79dba47` |
| backtest | `fc40c7476b9e388a17f8cfa1437c25f28ea624774d9e33497a4d741f682a71c7` |
| 0009_forward_tracking.sql | `c262f7e85051c20b0cbcdf1fd3264f6b369fe3c63fb4731dfdd5b40bfd7ec344` |
| [dist 文件清单](evidence/test-03/dist.sha256) | `c632875a6db313db1d7e361177b3849084feecf95ba65d8acaa0b8a05a1002f5` |
| [后端包](evidence/test-03/b-pack.log) | `5805a18af32b040ed4aecbb65be5b34178cc470b8c9de3296e49e3be6831c8e6` |
| [前端包](evidence/test-03/f-pack.log) | `71cf21f31e86a6a60ec90738f0e5f06294a2c8e383a9ce4de5c15e9d8646d8d9` |
