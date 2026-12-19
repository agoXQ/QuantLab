# 2026-12-19 选股交易日
## 1.1
QuantLab 32b2676。临时 PostgreSQL 16，go test ./app/formula/{interfaces/http,infrastructure/dataport} -run TestScreenTradingDate -count=1。初次缺 formula 字段，修正夹具后，周六、跨上海午夜、未来、缺记录均 200 并执行，省略日期使用 12 月 19 日，数据库缺日历读取器。增加按日期检查与最近开市日查询，仅作用于 Screen HTTP。显式时间保留原时刻。go test -count=1 ./app/formula/... 和 go vet ./app/formula/... 通过，见 /tmp/ql-date-reg。
## 1.2
QuantLab-FE 3f12288。node --test scripts/screen-date.browser.mjs，Chrome，固定上海周日洛杉矶周六。修正浏览器路径后两个视口默认错误显示 01-04，期望 01-03。接入市场日历，按上海日缓存所有可用月份（市场支持省略起始边界，避免切月乱序及历史截断），禁选和提交保护，保留裸错误原因。失败重试及服务端拦截回归通过。tsc -b 和变更源码 eslint 通过。
## 1.3
同一浏览器用例先断言执行起点，修复前周五条件失败，见 /tmp/ql-date-fe-red。复用 executed.date，无需改动已有结果链接。首次移动端定位未展开更多信息，修正为实际展开点击，两个视口改选周四后查看上次行情仍请求周五，见 /tmp/ql-date-fe2。
