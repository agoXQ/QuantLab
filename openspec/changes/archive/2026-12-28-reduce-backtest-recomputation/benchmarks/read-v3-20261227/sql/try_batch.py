from pathlib import Path
import sys
import run_sql as runner
n = int(sys.argv.pop(1))
assert 1 < n < 91
spec = Path('source_test.go.txt').read_text().replace("size = p.size", f"size = min(p.size,{n})")
folder=Path(f'experiment-{n}')
folder.mkdir()
(folder/'source_test.go.txt').write_text(spec)
runner.HERE=folder.resolve()
runner.main()
