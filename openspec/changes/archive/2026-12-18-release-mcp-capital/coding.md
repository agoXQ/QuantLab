# 两服务实现记录
2026-12-18，基于 4995614，仅修改本金签名传递、工具契约与相关测试。协议以 protoc 33.2 和 protoc-gen-go v1.36.11 生成，系统编译器依赖缺失未计入失败证据。

1.1 TestCapitalSchema 原契约拒绝 additional property。为 Schema 增加金额，保留原始 JSON，按分校验边界，使用私有协议可选字段。
1.2 旧调用链 TestResearchRun 对显式本金返回 INVALID_OPTIONS。回测端使用签名内分值生成配置与摘要，MCP 拒绝错误来源和金额。签名测试覆盖金额更改与移除，回显用旧端响应形状模拟。
1.3 上述预检失败无法提交十万元任务。沿用已有任务、报告和幂等路径，仅从实际配置读取本金。增加任务金额与报告断言。
1.4 走查全量安装脚本会涉及范围外服务，无法满足两服务回退。改为独立二进制，先停入口，核实无在途操作，再恢复回测和入口。基线重建两个摘要与生产进程逐字节相符。只读检查发现两条 dispatch 均属已完成任务，无有效租约及到期项，无未消费有效预检。
 
回归命令 go test ./app/mcp/contracts ./app/mcp/interfaces/transport ./app/backtest/internal/server 与 sh app/mcp/test-postgres.sh 通过，包含 TestResearchRun、TestResearchUpgrade。独立交付回归需继续核对候选包和恢复副本。
