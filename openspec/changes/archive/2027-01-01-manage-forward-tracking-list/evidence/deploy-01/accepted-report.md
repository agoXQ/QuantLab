# 策略跟踪列表和赛事排期验收报告

## 环境与版本

2027-01-01，北京时间。按 PRD v4、TD v1 和 retained-v2 在两仓独立目录验证。最终候选仅含 manage-forward-tracking-list，后端 e22d0059、前端 e5bc4e63。AC-10 至 AC-19 合计 42 个场景均通过，待用户验收。未合入、推送或发布本项。

- macOS arm64，Go 1.25.0，Node 24.11.1，npm 11.6.2，Playwright 1.61.0 Chromium。两仓测试和构建分别导出，逐项核对提交、树、用途、运行编号和[依赖摘要](evidence/test-02/locks.log)。后端目标 linux/amd64，前端构建开启 VITE_FORWARD_ENABLED。
- 临时 PostgreSQL 16 仅绑定回环地址，启用 pg_stat_statements。每个模拟盘用例使用独立 schema，升级用例从旧结构开始并重复迁移。社区另用两个专用数据库。签名、HTTP、交易库、调度循环和浏览器操作真实运行。用户身份、策略版本与交易日历上游使用测试夹具，未写入线上。
- [命令和环境](evidence/test-02/commands.md)及[验收前置预期](evidence/test-02/expectations.md)。日志按命令名加 v7- 前缀存放。补充断言位于同目录的 Go overlay 和浏览器脚本，独立于业务提交。
- 截图使用合成数据，见 [375 像素](evidence/test-02/list-375.png)、[1095 像素](evidence/test-02/list-1095.png)和 [1366 像素](evidence/test-02/list-1366.png)。

## AC、场景、命令、预期、实测、结论与证据

每行证据链接对应命令和具体用例。布局、授权和状态转换采用分层验证，其中跨仓主流程见 [live](evidence/test-02/v7-live.log)。断言不重复计为独立场景。

