"""Use exactly four checked payloads, omitting Darwin extended attributes."""
import hashlib,os,tarfile
from pathlib import Path
b=Path(os.environ['B'])
sha={line.split()[1]:line.split()[0] for line in Path("build.sha").read_text().splitlines()}
old='dist/backtest-mcp-linux-amd64.tar'
new='dist/release-linux-amd64.tar'
with tarfile.open(b/old) as tar:
    extra=[m for m in tar.getmembers() if m.name not in sha]
    assert all(Path(m.name).name.startswith('._') and m.isfile() for m in extra)
    print('Excluded metadata',[(m.name,m.size) for m in extra])
payload=['dist/backtest','dist/mcp','app/backtest/migrations/0006_preflight_delivery.sql','deploy/production/mcp/internal.conf']
with tarfile.open(b/new,'x',format=tarfile.USTAR_FORMAT) as tar:
    for name in payload:
        p=b/name
        assert p.is_file() and not p.is_symlink() and hashlib.sha256(p.read_bytes()).hexdigest()==sha[name]
        info=tarfile.TarInfo(name)
        info.mode=0o755 if name.startswith('dist/') else 0o644
        info.size=p.stat().st_size
        with p.open('rb') as f:tar.addfile(info,f)
(b/new).chmod(0o600)
with open('release.sha','x') as f:
    for name in payload+[new]:print(hashlib.sha256((b/name).read_bytes()).hexdigest(),name,sep='  ',file=f)
