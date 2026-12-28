set -euo pipefail
for layout in stock date; do
 python3 -B -u run.py "parts_${layout}" "$layout"/ordinary/candidate/dayorder/fill "$layout"/ordinary/candidate/projection/fill "$layout"/ordinary/candidate/fill "$layout"/ordinary/candidate "$layout"/research/candidate/packed "$layout"/research/candidate "$layout"/research/candidate/raw >"parts_${layout}.log" 2>&1
done
python3 -B -u dual.py dual1 >dual1.log 2>&1