| 场景 | 预期 | 实测 | 命令与证据 | 结论 |
|---|---|---|---|---|
| AC-10 · 默认列表 | 默认跟踪中，三行独立且有数量、已用和开启入口 | 同策略三户分别编号，默认跟踪组显示用量，展开不导航。 | [boundary](evidence/test-02/v7-boundary.log)、[browser](evidence/test-02/v7-browser.log) | 通过 |
| AC-10 · 状态归组 | 两组各三条，等待补数只出现一次 | 预约中、运行中、补数中共用名额，退赛、终止和完赛只进历史组。 | [unit](evidence/test-02/v7-unit.log) TrackingSummary、[live](evidence/test-02/v7-live.log)、[flow](evidence/test-02/v7-flow.log) | 通过 |
| AC-10 · 空列表 | 分别引导开启和切换，历史可选 | 空账户显示开启入口，空组可切换，删除最后一条后仍在原组。 | [browser](evidence/test-02/v7-browser.log) 3.1、[live](evidence/test-02/v7-live.log)、[flow](evidence/test-02/v7-flow.log) | 通过 |
| AC-10 · 加载与恢复 | 依次加载、报错、原组恢复，用量不伪造为零 | 列表故障没有把名额显示为零，可在原组重试。 | [browser](evidence/test-02/v7-browser.log) 3.1 | 通过 |
| AC-10 · 小屏查看 | 名称换行，正负值和操作可达，无页面溢出 | 超长标题、大额正负数和展开区未造成横向滚动。 | [viewport](evidence/test-02/v7-viewport.log)、[boundary](evidence/test-02/v7-boundary.log) | 通过 |
| AC-11 · 已结算 | 同日 +1.00%、−1,000.00、101,000.00，回撤与日期相同 | 详情与列表的同日快照相同，累计 +1.00%、当日 −1,000.00、权益 101,000.00，回撤取原值。 | [unit](evidence/test-02/v7-unit.log) TrackingSummary、[browser](evidence/test-02/v7-browser.log) 3.1 | 通过 |
| AC-11 · 未结算与零收益 | null 显示尚未结算，零显示 0.00% | 未结算显示短横线和说明，已结算零收益显示 0.00%。 | [boundary](evidence/test-02/v7-boundary.log)、[unit](evidence/test-02/v7-unit.log) TrackingSummary | 通过 |
| AC-11 · 等待与停止 | 保留原日期和值，避免显示为今日变动 | 补数时仍显示 12 月 21 日快照，停止后历史记录可读。 | [boundary](evidence/test-02/v7-boundary.log)、[unit](evidence/test-02/v7-unit.log) TrackingSummary | 通过 |
| AC-12 · 打开与返回 | 行及详情链接按编号进入，返回原组定位，展开不跳转 | 主行和详情链接进入对应编号，从历史组返回仍在原组。 | [browser](evidence/test-02/v7-browser.log) 3.3、[viewport](evidence/test-02/v7-viewport.log)、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-12 · 直达与开启 | 指定账户直接打开，可返回和再开启 | 编号直达与开通后详情均可用，返回后能再次开启。 | [browser](evidence/test-02/v7-browser.log)、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-12 · 不可访问 | 个人三接口拒绝，延迟响应和旧重放均不泄露 | 不存在编号显示账户不可用，外用户及已移除记录的明细、订单、日结和旧命令均不能读取。 | [browser](evidence/test-02/v7-browser.log) 3.3、[extra](evidence/test-02/v7-extra.log) Owner、[unit](evidence/test-02/v7-unit.log) TrackingRemove | 通过 |
| AC-13 · 正常占用 | 提交后 1/2/10，预览与失败无增量 | 两场各占一个名额，预约和补数均计数，预览不产生账户。 | [live](evidence/test-02/v7-live.log)、[unit](evidence/test-02/v7-unit.log) TrackingLastSlot、[extra](evidence/test-02/v7-extra.log) Owner | 通过 |
| AC-13 · 满额拒绝 | 拒绝且无残留，保留输入，可管理后重试 | 到 10 个后前端禁用预览且能进入管理，服务拒绝新增，未留下额外快照。 | [browser](evidence/test-02/v7-browser.log) 3.5、[live](evidence/test-02/v7-live.log)、[unit](evidence/test-02/v7-unit.log) TrackingLastSlot | 通过 |
| AC-13 · 并发与重试 | 一成一拒，重放原编号，账户及快照各增一 | 私密和参赛并发抢最后名额只有一个成功，同键回放返回原编号，16 路抢占未越限。 | [race](evidence/test-02/v7-race.log) TrackingAdmissionRace、TrackingLastSlot | 通过 |
| AC-13 · 存量超额 | 11 和 10 拒绝，9 可开一个，原任务继续 | 11 个存量保留，降到 10 仍拒绝，降到 9 才能新增。 | [unit](evidence/test-02/v7-unit.log) TrackingUpgradeLoad、TrackingLastSlot | 通过 |
| AC-14 · 确认停止 | 取消计划，转 stopped 只释放一次，旧租约提交失败 | 停止转入历史，原租约不能写入，旧命令重放不重复释放。 | [unit](evidence/test-02/v7-unit.log) Stop、StoppedLease、TrackingRemove | 通过 |
| AC-14 · 取消或失败 | 前两者无变化，后者先核实状态 | 取消零请求，409 冲突保留原行，结果不明须先核实。 | [viewport](evidence/test-02/v7-viewport.log)、[browser](evidence/test-02/v7-browser.log) 3.4 | 通过 |
| AC-14 · 比赛终止 | 一户只入一次终态，保留参赛资格限制 | 退赛后不重复参赛，完赛前等待共同收盘，结束后不重复入榜。 | [unit](evidence/test-02/v7-unit.log) TrackingPublicProjection、SeasonClosure、[flow](evidence/test-02/v7-flow.log) | 通过 |
| AC-15 · 确认删除 | 只移除确认的编号，原组数量减一，私有明细不可见 | 仅移除指定记录，历史数减少，原账户行及数据保留，私有入口拒绝。 | [browser](evidence/test-02/v7-browser.log) 3.4、[unit](evidence/test-02/v7-unit.log) TrackingRemove | 通过 |
| AC-15 · 移除退赛与完赛记录 | 确认提示保留公开成绩，移除前后榜单及曲线一致 | 退赛和完赛各移除一条，前后榜单和公开曲线深比较一致。 | [flow](evidence/test-02/v7-flow.log)、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-15 · 取消与重试 | 原行保留或核实后只消失一次 | 取消删除无写入，结果未知先核实，同键回放仍为一次移除。 | [browser](evidence/test-02/v7-browser.log) 3.4、[unit](evidence/test-02/v7-unit.log) TrackingRemove | 通过 |
| AC-15 · 越权与状态保护 | 无按钮，直接请求分别冲突和不可见 | 活动账户删除冲突，遍历他人 11 户的读取和写操作均不可见。 | [extra](evidence/test-02/v7-extra.log) Owner、[unit](evidence/test-02/v7-unit.log) TrackingRemove | 通过 |
| AC-16 · 手机紧凑列表 | 每户一行，收益盈亏上下排列，展开可见其余字段与管理 | 手机一户一行，收益和盈亏上下显示，展开可操作。 | [viewport](evidence/test-02/v7-viewport.log)、[browser](evidence/test-02/v7-browser.log) 3.2 | 通过 |
| AC-16 · 宽屏指标对齐 | 按三道边界新增列，右对齐，无指标丢失 | 容器 540、800、945 像素边界分别显示独立盈亏、资产与回撤、结算日期。 | [browser](evidence/test-02/v7-browser.log) 3.2、[viewport](evidence/test-02/v7-viewport.log) | 通过 |
| AC-16 · 保持操作上下文 | 编号、版本、输入和焦点保留，无写请求 | 调整窗口后行展开状态、焦点、赛事、版本与昵称未丢失，未触发表单提交。 | [boundary](evidence/test-02/v7-boundary.log)、[browser](evidence/test-02/v7-browser.log) 3.4 | 通过 |
| AC-16 · 窄屏可操作 | 列表、详情、竞技场均无横向滚动，键盘可操作 | 320 像素列表和竞技场、360 像素详情无横向滚动，键盘可展开和进入详情。 | [boundary](evidence/test-02/v7-boundary.log)、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-17 · 首次无赛季 | 立即可报，取合格首日和月末，不补历史 | 从空库同时生成首期和下一期，满 48 小时的开盘时点有效，选至月底最后开市日。 | [unit](evidence/test-02/v7-unit.log) MonthlyScheduling、[flow](evidence/test-02/v7-flow.log) | 通过 |
| AC-17 · 不足两日或跨月 | 跳过临界开盘及单日月，选择下个合格月 | 比临界时点晚一分钟延后，剩一个合格日则跨月跨年。 | [unit](evidence/test-02/v7-unit.log) MonthlyScheduling | 通过 |
| AC-17 · 滚动开放 | 首期及其下一月可报，后续接续且无自动报名 | 到开盘时间滚动补下一期，不产生报名账户。 | [unit](evidence/test-02/v7-unit.log) MonthlyScheduling、[extra](evidence/test-02/v7-extra.log) Deadline | 通过 |
| AC-17 · 重启和漏排 | 月键唯一，无追溯，无可报时重新留足 48 小时 | 停机模拟跳至次年 5 月，未追补已过去月份，3 次重跑只增 5 月 13 日和 6 月 1 日两期。 | [flow](evidence/test-02/v7-flow.log)、[race](evidence/test-02/v7-race.log) | 通过 |
| AC-17 · 日历不足 | 缺口可见，不猜日期，恢复按实际时点排期 | 日历缺口不建假赛，修复后恢复，下一期异常时当期仍可报。 | [unit](evidence/test-02/v7-unit.log) TrackingRecovery、MonthlyScheduling | 通过 |
| AC-18 · 多场可报 | 可报按开始升序，每场信息完整，报名锁定所点场次 | 可报名场次按起日排列，跳转携带所选场次。 | [browser](evidence/test-02/v7-browser.log) 4.1、[boundary](evidence/test-02/v7-boundary.log) | 通过 |
| AC-18 · 确认报名 | 独立两户均空仓 100 万，锁定各自场次与版本 | 同策略可报两个独立赛事，初始空仓且各为 1,000,000.00 元。 | [flow](evidence/test-02/v7-flow.log)、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-18 · 截止和拒绝 | 分因拒绝，无孤立记录，不能自动改报 | 截止前预览、09:30 整提交被拒且零新增，重复报名和错误版本分别拒绝。 | [extra](evidence/test-02/v7-extra.log) Deadline、[unit](evidence/test-02/v7-unit.log) SeasonGuards、ForwardHTTP | 通过 |
| AC-18 · 自动开赛与收官 | 首日无旧信号，未齐显示结算中，共同日推进后冻结 | 首日处理及共同交易日发布通过，末日未齐显示结算中，补齐后冻结。 | [unit](evidence/test-02/v7-unit.log) Season、CommonDay、SeasonClosure | 通过 |
| AC-18 · 无有效选手 | 末日收盘分因关闭，无假排名或虚构日结 | 空场和全员退赛分别以 empty、all_withdrawn 结束，无虚假日期或排名。 | [unit](evidence/test-02/v7-unit.log) SeasonClosure | 通过 |
| AC-18 · 无场次与读取失败 | 分态提示，失败可重试，无过期报名入口 | 待排期、已结束、读取失败分别展示，无失效报名链接，失败可重试。 | [browser](evidence/test-02/v7-browser.log) 4.1、[boundary](evidence/test-02/v7-boundary.log) | 通过 |
| AC-19 · 权限隔离 | 入口隐藏且查询、预览、发布、核对均拒绝 | 签名缺失被拒，普通用户和撤权后管理操作被拒，其他管理员不能查询原键。 | [live](evidence/test-02/v7-live.log)、[extra](evidence/test-02/v7-extra.log) Publish | 通过 |
| AC-19 · 创建并发布 | 预览零写，发布一场立即可报，发布人及审计可查 | 预览无写入，确认后可报名，核对创建人、金额和一条审计。 | [unit](evidence/test-02/v7-unit.log) AdminSeason、[extra](evidence/test-02/v7-extra.log) Publish、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-19 · 独立排期 | 两个编号独立报名和出榜，月赛照常接续 | 同日起止的人工赛和月赛独立报名并分别出榜，月赛继续滚动。 | [flow](evidence/test-02/v7-flow.log)、[live](evidence/test-02/v7-live.log) | 通过 |
| AC-19 · 无效或重复 | 预览和确认均拒绝，无写入，保留有效输入，重复可定位 | 无效名称、日期、日历、提前量和额外资金字段未写入，重复预览及发布拒绝。 | [extra](evidence/test-02/v7-extra.log) Publish、[unit](evidence/test-02/v7-unit.log) AdminSeason | 通过 |
| AC-19 · 取消与不确定结果 | 取消与回滚无发布，未知查原键，至多一场一次成功审计 | 取消保留输入，审计异常时回滚，并发重试一场一审计，超时按原键查询。 | [extra](evidence/test-02/v7-extra.log) Publish、[browser](evidence/test-02/v7-browser.log) 4.2 | 通过 |

