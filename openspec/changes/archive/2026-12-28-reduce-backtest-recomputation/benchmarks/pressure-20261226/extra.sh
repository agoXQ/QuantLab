#!/bin/bash
set -euo pipefail
until grep -q '^finish ' base01.log; do
 if grep -Eq '^FAIL|^panic|^--- FAIL' base01.log;then echo "baseline failed";exit 1;fi
 sleep 2
done
python3 -B summarize.py 1
shasum -a 256 -c worker.sha
export PRESS_PREVIEW_ONLY=1
for i in 2 3 4 5;do
 if [[ -f stop_after_pair ]]; then break; fi
 if ((i%2==0));then
    bash launch.sh "base0$i" base 5000 2021-01-01 2025-12-31 batch 1 1
    bash launch.sh "cand0$i" candidate 5000 2021-01-01 2025-12-31 batch 1 2
 else
    bash launch.sh "cand0$i" candidate 5000 2021-01-01 2025-12-31 batch 1 1
    bash launch.sh "base0$i" base 5000 2021-01-01 2025-12-31 batch 1 2
 fi
 python3 -B summarize.py "$i"
done
touch end.monitor
