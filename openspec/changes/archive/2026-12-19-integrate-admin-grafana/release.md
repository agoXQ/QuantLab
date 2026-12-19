# 发布准备记录

2026-12-19 未发布。双仓工作树干净。

- QuantLab 验收提交 90a856d13fc3d4492ec328e430f36034840605f5，已同步核对 origin/dev 337a1554a129148225dbf2c1bc0b5fdb0e913b7d，候选包含该基线。
- QuantLab-FE 验收提交 fb1c35c42feaa26a52ed229d7e3c0ae823994ecc，已同步核对 origin/dev 8516a1606b5404503cf7f732976c1d110ba9585e，候选包含该基线。

双仓 prepare-release 返回 unknown or changed baseline，缺少实测生产提交，不能据此认定线上已变更。暂停发布，未操作生产。下一步核实线上版本、授权范围、独立域名证书和代理来源，复核交付制品、备份与回滚。若候选变化，重新测试与验收。

## 2026-12-19 生产核查
用户授权见 review.md。规格主仓、前端主仓和双工作树 fetch 前后 dev 不变，分别为上列 337a155 和 8516a16。两仓候选均包含对应 dev。主仓未提交工作不进入制品。
- Gateway 进程与磁盘 SHA-256 同为 e7cf3b03de32bb844d624d364f677879bc1276dbc0a7d04635986d842c36c668，命中上次 80666718edb0013e6d27f524095cf15c561a9c55 回执。直接传此提交时绑定检查拒绝。复核至 337a155 仅增加上次 OpenSpec 归档，排除 openspec 后完整 Git 差异为零。线上 compose.yaml 和 overview.json 与基线逐字节一致，故实测部署内容等价映射到 337a1554a129148225dbf2c1bc0b5fdb0e913b7d，未改动绑定。
- Web 当前链接 /var/www/quantlab/releases/admin-8066671-8516a16-01，入口 a23440bfb4b719128f69d0a944b61f533e233c50873be33c49940a418ba4e7d7 对应上次 8516a1606b5404503cf7f732976c1d110ba9585e。
- 单实例 Gateway，当前额度管理员与 ops 名单一致，仅 1 人。Grafana 13.4.0 健康，仅回环 13000，主站证书无子域，阿里云两台权威 DNS 均返回 NXDOMAIN。未授权其他人。

## 联合发布计划 grafana-90a856d-fb1c35c-01
目标 quantlab.wang 43.139.151.228，Ubuntu 22.04 amd64。2026-12-19 首轮 check-baseline 双仓 old/dev/reviewed 与前述 dev 相同，候选包含基线。复用验收 run 2 完整制品，上传后重验字节。无业务库迁移，不发布其他服务。
- gateway.tgz 88e72428bcf1e492242d5b18d8cd0bc6888410f92052f43aa03a49e9ae85204b，程序 4a722ff50d16bbe1d8d1bcde739090a1bf8fbc4c6a18f87213c28431d6a309eb。
- web.tgz 59d61ed3d53501bb635412ff8a933a872b2d2904b2c232d4c1feda2241a5b85b，入口 fb72445c0d8709f9820fac006b93e3922656dd8ff0b4b3a190fc0a8cbf6778fd。
- 持有 install 与 release 双锁后重查 dev 和线上摘要。备份并核对旧 Gateway、配置、Nginx、旧链接，保留旧目录和分包。第一阶段关闭原生开关，仅短暂重启 Gateway、探测并原子切换 Web，核验 API 和静态资源。失败仅当仍为本次版本时恢复已验证备份、回切链接并复验。
- 第二阶段需 grafana.quantlab.wang 解析与独立证书、代理来源及名单再核实，备份 Grafana 数据和配置并验证恢复后配置专属组织、Nginx 和开关。失败停子域并恢复原通道，保留新看板。未完成前不记整体发布成功。

## 生产执行结果

2026-12-19T12:54:08+08:00 DEPLOYED QuantLab grafana-90a856d-fb1c35c-01

2026-12-19T12:54:08+08:00 DEPLOYED QuantLab-FE grafana-90a856d-fb1c35c-01

用户添加记录后，dns13 与 dns14 均解析 grafana.quantlab.wang 到 43.139.151.228。取得 /run/quantlab-install.lock、/run/quantlab-release.lock，锁内 check-baseline 的 old/dev/reviewed 同上，生产检查均通过。生产备份 /opt/quantlab/backups/grafana-90a856d-fb1c35c-01 包含旧程序、原链接、配置与 SQLite 一致性副本。旧 dashboard 表为空，实际看板在 resource，恢复至内存后完整性及四个看板校验通过。程序、配置、备份摘要复核成功。

- 安装 Certbot，独立站点使用 webroot，证书有效到 2027-03-19 UTC，timer 已启用，续期后先检查再重载 Nginx。未改主站证书。两份 run 2 包摘要一致，110 个 Web 文件与本地构建清单一致，归档带入的 114 个 macOS 元数据文件已移出站点。旧分包保留。
- 采用 Grafana Auth Proxy，由运行中的 Gateway 复查额度管理员和运维资格，单独设置当前一名管理员，不自动扩展。备份后创建专属组织和唯一 Editor，复查无其他组织成员资格及服务器管理权。只重建 Grafana，另设 Gateway systemd drop-in 后一次重启并加载子域站点，再原子切换 /var/www/quantlab/current 至 /var/www/quantlab/releases/grafana-90a856d-fb1c35c-01。原服务及旧目录保留，未回切。后续重建 Grafana 须使用 /opt/quantlab/logging 下 compose.yaml 与 grafana-admin/compose.yaml，QL_GRAFANA_PROXY_IP 使用重核后的回环代理容器侧来源，当前为 172.20.0.1。仅回环监听 13000、18081。
- 生产验证命令返回成功。Gateway 运行和磁盘、Web 入口摘要均与计划一致。nginx -t、/healthz、dashboard/metrics、前端 verify-web.sh、主机和外部 TLS、8 项新旧静态资源内容和 MIME 正常。Chromium 五个管理深链均回到登录，未出现 JS 异常。未登录看板、API、签票和伪造身份头均 401，无效兑换 410。原组织管理通道、四个预置看板、三条告警正常。新组织四个看板及预置属性核验，Loki 与 Prometheus 原生健康检查均 OK。未使用真实管理员登录或改写生产看板，已登录的完整流程在隔离栈验证。旧标签页兼容按旧资源字节核实。Grafana 启动提示空 plugins 目录缺失，已补目录。11 个无关失败作业均早于发布，未触碰。
- 锁内验证后释放双锁，发布后复拉 dev 未变。计划先按上述候选快进两仓 dev，再单独提交归档及两份正式规格并复核远端。
