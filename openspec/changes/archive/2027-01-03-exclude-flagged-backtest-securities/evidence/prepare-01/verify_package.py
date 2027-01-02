"""Read-only verification of the exact accepted archive, without extraction."""
import hashlib
import sys
import tarfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ARCHIVE = "quantlab-exclusions-70e84557.tar.gz"
SHA = "a6e3c666ee4d616d0055d6ac2f1ddd79b715eff66ae45dd0d02a863dee0e1aca"
SQL = "0002_backtest_exclusion.sql"
FILES = {SQL, "backtest", "gateway", "mcp", "market", "backtest-exclusions", "exclusion-audit"}


def require(ok, name):
    if not ok:
        raise SystemExit("verification failed: " + name)


base = Path(sys.argv[1]).resolve(strict=True)
f = base / ARCHIVE
require(f.is_file() and not f.is_symlink(), str(f))
require(hashlib.sha256(f.read_bytes()).hexdigest() == SHA, "archive hash")
print("build", base, base.stat().st_dev, base.stat().st_ino)
print("package", f.name, f.stat().st_size, SHA)
expected = {Path(name).name: digest for digest, name in
            (line.split() for line in (ROOT / 'test-01/files.sha256').read_text().splitlines())}
require(set(expected) == FILES, "file list")
metadata = {"._."} | {"./._" + name for name in FILES}
with tarfile.open(f, "r:gz") as tar:
    for member in tar:
        name = member.name
        if member.isdir() and name == ".":
            continue
        require(member.isfile(), name)
        if name in metadata:
            require(member.size == 163 and tar.extractfile(member).read(4) == bytes.fromhex("00051607"), name)
            metadata.remove(name)
            print("ignore AppleDouble", name)
            continue
        key = Path(name).name
        require(name == "./" + key and key in expected, name)
        data = tar.extractfile(member).read()
        digest = hashlib.sha256(data).hexdigest()
        require(digest == expected.pop(key) and data == (base / "artifacts" / key).read_bytes(), key)
        if key == SQL:
            require(data == (base / "app/market/migrations" / key).read_bytes(), key)
        else:
            require(data[:4] == b"\x7fELF" and data[18:20] == b"\x3e\x00" and member.mode & 0o111, key)
        print(key, digest, oct(member.mode), member.size)
require(not expected and not metadata, "incomplete archive")
seed = (base / "app/market/exclusionseed/candidates.tsv").read_bytes()
require(seed == (ROOT / "candidates.tsv").read_bytes(), "seed file")
print("seed", hashlib.sha256(seed).hexdigest())
print("7/7 verified")
