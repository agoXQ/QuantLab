set -eu
root=$1
for mode in tail lean sql;do
    python3 -B analyze.py "$root" "$mode"
done
VARIANT=tail bash launch.sh tail01 candidate 5000 2021-01-01 2025-12-31 batch 1 2 > tail01.stdout 2>&1
VARIANT=lean bash launch.sh lean01 candidate 5000 2021-01-01 2025-12-31 batch 1 3 > lean01.stdout 2>&1
VARIANT=sql bash launch.sh sql01 candidate 5000 2021-01-01 2025-12-31 batch 1 4 > sql01.stdout 2>&1

