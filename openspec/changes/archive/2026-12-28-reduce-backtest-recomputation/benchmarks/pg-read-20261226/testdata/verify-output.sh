set -eu
grep -q 'COMPLETE 9' dates/extra.log
python3 -Bu check.py preA preS preL preB128 preR preF preU D-128 NU-128 NU-256 N-128 U-128 NU-512 >compare.log 2>&1
(cd dates && python3 -Bu check.py preA preS preB128 preR preF preU D-128 NU-128 NU-256 >compare.log 2>&1)
tail -1 compare.log
tail -1 dates/compare.log
