# 个人设置和独立后台

1.1 TestMyQuota 预期匿名 401，初始 404。增加个人 GET 与 mTLS GetMyQuota，按登录主体取额度，重用只读账本查询。TestMyQuota、TestPersonalQuota、TestResearchDailyShared 覆盖伪造标识、停用、隔离、默认和实际占用。Go test 和 vet 及临时 PostgreSQL 集成通过。
1.2 settings isolates 初始等待旧链接跳转超时，整合为设置页签和独立日额度卡片。原主区域背景透明断言失败，修复后补测低额度、用尽、503 不显示假零。浏览器与真实 Gateway 隔离用例通过。
1.3 admin finds 初始无后台链接。独立后台检查管理能力，确认后加载管理组件。手机截图复查修正独立页面背景。360px 管理员操作及普通用户直达两个路径拒绝通过。lint、tsc、8 项浏览器测试和带 Chromium 的 sh app/mcp/test-postgres.sh 通过。
