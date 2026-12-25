## 背景与价值
策略用户在前端更新后看不到模拟盘，需要重新访问历史和创建入口。12 月 25 日生产 chart-51a8b11-5df1e93-01 的 index-BPnheGEk.js 有策略中心但无 /forward。前端 AppLayout.tsx 和 App.tsx 依赖 VITE_FORWARD_ENABLED，deploy/sync-web.sh 调用常规构建。后端两个服务和调度开关均开启。

## 变更能力与影响范围
新增 forward-release 生产交付保障。恢复 QuantLab-FE 现有入口并持续检查发布结果，核查存量数据。沿用 strategy-forward-tracking 和 strategy-forward-contest。无需改账本、策略规则或重启已停止的账户。