### 回归验证

- [后端](evidence/test-02/v7-unit.log) 69 项通过，[迁移](evidence/test-02/v7-migrate.log) 7 项单独复跑。[四轮竞态](evidence/test-02/v7-race.log) 共 44 次通过。[补充发布、截止和权限](evidence/test-02/v7-extra.log)三轮 9 次通过。[规模用例](evidence/test-02/v7-scale.log)覆盖 5,577 只标的、1 日和 250 日预热、恢复与租约预算。[go vet](evidence/test-02/v7-vet.log) 通过。
- [浏览器](evidence/test-02/v7-browser.log) 16 项，加 [12 个真实视口](evidence/test-02/v7-viewport.log)和 [3 项边界验证](evidence/test-02/v7-boundary.log)。窗口、容器、弹窗分别检查，未见页面横向溢出。回归[管理权限与重置](evidence/test-02/v7-frontend.log)、[社区网关](evidence/test-02/v7-neighbors.log)和[两库浏览器集成](evidence/test-02/v7-community.log)。社区补充命令第一次未传入脚本，保留[调度错误](evidence/test-02/v7-boards.log)，更正后[复验](evidence/test-02/v7-recheck-boards.log)覆盖作者、主题、公式、投票、删除、键盘和行情关联。
- [真实调度循环](evidence/test-02/v7-tick.log) 首轮人为持锁两秒，未建赛。下轮在启动后 60.555 秒观察到两期，轮询间隔 200 毫秒，随后取消成功。未将此观测解释为生产调度上限。

