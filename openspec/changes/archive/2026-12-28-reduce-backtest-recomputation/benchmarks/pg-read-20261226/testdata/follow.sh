set -eu
grep -q 'COMPLETE 21' dates/sql02.log
python3 -Bu extra.py >extra.log 2>&1
(cd dates && python3 -Bu extra.py >extra.log 2>&1)
python3 -B summarize.py sql01 dates/sql02 extra dates/extra >summary.log
tail -6 summary.log
