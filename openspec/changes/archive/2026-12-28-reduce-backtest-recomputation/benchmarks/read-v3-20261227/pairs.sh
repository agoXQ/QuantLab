set -euo pipefail
if [ "${READ_APPROVED_PLAN:-}" != "initial" ]; then
 echo "Skipped initial full run. Recheck date-layout packed CPU before paired service trials."
 exit 0
fi
test "$(shasum -a 256 plan.json | awk '{print $1}')" = 5ea42caffcd48d5d078978b5751cc9b0e77f8ee73b0bdcb4dd18e8e5fa891de5
export READ_PAIRS=5
python3 -B -u run.py groups1 stock/ordinary/cold stock/ordinary/warm date/ordinary/cold date/ordinary/warm stock/research/cold stock/research/warm date/research/cold date/research/warm stock/batch/cold stock/batch/warm date/batch/cold date/batch/warm >groups1.log 2>&1
python3 -B "$PYTHONPATH/replay_read_bench.py" plan.json groups1/pairs.jsonl > groups1/verdict.json