### 性能与并发

[统计表](evidence/test-02/performance.md)按毫秒列出三轮 p50 和 p95。[服务测量](evidence/test-02/load.log)在同一隔离数据库对比线上原查询与分页实现。[HTTP 测量](evidence/test-02/http.log)通过本机 HTTP、签名 gRPC 和 PostgreSQL 比较同一候选的兼容全量入口与分组入口，计至读完响应。旧入口使用相同可见性过滤，未运行生产二进制。两组测量分别预热，每轮 5 分钟，每 5 秒交替先后顺序，每个组合每轮 60 个样本。覆盖单用户及四用户并发，数据分别为空组、10 户、11 户和万条历史，每户 3 个结算日。

- 两套各 2,880 次列表测量均无请求失败，540 次并发调度调用未发现重复。万条历史的首屏从 1,809,015 字节降至 7,641 字节。单用户 HTTP p95 三轮从 825.16、360.32、361.27 毫秒降至 124.59、80.08、59.61 毫秒。
- 小列表增加分组计数和结算读取，延迟有上升。10 户单用户 p95 从 94.85、39.28、45.53 毫秒增至 125.26、62.87、47.35 毫秒。空组 p95 增加约 35 至 52 毫秒。每页固定两条数据 SQL，未逐户发 RPC。EXPLAIN ANALYZE BUFFERS 显示 10,000 条历史的计数扫描及至多 21 行的分页查询，最近结算走 forward_daily_pkey。建议上线观察小列表与计数的 p95，未设新生产阈值。
- [锁统计](evidence/test-02/lockstats.log)含同一临时库上并行的竞态和故障注入。10 毫秒门限记录 211 条等待、210 条随后获锁的日志，已记录的最长获锁耗时 385.88 毫秒，未记录死锁。两类日志不是逐条配对的追踪，未将差额推算为失败或成功。本机同时编译和执行回归，数值仅作同环境比较。

