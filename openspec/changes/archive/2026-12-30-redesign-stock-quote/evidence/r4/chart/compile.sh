set -e
umask 077
d=/private/tmp/qlq-r4-chart
cd /private/tmp/qlq-redesign-be-4128797780-test-01
test ! -e .git
export GOPROXY=off DAOSHARE_API_KEY='' GIN_MODE=release
go version >"$d/compiler.log"
shasum -a 256 go.mod go.sum app/gateway/interfaces/handler/testdata/chart_window.sql app/market/infrastructure/postgres/market_ingest/schema.sql >>"$d/compiler.log"
go test -c -o "$d/rpc.test" ./app/market/internal/server
go test -c -o "$d/window.test" ./app/gateway/interfaces/handler
cat "$d/compiler.log"
