#!/bin/bash
set -euo pipefail
cd "$X"
for which in base increment; do
    c=62e483567c827f692e1efad228fa04eff9852fad
    if test "$which" = increment;then c=0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9;fi
    mkdir "$which"
    git -C "$BIND" archive "$c" |tar -xf - -C "$which"
done
cp "$H/testdata/original.go.txt" .
cp -R "$H/testdata/trace" trace
sed "s|^p=/private/tmp/QuantLab-.*|p=$X/increment|" "$H/testdata/prepareOrig.sh" > prep.sh
bash prep.sh
python3 -B - <<'PY'
from pathlib import Path
import os
h=Path(os.environ['H'])
s=(h/'testdata/compile.py').read_text()
p=Path(os.environ['E'])/'instrument.py'
assert s.count("target=out/'fixture.go'")==1
Path('compile.py').write_text(s.replace("target=out/'fixture.go'",p.read_text()+"\ntarget=out/'fixture.go'"))
PY
python3 -B compile.py observed-base base start
python3 -B compile.py increment candidate previous
python3 -B compile.py "$T" candidate current
shasum -a 256 {start,previous,current}/worker.test
