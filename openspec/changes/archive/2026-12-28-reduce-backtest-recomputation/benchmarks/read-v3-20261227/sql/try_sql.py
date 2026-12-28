"""Build temporary alternatives for the SQL diagnostic. No production file is changed."""
from pathlib import Path
import json
import sys
import run_sql as runner

name=sys.argv.pop(1)
assert name in ("status", "range", "combination", "limited")
spec=Path("source_test.go.txt").read_text()
src=Path("trial2/coverage_batch.go.txt").read_text().split("const coveragePackedSQL = `")[1].split("`\n\nfunc ")[0]
conditions=Path("trial2/coverage.go.txt").read_text().split("const coverageStatus = `")[1].split("`\nconst packedCoverage")[0]
src=src.replace('` + coverageStatus + `',conditions.replace("||",","))
if name in ("range", "combination"):
    src=src.replace(" GROUP BY b.stock_code"," AND b.stock_code BETWEEN ($1::text[])[1] AND ($1::text[])[array_upper($1::text[],1)]\n GROUP BY b.stock_code")
if name in ("combination","limited"):
    src=src.replace(" GROUP BY b.stock_code"," GROUP BY b.stock_code LIMIT cardinality($1::text[])")
spec=spec.replace("s.text, s.columns = coveragePackedSQL, 2","s.text, s.columns = `"+src+"`, 2")
folder=Path('experiment-'+name)
folder.mkdir()
(folder/'source_test.go.txt').write_text(spec)
runner.HERE=folder.resolve()
runner.main()
