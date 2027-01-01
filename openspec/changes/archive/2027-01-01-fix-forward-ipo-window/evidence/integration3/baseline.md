# 生产等价版本核对
2027-01-01 生产第 05 批 sql-0b46dae-da55eb1-05 已成功，归档 2027-01-01-add-admin-sql-console/deploy-0101/delivery.json 的 gateway 摘要与实测匹配，MCP 按 quantlab-mcp.service 末行核实。其余组件与前一轮一致，详见 ../integration/baseline.md 及 ../integration2/observed6.txt。实测 dev 已包含 0b46dae0 和 f9259212。相对实际部署 0b46dae0，git diff --quiet 排除 openspec 通过，应用、依赖和部署文件均相同。相对 f9259212 的 app/backtest 无变化。采用实测应用等价基线 908bab73387871a15959639c89672a67305393ed，无需重复交付网关。

908bab73387871a15959639c89672a67305393ed Archive verified admin SQL console release and publish its seven requirements
de4aa402d9d3012e03a79e0c819deef6be81203b Merge verified admin SQL console with formula coverage archive
