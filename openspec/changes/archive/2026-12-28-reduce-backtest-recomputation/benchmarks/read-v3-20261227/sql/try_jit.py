"""Measure the JIT contribution inside one read-only transaction. No changes to the server or role."""
from pathlib import Path
import run_sql as runner
spec=Path('source_test.go.txt').read_text()
key="size = p.size"
assert spec.count(key)==1
spec=spec.replace(key,'''if variant=="packed" {
             if _,err:=tx.ExecContext(ctx,"SET LOCAL jit=off");err!=nil {t.Fatal(err)}
        }
        size=p.size''')
folder=Path('experiment-jit')
folder.mkdir()
(folder/'source_test.go.txt').write_text(spec)
runner.HERE=folder.resolve()
runner.main()
