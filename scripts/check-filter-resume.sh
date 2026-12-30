#!/bin/sh
# Use only with a disposable, empty local PostgreSQL instance. No service restarts.
set -eu
case "${FORWARD_TEST_DSN:-}" in
  postgres://*@127.0.0.1:*/postgres\?sslmode=disable) ;;
  *) echo 'Set FORWARD_TEST_DSN to a disposable loopback PostgreSQL database' >&2; exit 2 ;;
esac
export QL41_PG="$FORWARD_TEST_DSN"
go test -count=1 -race ./pkg/replaydata ./app/backtest/internal/svc \
  ./app/backtest/infrastructure/frozen ./app/backtest/application/forward \
  -run 'Filter|RunParity|ForwardBatchRank|ForwardReferenceExchange|Restart|PostCloseAtomic|ConcurrentCommand|Calendar|StoppedLease|CorrectedHalt|PlanCompatibility'
