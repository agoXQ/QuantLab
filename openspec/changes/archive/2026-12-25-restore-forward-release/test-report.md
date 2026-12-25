## 环境与版本
2026-12-25 QuantLab-FE 6342eac9c87be9e91987e3c58b6c0b69b733ef1b，树 36b6b088a88aba740ec912249979ecfb4fdcfbff，第 1 代导出 run 1 测试、2 构建。Node 24.11.1 npm 11.6.2 Chromium Playwright 1.61.0，均 npm ci --offline --no-audit --no-fund。锁摘要见 gates.json。
## AC、场景、命令、预期、实测、结论与证据
- AC-1 历史核对。生产只读核对基线 stopped、1 快照、5 委托、2 成交、12 月 22–24 日，比较器通过原值、新增、缺日、内容变动和删除测试。发布前后另行比较。
- AC-2 入口恢复。两次 npm run build 各 4/4，含桌面移动导航、已停止历史刷新及成交、策略创建版本、访客跳转、公开赛刷新与隐私。仅夹具执行创建和停止。
- AC-3 常规发布与缺失入口。node --test scripts/forward-*.test.mjs 9/9，包括错误开关、空 200 拒绝、隔离回切。路由移除反例见 coding.md。npm run lint、npm run test:formula 3/3、两个发布脚本 bash -n 通过。构建各 21.60、21.22 秒，112 文件 diff -qr 一致，入口资源齐全，使用 /api/v1，无开发地址和私钥标记。制品 web.tar.gz SHA256 80ec2cc3108e0629993bcc6b59826071d1204ad169f4efb70bcc4f7ed895e81d。清单见 web.sha256。
## 遗留风险及复验
生产仅匿名浏览器及只读汇总，不使用实际用户身份。生产冒烟、旧资源和历史前后比较见发布回执。日志 /private/tmp/ql-forward-fix-1225/test1、build2、lint。
