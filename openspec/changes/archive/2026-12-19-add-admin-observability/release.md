## 版本与目标环境
2026-12-19，admin-8066671-8516a16-01，quantlab.wang 43.139.151.228:22。仅联合更新 Gateway、私网适配器与 Web。主仓本地已有未提交内容，交付隔离工作树。双仓测试运行 1，本机运行 2 保留，生产运行 3 另导出相同提交和树。准备阶段四个目录及两份 check-baseline 均复拉，旧 dev、新 dev、核实基线三者相同，均为对应候选的祖先。
- B 9731c28d7eef989c160199e0ea6430a443580000 → 80666718edb0013e6d27f524095cf15c561a9c55。实测运行进程及磁盘摘要 3308fba6e8ee231fa2e7cd7eb7121bbe0ee01684eb1314ec9cf83e2fca9080b2 与 12-16 settings 发布回执一致，cb25427 已合入且至基线 app/gateway 无差异，线上日志 compose 和 alloy 配置与基线逐字节一致。Linux amd64 包 c60b736406735dad4fb611c3c5ef6935fe2c93758e8ff85e417b6b44e4ea8fd3，Gateway e7cf3b03de32bb844d624d364f677879bc1276dbc0a7d04635986d842c36c668。适配器使用静态交叉编译与原 Dockerfile 同一 scratch 运行层，不发布端口。
- F 3f8b9b6c4ab80f411025f54e04367c1f58bdfb78 → 8516a1606b5404503cf7f732976c1d110ba9585e。旧链接 /var/www/quantlab/releases/settings-cb25427-3f8b9b6-01 入口 7ebea7c5db4f5bf513fdb5a939f7e8e6ac9d5a9a1b67dc067158398008f83574 与回执一致。生产包 90dcdf5f94c4decc656992aec405199c457809e4208b44f48552cf4fa6856453，109 文件与本机已验收 dist 相同。

## 发布步骤及回滚条件
生产执行前重新同步。持有 /run/quantlab-install.lock 与 /run/quantlab-release.lock，重查候选、线上摘要、镜像占用、系统服务与空间，接收和校验两个制品。备份 /opt/quantlab/backups/admin-8066671-8516a16-01，保存旧程序、配置、当前链接并比较，保留旧前端及分包。新增专用组与 tmpfiles 目录，启动 logging 内网 ops-query，通过只读探针后仅重启 Gateway（短暂中断），核实健康、匿名拒绝、主业务与告警，原子切换 Web。核实 Nginx、资源、深链、历史资源和 API。无数据库迁移、无数据写入或定时任务调整。异常停止，若仍为本次版本，回切链接、移出本次 drop-in、恢复原程序和服务并复核，停用本次新增适配器，保留证据。

## 授权记录
用户原文及指定权限见 review.md，双仓验收与生产分别按实际 scope 登记。仅将当前额度管理员的已核实 ID 单独赋予运维查看资格。未授权其他账号。

## 执行结果与冒烟验证
2026-12-19T03:08:43+08:00 DEPLOYED，admin-8066671-8516a16-01 退出 0。执行前及双锁内两轮复拉 dev 均与准备阶段相同，门禁通过，生产程序、配置和链接重读一致，两个包及内部清单均复核。旧程序、配置和旧链接信息已备份至 /opt/quantlab/backups/admin-8066671-8516a16-01，既有 Web 保留。只读进程 9f6c1cf4f56a8aac53fec0d6729a8e222766b56a2b7cacbedfbbcc2844617f71，根文件系统只读，无发布端口。套接字 0660，Gateway 获独立附加组，进程查看名单等于当前唯一额度管理员。未改额度、数据库或其他组件。

03:08:33 Gateway 启动，实测摘要与上方新制品一致，重启计数 0，启动后无 err 日志，12 个业务单元 active。两次适配器探针均四区 ok，关键字 /api/ 命中 12 条，仅核对数量与匹配。新站 /var/www/quantlab/releases/admin-8066671-8516a16-01，入口 a23440bfb4b719128f69d0a944b61f533e233c50873be33c49940a418ba4e7d7，109 文件校验通过。nginx -t、健康、dashboard/metrics、全站基础路由和 HTTPS 新旧 JS/CSS 10 项验证成功。Gateway 与公网匿名探测及数据读取均 401，原额度权限接口公网 401，本机 HTTP 原有 403 未改动。Chromium 直达四个管理路由均跳登录，无管理内容。未使用真实用户凭据，也未在生产保持旧标签页跨切换，旧资源按发布前入口清单验证。无回切。

部署后复拉无变化。计划先快进双仓 dev 至上述两个提交，随后独立推送规格与归档并验证，保留工作树。
