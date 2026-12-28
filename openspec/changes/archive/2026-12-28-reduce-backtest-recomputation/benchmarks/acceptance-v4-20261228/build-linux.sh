#!/bin/bash
set -euo pipefail
cd "$B"
mkdir dist
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
go version
go env GOOS GOARCH CGO_ENABLED
shasum -a 256 go.mod go.sum go.work go.work.sum
for service in backtest mcp;do
  go build -p 5 -trimpath -ldflags='-s -w' -o "dist/$service" "./app/$service"
  file "dist/$service"
  go version -m "dist/$service" >"$E/$service.modules"
done
tar -cf dist/backtest-mcp-linux-amd64.tar dist/backtest dist/mcp app/backtest/migrations/0006_preflight_delivery.sql deploy/production/mcp/internal.conf
tar tf dist/backtest-mcp-linux-amd64.tar
shasum -a 256 dist/backtest dist/mcp app/backtest/migrations/0006_preflight_delivery.sql deploy/production/mcp/internal.conf dist/backtest-mcp-linux-amd64.tar >"$E/build.sha"
cat "$E/build.sha"