## 遗留风险及复验

- 本次测试覆盖修改路径和相邻主干行为，未跑全平台所有外部集成，也未用真实资金、真实账号、完整交易所日历或生产负载执行写入。测试环境的登录身份和上游由夹具提供。首次试合的预跑及失效记录见[首轮说明](evidence/test-01/trial.md)，未沿用旧验收或生产授权。
- [只读检查](evidence/test-02/calendar.log)显示 2027 年 1、2、3 月日历分别覆盖 31、28、31 个自然日，开市日分别为 20、14、23。模拟盘服务和 worker 已开启。生产切换前需重查日历、告警接收人、赛事管理员名单和月赛开关，当前没有为本项建赛或授予权限。只有实际开放时间确定后才能计算首个符合 48 小时条件的开盘。
- 后端先应用 0009_forward_tracking.sql，按 TD 排空旧写入与 worker，确认新实例权限与额度后再启用网页和月赛调度。验证两期、告警与首个交易日结算。已有个人移除后禁止直接退回忽略 removed_at 的版本。待发布前仍须复核远端、生产修订、备份和回滚条件。

## 整版清单与验证（retained-v2 生产交付）

两仓均为 dev，manual，目标见 [targets.json](releases/targets.json)。首次主干试合期间 add-community-boards 合入，曾与本项组成[第一轮候选](evidence/test-01/trial.md)。该项独立发布成功并归档后，原清单失效。最终从其已上线版本重新试合、冻结、分别导出、构建和测试。只包含本项，两仓对应同一需求，未引入额外依赖、撤销项或其他未合入变更。

- [生产与主干](evidence/test-02/baseline.log)、[冻结复核](evidence/test-02/freeze.log)和[交接复核](evidence/test-02/final.log)均与[社区交付回执](../archive/2027-01-01-add-community-boards/evidence/deploy-03/confirmed.log)一致。后端实装 c4e49443290cf80222bcc446f8daaf26d8737269，修订 boards-c4e49443-0101-03。主干只追加一次 OpenSpec 归档，逐仓排除 openspec 后应用差异为空，采用应用等价 P。前端实装 7d624ab0169e95398eae6de1acb94d8124d05836，修订 web-boards-7d624ab0-0101-03。
- 初次重试遇社区归档未释放，[原始返回](evidence/test-02/b-v6stage.out)保留。按新主干查[后端](evidence/test-02/b-v7status.out)和[前端](evidence/test-02/f-v7status.out)均无未决操作。仓库忙时等待锁释放后继续。无文本冲突，[后端 23 文件](evidence/test-02/b-v7diff.log)和[前端 11 文件](evidence/test-02/f-v7diff.log)暂存差异与评审逐字节相同。[试合回归](evidence/test-02/stage-regression.log)确认原有模拟盘、管理入口和社区网关兼容。
- 两仓分别比较最终 H 与首轮 H，前端树相同，后端仅 OpenSpec 归档变化。构建摘要与首轮一致。以下验证只绑定本轮 R、H 和独立导出。

