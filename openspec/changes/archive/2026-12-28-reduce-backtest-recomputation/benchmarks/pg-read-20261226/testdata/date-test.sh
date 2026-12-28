set -eu
grep -q 'COMPLETE 33' sql01.log
python3 -Bu daily_layout.py
cd dates
python3 -Bu query.py preA preS preB128 preR D-128 NU-128 NU-256 >plans.log 2>&1
python3 -Bu measure.py sql02 >sql02.log 2>&1
tail -4 sql02.log
