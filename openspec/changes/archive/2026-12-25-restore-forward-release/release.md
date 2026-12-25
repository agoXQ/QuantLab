## 版本与目标环境
QuantLab-FE 6342eac9c87be9e91987e3c58b6c0b69b733ef1b，生产 root@43.139.151.228:22 对应 http://43.139.151.228。旧 /var/www/quantlab/releases/chart-51a8b11-5df1e93-01，首页公网和服务器 038fcc5f9cfe5c494cf32294a5fc2c6b7c663346b0d14095d26c4b64e9359c0c。生产前端 5df1e93801714afb33a43c0be276cdb0a2dd8432，主仓 1112ebf7438a46c666620f98e6a54dd2c1d243a8，导出前及发布准备 fetch 和 check-baseline 新旧相同。制品 80ec2cc3108e0629993bcc6b59826071d1204ad169f4efb70bcc4f7ed895e81d。
## 发布步骤及回滚条件
forward-restore-6342eac-01。Nginx 配置正常，14G 可用。持有 install 和 release 锁重查两仓及生产版本，核实旧站与历史。按 sync-web 流程发布已验收压缩包，避免重编。校验摘要与静态清单后保留旧 assets，原子切换。核验健康、公共入口、旧标签、匿名跳转及历史。失败且仍指向本次时原子回切旧目录，复核首页、健康与历史，原站仍缺入口。保留两版本。无后端或数据写入。
## 授权记录
见 review.md 用户指定 5df1e93 和测试通过即直接上线的决定，本次范围仅前端。
## 执行结果与冒烟验证
2026-12-25 23:19:08 CST DEPLOYED forward-restore-6342eac-01 6342eac9c87be9e91987e3c58b6c0b69b733ef1b。暂存时忽略 macOS xattr，未切换前旧标签探针使用了登录侧栏，等待中止。只读确认仍是旧版本且健康。更正为访客策略广场入口，重新持双锁核实 check-baseline、production、旧版本、制品、历史与 Nginx 后首次切换。各次主仓 1112ebf7438a46c666620f98e6a54dd2c1d243a8 前端 5df1e93801714afb33a43c0be276cdb0a2dd8432 未变。
current=/var/www/quantlab/releases/forward-restore-6342eac-01。备份 /opt/quantlab/backups/forward-restore-6342eac-01/previous 指向完整保留的旧版本。112 文件 SHA256 通过。公网首页 f6ea46fc60959732103df59ea8455da1b61ae269ba0a70c66f102a226c3c5fd0。verify-web、健康 JSON、匿名登录跳转、公开赛场刷新及赛季 API、旧标签页从排行榜进入策略广场、懒加载和 MIME 均通过。未用生产身份登录或写账户。前后只读汇总及内容摘要 cmp 相同，原 stopped 账户 1 快照、5 委托、2 成交、三日净值不变。无回切。
计划先快进前端 dev 到 6342eac9c87be9e91987e3c58b6c0b69b733ef1b，再单独推送本次归档和正式规范到主仓 dev。
