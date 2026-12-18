# 单表迁移和 Backtest 更新
dev 385ca57306de260235c5ade77d13053b24b59e8d，生产 Backtest df6c758fe741d5c52be2671700bf8f1f5e6a5616，候选 d30ef2c58e05fa8ffdf750cdc71d1393f7f9e03c。保留原卷、数据库备份和旧文件。复核历史回执 prepare-postgres-cutover-controls/post-acceptance.md 中行情库 65/65 已演练，非当前整库恢复点；不做整卷替换。生产使用原集群原镜像，Compose 原文件与基线一致，保留线上有差异的 install.sh，不以仓库脚本覆盖，主机标记供后续部署。回退 SQL 和路径见 deploy/production/market-space/README.md。
持双锁复查远端和生产摘要、空闲、镜像/挂载/系统ID。主盘约9.56GiB，以空间迁移独立准入9GiB、目标盘45GB，监测5GiB取消，切应用前恢复原有发布门槛。先创建扩容盘新目录，容器切换检查后才创建表空间。挂载前失败恢复原 Compose，搬迁异常先确认提交状态。表及三索引事务内全行摘要一致才提交。持久化聚合只读使用，冻结提交复查。应用健康异常撤回配置恢复旧程序，表空间不解绑。
{"backtest":"1fc5af2416e84f8c25da9ecace31d68a7c9a93d9b74bd292021027aaa76bf5bd","compose.yml":"5e123f7bccd795c0ae21b50aa87d95b0342aad94a7fe9f58b5ac8d46098cea32","install.sh":"d2842cc06e0ec86b71ad0a3f79abb7aa4e74c0f3df7b21b75cede2751375173d","move.sql":"4cf34c3cf42b48c0953ae16edc8e5173088dd0cf77eea3c8660e29d99eb97716","pack.sql":"889ef229dded97326b1ab788374ec8de053f0a4b966e8e78d7fa1c4a75c2975f","probe":"ce5bedd933756bfb38ac5eefbe77e04c5195a3974cf5e65c7622177cdf2a76fa","retired.gz":"c7d3e805848a2c946881468a70ff396ca57b49c26a8a9fa781e76f3601067942","deploy.tgz":"5e1062ab07607c03ffaec4535287fe9d396688dcf743567d8de6823c8259c593"}
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 COPYFILE_DISABLE=1;mkdir bin;go build -trimpath -o bin/backtest ./app/backtest;go test -c -trimpath -o bin/probe ./app/backtest/internal/svc;python3 -B scripts/market-data/add_bse_halt.py /private/tmp/ql-cap.BZip5VzD;cp /private/tmp/ql-cap.BZip5VzD/retired.gz bin/;test "$(shasum -a 256 bin/retired.gz|cut -d' ' -f1)" = c7d3e805848a2c946881468a70ff396ca57b49c26a8a9fa781e76f3601067942;python3 deploy/production/market-space/guard.py >bin/compose.yml;cp deploy/production/market-space/{move,pack}.sql bin/;cp deploy/production/install.sh bin/install.sh;tar --no-xattrs -czf deploy.tgz -C bin backtest probe retired.gz compose.yml move.sql pack.sql install.sh

## capacity-d30ef2c-01
2026-12-18 持发布和安装双锁，复核 Git dev 基线和制品。21:32:48 至 21:32:57 原镜像原卷容器重建及检查，21:41:46 事务核对后提交，原集群系统 ID 不变。53429184 行哈希和 -31191994654679550726446，迁出表/三索引及 TOAST。系统盘可用 10250067968→24147341312 字节，扩容盘剩余约57.77 GiB。原有备份未触碰，当前集群的后续物理恢复须带独立表空间。21:42:33 聚合5685条就绪。Backtest 21:42:36 停止、21:42:39 验证通过。
六年启动预热52.815秒，重算最高94.167秒，命中54至284毫秒，未稳定达到50秒。市场宽度任务 21:32:49 因重启中断，重试复现21:11已有历史修订冲突，未放松校验。00:10 图表历史任务因同步互斥退出。服务主进程、PG、MCP正常。920641补单源停牌，其余14只北交所103日及688766一天保留排除。原价、零回收假设，未消除全部缺口。
AC-04 截止2026-12-19 00:25，六份报告均完成。日快照12271，同一池5727含206目标退市股，1455日，10万元，回撤独立复算一致。逐笔委托成交关键字段摘要46=43及48=44，V2 曲线相同，V4 在20250715差1e-11元，按分无差别。
任务/策略/版本/总收益/回撤/成交数
45/10/14/-0.945034/0.962178/2870
46/11/15/-0.732689/0.790196/1713
47/12/16/-0.740752/0.781302/1715
48/13/17/-0.666406/0.670069/1918
49/14/18/-0.674737/0.686667/1815
50/15/19/-0.494429/0.535979/1772
迁移前、迁移后、六任务后原有记录摘要一致。
job|44|03495e5f04992a6624d7cd70e2626496
report|38|047f8eb8cad9d70905332ace5310b66c
trade|19275|3ba7990df79d8848132d8894571d87ab
