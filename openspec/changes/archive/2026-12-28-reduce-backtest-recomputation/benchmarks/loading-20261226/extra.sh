set -eu
root=$1
for mode in stream web direct;do
    python3 -B analyze.py "$root" "$mode"
done
VARIANT=stream bash launch.sh stream01 candidate 5000 2021-01-01 2025-12-31 batch 1 5 > stream01.stdout 2>&1
VARIANT=stream bash launch.sh stream02 candidate 5000 2021-01-01 2025-12-31 batch 1 1 > stream02.stdout 2>&1
VARIANT=ref bash launch.sh ref02 candidate 5000 2021-01-01 2025-12-31 batch 1 2 > ref02.stdout 2>&1
VARIANT=web bash launch.sh web01 candidate 5000 2021-01-01 2025-12-31 ordinary 1 1 > web01.stdout 2>&1
VARIANT=direct bash launch.sh direct01 candidate 5000 2021-01-01 2025-12-31 ordinary 1 2 > direct01.stdout 2>&1

