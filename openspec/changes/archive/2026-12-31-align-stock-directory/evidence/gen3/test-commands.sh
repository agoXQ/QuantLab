set -e
export GOPROXY=off GIN_MODE=release
go version
go env GOOS GOARCH
shasum -a 256 go.mod go.sum go.work go.work.sum
go test -count=1 -v ./app/market/internal/server ./app/market/infrastructure/postgres ./app/gateway/interfaces/handler -run '^TestSidebar' > sidebar-tests.log 2>&1
go test -count=1 -v ./app/market/application/market ./app/market/tests > service-tests.log 2>&1
for file in sidebar-tests.log service-tests.log; do echo "$file"; grep -E '^(ok|\?)' "$file"; grep -c '^--- PASS' "$file"; if grep -E -- '--- (SKIP|FAIL)' "$file"; then exit 1; fi; done
go vet ./app/market/interfaces/grpc ./app/market/application/market ./app/market/internal/logic ./app/market/internal/server ./app/market/infrastructure/postgres ./app/market/pb ./app/market/testdata ./app/gateway/interfaces/handler
echo 'go vet passed'
shasum -a 256 go.mod go.sum go.work go.work.sum
go test -count=1 -tags integration -v ./app/gateway/interfaces/handler -run '^(TestCommunityReactionsHTTP|TestPortfolioWorkflow)$' > adjacent-tests.log 2>&1
grep -E '^--- (PASS|FAIL|SKIP)|^ok' adjacent-tests.log
test "$(grep -c '^--- PASS' adjacent-tests.log)" = 2
if grep -E -- '--- (SKIP|FAIL)' adjacent-tests.log; then exit 1; fi
