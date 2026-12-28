set -eo pipefail
test ! -d observed-base
cp -R base observed-base
p=/private/tmp/QuantLab-reduce-backtest-recomputation-0e16491-test-7
mkdir -p observed-base/pkg/replaymetrics
cp "$p"/pkg/replaymetrics/metrics.go observed-base/pkg/replaymetrics/
for f in service_test.go recomputation_test.go replay_ma_worker_test.go daily_close_replay_test.go replay_service_bench_test.go;do cp "$p"/app/backtest/tests/$f observed-base/app/backtest/tests/;done
cp "$p"/scripts/{replay_bench,replay_service_pairs}.py observed-base/scripts/
cd observed-base
patch -p1 --batch < /Users/agoxq/Documents/Project/QuantLab/openspec/changes/reduce-backtest-recomputation/benchmarks/window-v2-20261226/../baseline-observers.diff

