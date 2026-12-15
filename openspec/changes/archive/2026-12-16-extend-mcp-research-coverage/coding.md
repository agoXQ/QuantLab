# 7f20c6b
独立 PostgreSQL 与 sh /private/tmp/ql-coverage-1216/check.sh，红灯 red2。实现后 sh app/mcp/test-postgres.sh 日志 pg、finalpg，go test 受影响包及 go vet 通过。
- 2.1 交易所证明休市仍报 CALENDAR_GAP。增加开市日一致性与休市证据校验，撤销和缺失开市日反例仍拒绝。
- 2.2 options.universe 原返回 INVALID_INPUT，增加签名字段、冻结及回显检查。使用本机匹配动态库和 protoc 33.2 生成代码。验证排序、显式旅程、空值及重复拒绝。
- 2.3 持锁竞争超过一秒无响应。刷新行改 NOWAIT，验证锁冲突 503、正常轮换与事后重放撤销。
