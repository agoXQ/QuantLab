#!/bin/sh
# From repo root, run sh app/market/infrastructure/postgres/coverage_scan.sh.
# COVERAGE_SCAN_SCALE=1 for one year, 6 for one and six years.
set -eu
dir=app/market/infrastructure/postgres
temp=$(mktemp -d)
password=$(openssl rand -hex 24)
container=$(docker run --rm -d -e POSTGRES_PASSWORD="$password" -p 127.0.0.1::5432 postgres:16-alpine)
trap 'docker stop "$container" >/dev/null; rm -f "$temp/legacy.go" "$temp/overlay.json"; rmdir "$temp"' EXIT
port=$(docker port "$container" 5432/tcp |cut -d: -f2)
for i in $(seq 1 30);do if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break;fi;sleep 1;done
export COVERAGE_SCAN_TEST_DSN="postgres://postgres:$password@127.0.0.1:$port/postgres?sslmode=disable"
export COVERAGE_SCAN_SCALE="${COVERAGE_SCAN_SCALE:-1}"
if [ "${CHECK_OLD:-1}" = 1 ];then
 git show "32c502a:$dir/coverage.go" | sed -e '/^\/\/ CheckResearchCoverage uses/,/^\/\/ CheckResearchCoverageWithDetails/{d;}' -e 's/CheckResearchCoverageWithDetails/legacyCoverage/g' -e 's/verifySparseCalendar/legacySparse/g' >"$temp/legacy.go"
 echo 'func init(){coverageOracle=legacyCoverage}' >>"$temp/legacy.go"
 printf '{"Replace":{"%s/%s/coverage_legacy_test.go":"%s/legacy.go"}}' "$PWD" "$dir" "$temp" >"$temp/overlay.json"
 set -- -overlay="$temp/overlay.json"
fi
go test "$@" -count=1 -timeout=15m -v "./$dir" -run '^TestCoverage(CodeSets|ScanScale|Compatibility)$'
