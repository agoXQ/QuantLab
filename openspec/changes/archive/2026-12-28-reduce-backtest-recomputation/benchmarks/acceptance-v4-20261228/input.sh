#!/bin/bash
set -euo pipefail
umask 077
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat container.id)"
mkdir "$X/input";cd "$X/input"
mkdir supplement
old=/private/tmp/ql-history-20261226/supplement
cp "$H"/testdata/{ingest.py,filter.py,schema-source.sql} .
for name in check match dual anchors factor;do
   hash=$(awk -v file="$name.py" '$2==file {print $1}' "$H/testdata/supplement/proof.sha256")
   test "$(shasum -a 256 "$old/$name.py" |awk '{print $1}')" = "$hash"
   sed "s|/private/tmp/ql-history-20261226/supplement|$PWD/supplement|g" "$old/$name.py" >"supplement/$name.py"
done
for name in seed addon end-check; do sed "s/ql-real-history-20261226/$PG4/g" "$H/testdata/$name.sh" >"$name.sh";done
python3 -B ingest.py "$ZIP" >tdx.log 2>&1
cmp input.json "$H/input.json"
echo "TDX input hashes match"
(
cd supplement
for name in match dual anchors factor;do python3 -B "$name.py" >"$name.log" 2>&1;done
grep -vE '\.py$|README.md$' "$H/testdata/supplement/proof.sha256" | shasum -a 256 -c -
)
echo "supplement evidence matched"
bash seed.sh >seed.out 2>&1
bash addon.sh >addon.out 2>&1
python3 -B filter.py >filter.log
cmp universe.json "$H/universe.json"
echo "original pool and SQL hashes match"
cp input.json universe.json "$E/"
cp supplement/dual.json "$E/"
cat universe.json
