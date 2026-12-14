# 研究工作流联合发布准备 · 2026-12-14

**产品验收已通过，已在本机生成候选包。尚未推送、上传或部署。** 目标主机、维护窗口、回滚授权待明确。生产授权须对应两仓版本、环境、实际制品和执行范围。

## 候选版本

| 仓库 | dev 分支构建提交 | 改动 |
|---|---|---|
| QuantLab | c307351a14765e41d23d53abd02670ec838e9d28 | 排行榜依赖缺失时列表返回 HTTP 503 和业务码 50006，补充 handler 测试 |
| QuantLab-FE | c2ff96974273a7ff95c1f28d95ba154c59ae2bb0 | 工作台、策略编辑器、公式选股、共享交互与回归测试 |

使用 git archive 提取上述提交，分别核对 [后端](evidence/QuantLab.sha256) 和 [前端](evidence/QuantLab-FE.sha256) 受验收文件。排除工作区中的形态选股、流程工具、缓存及其他未提交改动。后续主仓仅追加交付文档。构建必须固定上述提交，避免直接使用混合工作区。

## 本地验证

- 主仓 OpenSpec 严格校验和双仓 prepare-release 通过。后端及前端发布与验证脚本通过 bash -n。Go 1.25.0，Node 24.11.1，npm 11.6.2，Python 3.9.6，bsdtar 3.5.3。
- 网关 go test ./app/gateway/interfaces/handler -count=1 通过。首次沙箱无法写 Go 缓存，允许本地缓存后复跑成功。前端隔离 npm ci、npm run lint、npm run test:formula（3/3）、研究单测（2/2）、npm run build 通过。
- 本地执行 scripts/deploy-production.sh --prepare-only，目标 Ubuntu 22.04+ x86_64。私有包 candidate.tar.gz 位于本机临时目录 /private/tmp/quantlab-research.I1d2v0WD，目录 700、文件 600，245585467 字节。包内含服务令牌，禁止提交、公开分发或写入日志。临时目录可能被系统清理，交付前复核。
- 包 SHA-256 为 `f018c8e3b54deef92f548fa963e8eb2be6d94bc019e4a217249d55b44de775ad`。已验证 15 个 Linux amd64 ELF 可执行文件和 69 个静态文件，包内 Web 与 dist 逐项一致。静态文件使用 /api/v1，未检出本地 API 地址或打包令牌。[文件清单](evidence/release.sha256) 的 SHA-256 为 `364430558ee677608ab618313c4c4d6e2402a9d0f1434f1c6e97505ae5c4ab55`。

- 本机使用 Vite preview 预览上述 dist，7 条路由及入口 JS/CSS 状态和 MIME 通过，Chromium [21 项验收](evidence/preview.log) 通过，使用模拟 API。未连接生产服务器。

## 生产前置条件（均未执行）

1. 确认目标服务器、实际运行版本与候选之间的完整差异、受影响服务和可接受的中断窗口。联合脚本会更新系统依赖、容器配置、服务及 Web，暂停行情同步，逐个重启 12 个服务。窗口内存在短暂不可用风险，时长待环境实测。现有独立 Web 路径无法交付网关修复。若只授权网关和 Web，须先审查受限发布路径。
2. 生产脚本默认重新构建。若授权绑定本包哈希，须先明确可复用同包且上传前可校验的路径。重建产生不同摘要时重新核对制品和授权。仅在明确授权后对双仓执行 production 检查，任何一仓未通过即停止。
3. 检查 Ubuntu、磁盘、内存、任务锁、同步与维护作业，繁忙时等待。记录健康响应、5xx、延迟、RPC 和数据库连接基线，保存 systemd 单元、timer 启用与运行状态、旧二进制、配置、Nginx 配置及 current 实际链接。评估覆盖默认站点和旧标签页加载旧分包的风险，提前确保旧资源可访问。
4. 本次无新增数据库迁移，无新 API 依赖。核对生产待执行迁移与旧版本兼容性。先备份数据库并核对时间点、校验和、可读性，在隔离库验证可恢复后再放行。核实基础设施后按安装脚本顺序启动 market、formula、strategy、backtest、training、user、community、notification、ranking、portfolio、billing，最后 gateway。检查服务启动时的迁移日志，确认 RPC、网关正常后再切换 Web。联合发布只切换一次，不再执行 sync-web.sh。

## 验证与回滚

- 检查各单元、端口、journal、定时任务恢复及 /healthz 响应体，确认 /api/v1/dashboard/metrics 返回 code=0 和 today_backtests。运行前端 verify-web.sh，验证首页、训练、策略和回测，刷新三页深链，检查资源 MIME、旧标签页、公式结果、草稿恢复及排行榜降级。真实排行榜、真机及线上旧标签页尚未验证。
- 任何健康检查失败、迁移报错、白屏、资源缺失、错误率或延迟明显恶化时停止扩大范围。留存脱敏日志，核实 current 指向本次版本且旧目录完整后，在授权范围内原子回切旧链接。若指向第三方版本则停止协调。确认数据兼容后恢复旧二进制、配置和单元，按依赖顺序重启并比对 timer，复验上列检查。不得清空浏览器草稿、删除数据库卷或自动逆转迁移。数据恢复需要单独核实时间点与授权。
- 生产成功并完成两仓验证后才记录实际制品、smoke 和状态。双仓 archive 检查均通过后再归档。
