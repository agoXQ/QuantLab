import json
from pathlib import Path
import sys
root=Path(sys.argv[1])
folder=Path(sys.argv[2])
overlay=json.loads((folder/"trace.json").read_text())
r=overlay['Replace']
for short,file in [("application/backtest","history_negative_test.go"),("tests","history_accept_test.go")]:
 r[str(root/"app/backtest"/short/file)]=str(Path(file).resolve())
(folder/"proof.json").write_text(json.dumps(overlay))
