"""Build a deterministic, standard-library-only zipapp from the reviewed files."""
import sys
from pathlib import Path
from zipfile import ZipInfo, ZipFile
import hashlib

RUNTIME = ["runner.py","backup.py","cleanup.py","moves.py","safety.py","host.py"]


def build(dest):
    dest.parent.mkdir(parents=True,exist_ok=True)
    with ZipFile(dest, 'x') as z:
        z.writestr(ZipInfo("__main__.py"),b"from runner import main\nmain()\n")
        for name in RUNTIME:
            data = Path(__file__).with_name(name).read_bytes()
            compile(data,name,"exec")
            z.writestr(ZipInfo(name),data)
    return hashlib.sha256(dest.read_bytes()).hexdigest()


if __name__=="__main__":
    print(build(Path(sys.argv[1])))
