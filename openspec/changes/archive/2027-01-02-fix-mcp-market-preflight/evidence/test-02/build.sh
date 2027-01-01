set -eo pipefail
cd "$x/build"
mkdir -p dist
go version
shasum -a256 -c "$e/build.lock"
for s in backtest mcp; do
 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -p 3 -trimpath -buildvcs=false -ldflags '-s -w' -o "dist/$s" "./app/$s"
 file "dist/$s"
 go version -m "dist/$s" |grep -E '^dist|path[[:space:]]|GOARCH=|GOOS=|CGO_ENABLED='
done
shasum -a256 -c "$e/build.lock"
cd dist
shasum -a256 backtest mcp > SHA256SUMS
shasum -a256 -c SHA256SUMS
COPYFILE_DISABLE=1 tar --no-xattrs -czf ../research-preflight.tar.gz backtest mcp SHA256SUMS
tar -tzf ../research-preflight.tar.gz
shasum -a256 backtest mcp ../research-preflight.tar.gz
