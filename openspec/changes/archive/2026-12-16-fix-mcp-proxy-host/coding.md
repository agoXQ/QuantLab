# e65d480
在绑定目录执行 sh deploy/production/mcp/test-proxy.sh。修改前 /private/tmp/ql-host-red.log，修改后 /private/tmp/ql-host-green.log。
## 1.1
两个 POST 的上游 Host 实测 quantlab.wang，断言 127.0.0.1:8190 失败。使用 $proxy_host 后初始化和会话断言通过。
## 1.2
模板错误域名和明文入口均返回 200，断言 403 失败。模板补齐生产已有的两项入口限制。复用 TLS 请求函数后全套代理回归通过，python3 deploy/production/mcp/test_release.py 三项和 go test -count=1 ./app/mcp/interfaces/transport 通过。生产差异、恢复演练在独立导出验证。
