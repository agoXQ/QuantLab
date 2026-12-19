# 2026-12-19 独立验收
QuantLab 32b2676、QuantLab-FE 3f12288，isolation.json 各 run 1 验收，基线校验后各 run 3 构建。run 2 未使用。各仓三份导出 commit、tree、diff 摘要一致。Go 1.25、PostgreSQL 16 临时库、Node 26、Chrome。
## 必要检查
- AC-1.1、1.2、1.3、1.5。npm ci --offline --ignore-scripts，Vite 5196，node --test scripts/screen-date.browser.mjs。固定上海周日、洛杉矶周六，默认周五，开市取当天。节假日、周末及未来灰显，换月保持，非法输入禁提交，非法链接为空，日历失败重试可恢复，均符合预期。
- AC-1.4。1440 和 390 宽度执行后改选周四，实际点击行情请求仍为周五。另对生产构建本地 preview 5198 用 /tmp/ql-date-strategy.mjs 注入策略版本，核对公式、口径、行情请求，两端通过。行情为模拟请求，未验证用户私有证券数据。
- AC-1.6、1.7、1.8。FORMULA_PUBLICATION_TEST_DSN 指向临时库。go test -json -count=1 ./app/formula/... 和 go vet ./app/formula/...。716 个测试及子测试通过，0 失败，8 个未配置专项库的非本次用例跳过。HTTP 测试与临时表联合覆盖空值、连续休市、历史开市、显式休市、跨时区、缺日历、未来及格式错误。无效请求未调用筛选。后端明确拒绝后前端清空失效日期。生产日历仅返回已收录日期，周末缺行走 503，明确关闭走 400，均不计算。
- npm run lint、npm run build、npm run test:formula、node --test scripts/research.test.mjs scripts/formula-availability.test.mjs（5 项）、发布脚本语法、Linux amd64 Formula 构建通过。证据 /tmp/ql-date-{tests.jsonl,ui,preview-results,unit2,full-lint,web-build,manifest}。
## 范围外回归
额外运行 scripts/formula-profile.browser.mjs 失败，原版 fb1c35c 同样在策略编辑页旧标题「编辑策略」超时，未到选股步骤（/tmp/ql-date-old）。策略编辑器和回测全链路未验收，不计通过。选股路径已独立复验。未改动策略编辑页。
