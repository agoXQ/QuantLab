# Grafana 独立入口

本目录只提供可选配置。默认不启用。使用单实例 Gateway，内存会话在重启后失效。原生 Editor 可直接读取 Loki、Prometheus，编辑共享看板。原运维和额度名单都不自动授权。

## 验证和启用条件

1. 先审查域名 grafana.quantlab.wang 的 DNS、TLS、主站 CSP 的 frame-src、connect-src、form-action 及主站 Cookie 的域范围。保持 13000 和 18081 仅本机可达。备份并验证 Grafana 数据卷、Nginx 配置、环境和预置文件可恢复。
2. 仅在获得单独授权后指定 QUANTLAB_GRAFANA_EDITOR_IDS，使用逗号分隔的正整数。原管理账号从回环访问原 Grafana，在 logging 目录执行 python3 grafana-admin/provision.py。脚本使用 secrets/grafana-admin，生成独立组织、专属账号和 generated 配置树。更换名单必须同时复核成员、移除失权账号并重启 Gateway。预置更新需重新生成配置。
3. 确认容器实际观察到的单个可信代理源 IP，设置 QL_GRAFANA_PROXY_IP，禁止网段或其他容器共用的来源。无法保证来源隔离时禁止启用。叠加 logging/compose.yaml 与 grafana-admin/compose.yaml，核验原回环管理登录、组织、告警、共享目录及两个数据源。仅向 Nginx 开放该入口，禁止其他代理转发身份头。
4. 将 grafana.conf 纳入 Nginx http 配置。验证真实证书路径、主站 https://quantlab.wang、子域及逐请求认证。Gateway 使用 QUANTLAB_OPS_ORIGIN、QUANTLAB_OPS_VIEWER_IDS、QUANTLAB_GRAFANA_EDITOR_IDS，最后设置 QUANTLAB_GRAFANA_ENABLED=true 才启动本机校验监听。验证无权访问、重放和退出。禁用 Live。原生会话最长空闲 15 分钟且不超过主站访问凭据寿命。
5. 回退时先关闭子域路由、关闭开关并重启网关，恢复原站点和 Compose 配置，保留数据卷。验证旧管理通道、告警、站内搜索和概览。禁止覆盖用户新增看板。

## 隔离验证

在仓库根用 CGO_ENABLED=0 GOOS=linux GOARCH 与 Docker 服务端架构匹配的 go test -c -tags grafana_stack -o <临时文件> ./app/gateway/interfaces/handler 生成测试程序。在当前目录执行 python3 check.py 和 bash stack.sh。需要 Docker、OpenSSL、Python、Node、Playwright Chromium。FIXTURE 指向测试程序，FE 指向已构建 dist，PLAYWRIGHT_PATH 可指向 Playwright 模块。测试只绑定回环随机端口，使用临时组织和模拟 User RPC，检查真实双域登录、原生 API、重启持久化及撤销入口后的管理通道。禁止在生产加载测试程序。
