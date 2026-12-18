## Why
六年任务提交独立核验超过一分钟，内部反向代理默认读取时限导致中断。模板应与实际核验的生产配置一致。
## What Changes
仅对两个长请求增加 180 秒读取时限。
## Capabilities
### New Capabilities
- mcp-history-proxy
## Impact
生产部署模板和验证脚本。
