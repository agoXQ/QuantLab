## 版本与目标环境
QuantLab-FE 67ff6270dd632b700a852114cc415766ebc8c9c9，测试 3、构建 4。原生产 root@43.139.151.228:22，http://43.139.151.228。仅 Web。发布尝试 training-67ff627-c07c9d1e-01。制品 training-dist.tar.gz SHA-256 c07c9d1e0f103e973b3f13215373a69e58a3473716063c73fcbed01844967480。清单 evidence/generation-2/manifest2 共 76 项。
## 发布步骤及回滚条件
重新抓取 origin/dev 为 c2ff969。原站 /var/www/quantlab/releases/web-20261214T141849Z-24969 匹配 75 项清单，对应 a6a41cb5be2688d5a85272e0797e4d4b3e888a07。Nginx 配置正常、可用 11G，公网及本机 healthz 正常。使用 sync-web 的精确制品流程，跳过重建，保留旧资源。远端互斥锁中重验原站、备份校验、解包核对清单、复读链接并原子切换。若入口或资源验证失败且仍指向本次目录，切回原目录并复验。链接已变化则停止。
## 授权记录
用户对“是否确认验收新版，并立即发布至原生产环境 43.139.151.228？”回复“确认”，仅限第二代前端 67ff627、构建 4、制品 c07c9d1e。
## 执行结果与冒烟验证
已执行。验证首页、训练、策略、回测、网关健康、旧标签页、资源 MIME、桌面和手机训练交互。浏览器拦截业务 API，避免向生产账户下单。

2026-12-14 23:25:06 上海时间，已发布 /var/www/quantlab/releases/training-67ff627-c07c9d1e-01。原目录完整保留。备份 /opt/quantlab/backups/training-67ff627-c07c9d1e-01/previous.tgz 与旧站逐项比较通过，SHA-256 eba7eb7cb197fdf417caa1f4c911a4577f6f5d521a08aaa94b944315d002d316。解包时 GNU tar 忽略 macOS provenance 扩展属性，站点 76/76 文件摘要一致。未回切，未更新后端或数据库。
公网五个路径均通过，healthz 返回 ok，匿名会话接口按预期 401。入口和训练 JS/CSS、市场宽度、研究中心五个公网文件与清单相符。旧标签页切换到训练成功，旧分包返回 200 application/javascript。Chromium 桌面 1366 和手机 390 加载生产静态资源、直接刷新、委托、撤单、异常推进恢复及复盘通过，业务接口使用夹具，未写生产账户。证据见 evidence/production。
