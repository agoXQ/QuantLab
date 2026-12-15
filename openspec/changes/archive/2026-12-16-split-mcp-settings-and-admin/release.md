# 用户设置与独立后台生产发布

quantlab.wang 43.139.151.228:22，settings-cb25427-3f8b9b6-01。测试 1 与构建 2，确认来源见 review.md。
- B cb25427dad119fe34f129df2f98cbb56ddf779c4 SHA-256 8cc001b18f15f129de661c9c3d478539c96e0cee2abff3e3d90ddbb183a6a525，线上 MCP ccc897b8、Gateway 60e7fb81 与上次回执一致，映射含文档基线 ffd195babbfcc102dbd8311d9a0798086a7afe12。
- F 3f8b9b6c4ab80f411025f54e04367c1f58bdfb78 SHA-256 d0e4eb14fa48f22fe49f2bf261a62c5e091d539c9b3fce6ee20e49d8822de8fb，旧目录 quota-1b85da5-99e7a08-01 与入口 0b111b7b 对应 99e7a083bf18cf4f2f910c137dad9a6d70c0da20。
- 复拉 dev，持有安装、发布锁重读版本、核对在途命令及制品。备份两程序到 /opt/quantlab/backups/settings-cb25427-3f8b9b6-01/saved，保留原站与旧分包。只重启 MCP 与 Gateway，可能短暂断连。原子切换 Web，验证服务、个人与管理 API 未登录拒绝、健康、分页、静态分包。异常恢复原链接与二进制并复验。无库表、配置、管理员或额度调整。

## 生产回执

2026-12-16T01:37:40+08:00 SETTINGS_OK。执行锁内复查远端、生产摘要、在途状态和双仓门禁均通过。两进程 active 且与制品逐字节一致，静态站 107 个文件通过清单校验，原资源可访问。原站与二进制备份保留。服务健康、授权发现、仪表盘及股票分页通过。匿名个人额度、管理权限、查询与更新均 401。公网 Chromium 未登录访问 /settings/mcp、/admin、/admin/mcp 全部到 /login，未出现管理表单。个人与管理已登录路径在隔离环境验证，未登录真实账号。
- Gateway 3308fba6e8ee231fa2e7cd7eb7121bbe0ee01684eb1314ec9cf83e2fca9080b2
- MCP fa6cbec4bcdc640135b6b1d9261facb7d6ff1ad87009b0e963a66ca94e9d27ef
- /var/www/quantlab/releases/settings-cb25427-3f8b9b6-01/index.html 7ebea7c5db4f5bf513fdb5a939f7e8e6ac9d5a9a1b67dc067158398008f83574

已在发布锁内清理本批服务器目录 stage 64514:1310826 和上传副本 64514:1310821、64514:1310823，可用空间 16982835200 → 17152241664 字节。健康复查通过。保留测试与构建证据。封存后先同步两仓交付，再单独提交归档与正式规格。
