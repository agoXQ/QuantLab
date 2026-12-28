#!/bin/bash
set -euo pipefail
umask 077
test "$PG4" = ql-bt-prodcheck-g2-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
for leg in warmretry increment;do grep -q " COMPLETE $leg$" "$E/$leg.log";done
cd "$X/input"
# Replicate previous integrity audit, streaming ordered values without saving the rows.
sed -e '/^grep .*hist01.log/d' -e 's/^container=ql-real-history-20261226$/container=ql-bt-prodcheck-g2-20261228/' -e 's/hist01_%/b4_%/' "$H/testdata/end-check.sh" > end-check4.sh
grep -qx 'container=ql-bt-prodcheck-g2-20261228' end-check4.sh
bash end-check4.sh
cmp "$H/checks/dataset-end.json" dataset-end.json
cmp "$H/checks/sql-end.sha" sql-end.sha
cp pg-end.log dataset-end.json sql.sha sql-end.sha "$E/"
echo "DATA MATCH"