### QuantLab · prod/quantlab.wang/backend

- P `981c99bf189d4f48ce815e49e3636b642f35dac4`，M `981c99bf189d4f48ce815e49e3636b642f35dac4`。
- D `d31ecca24af1397c0425de6a2261efa48165fc79`，S `3a38943ed5d4612360c683fb9d0d4b5c5a3c5851`，第 1 代，评审差异 `8008e13f8a66207df4a2e37eb21b62bc7cbec16f0ca261dd6295bc0b4e14087e`。
- [清单 R](evidence/test-02/b-v7freeze.out) `a5a253a21bcfb54d2731d4324ae841adef66b38b248993b1b5895aff2694e1d2`，候选 H `e22d0059df461601c1ad4e6ca3a92c6cfda3fb15`。
- 树 `09bb51c97686335105b8a35a3b2e233e35d57ec2`，P 到 H 差异 `8008e13f8a66207df4a2e37eb21b62bc7cbec16f0ca261dd6295bc0b4e14087e`。
- [测试运行](evidence/test-02/b-v7test.out) `3942a82486d243ffaa6faa3756184c7e` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2059/b-test`。
- [构建运行](evidence/test-02/b-v7build.out) `0ebe9b39c03f41c1a2945d3678f9934a` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2059/b-build`。

### QuantLab-FE · prod/quantlab.wang/web

- P `7d624ab0169e95398eae6de1acb94d8124d05836`，M `7d624ab0169e95398eae6de1acb94d8124d05836`。
- D `7259c8c1469c9649bce7efe3b765df0f7748489b`，S `35279d8552c447a24ee7ea234f5dcdbbe405e79d`，第 1 代，评审差异 `2c3755de46eab577d36d97ec2b07f546cddcbb935f74a4e43f4adfc145d9c2a3`。
- [清单 R](evidence/test-02/f-v7freeze.out) `cfe3589195ada3e27c2f31d424a42e2d3f475ae527c6a0b091b241cbbf380318`，候选 H `e5bc4e63e62432dfa48f2a7c9a0fc3b24fe6bceb`。
- 树 `73684a6d1bd3a9686ec32d3b0c1b82c816aaecf1`，P 到 H 差异 `2c3755de46eab577d36d97ec2b07f546cddcbb935f74a4e43f4adfc145d9c2a3`。
- [测试运行](evidence/test-02/f-v7test.out) `ee65f2a80eaa4805b2450eb04ef3b02d` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2059/f-test`。
- [构建运行](evidence/test-02/f-v7build.out) `3203ba2eb52b4480943a2b1d4b045ff0` 位于 `/Users/agoxq/.devflow/validation/forward-0101-2059/f-build`。

### 制品与依赖

[后端构建](evidence/test-02/v7-build-go.log)与[前端构建](evidence/test-02/v7-build-web.log)均通过，前端含 5 项 dist 浏览器用例及 9 项配置、历史、页面契约断言。npm 按同一锁文件分别[测试安装](evidence/test-02/v7-f-test-ci.log)与[构建安装](evidence/test-02/v7-f-build-ci.log)。仅保留本地制品，未上传。

| 文件 | SHA-256 |
|---|---|
| gateway | `8e0810fef9c3584cec762d4d987f840483bf92b53adc76ae1859c5cfff837f66` |
| backtest | `a921c64129f105fdd1f2d2497931481e58bb3082c83eada0e59e93ecd0a3223c` |
| 0009_forward_tracking.sql | `c262f7e85051c20b0cbcdf1fd3264f6b369fe3c63fb4731dfdd5b40bfd7ec344` |
| [dist 文件清单](evidence/test-02/dist.sha256) | `04542e6053c0e3e345a21817b16f096360f3dd5c28ef9eda4da32d649c893ce1` |
