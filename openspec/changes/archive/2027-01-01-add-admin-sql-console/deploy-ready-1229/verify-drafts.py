"""Offline, synthetic credentials only. Verify both drafts against the accepted package."""
import hashlib
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import tarfile
import tempfile

here = Path(__file__).resolve().parent
archive = Path(sys.argv[1])
if hashlib.sha256(archive.read_bytes()).hexdigest() != "e8679f14d7d3e87d7d23113b05ff2351405e119b003feeb23fc69a106de0dc18":
    raise ValueError("archive")
os.umask(0o077)
with tempfile.TemporaryDirectory() as tmp, tarfile.open(archive) as files:
    stage = Path(tmp)
    for name in ("check.py","compose.yaml"):
        (stage/name).write_bytes(files.extractfile("deploy/production/sql-console/"+name).read())
    env = {k:v for k,v in os.environ.items() if not k.startswith(("SQL_CONSOLE","COMPOSE_"))}
    result = subprocess.check_output(["docker","compose","--env-file",str(here/"compose-image.env.example"),"-f",str(stage/"compose.yaml"),"config","--format","json"],env=env,text=True)
    data = json.loads(result)
    service = data["services"]["sql-console"]
    if (service["image"]!="quantlab-sql-console:d4f9c9f-9f3258495fd2" or service["user"]!="10003:10010"
        or not service["read_only"] or service.get("ports") or not data["networks"]["sql-pg"]["internal"]):
        raise ValueError("compose manifest")
    print("Compose rendered with accepted tag, isolated network, restricted user and no published ports")
    cfg = json.loads((here/"read-only.template.json").read_text())
    secrets_dir = stage/"secrets"
    secrets_dir.mkdir(mode=0o700)
    (secrets_dir/"hmac").write_text(secrets.token_hex(48))
    (secrets_dir/"ca.pem").write_text("dummy for offline path validation only")
    entries = [(cfg["controlFile"],"ql_console_control")] + [(t["readFile"],t["database"]) for t in cfg["targets"]]
    for idx,(p,db) in enumerate(entries):
        (secrets_dir/Path(p).name).write_text(f"postgres://fixture_{idx}:{secrets.token_hex(32)}@db.invalid/{db}?sslmode=verify-full&sslrootcert=/run/secrets/ca.pem")
    def check(path,expected):
        r = subprocess.run([sys.executable,"-B",str(stage/"check.py"),str(path),"--secrets",str(secrets_dir)],capture_output=True)
        if r.returncode!=expected:raise RuntimeError(f"unexpected result {r.returncode}")
    for name in ("cold-start.json","read-only.template.json"):
        sample=json.loads((here/name).read_text())
        if not (len(sample["targets"])==11 and all(t["admins"]==["1"] and not t["readers"] and not t.get("tables") and t["directSql"] and not t["writeEnabled"] and "writeFile" not in t for t in sample["targets"])):
            raise ValueError("target policy")
        check(here/name,0)
        print("PASS",name,"11 targets, no write secret")
    for edit in ({"admins":["1","2"]},{"writeEnabled":True},{"writeFile":"/run/secrets/missing"}):
        altered=json.loads((here/"read-only.template.json").read_text())
        altered["targets"][0].update(edit)
        p=stage/"bad.json"
        p.write_text(json.dumps(altered))
        check(p,2)
    print("PASS rejected second admin, write without credential, missing write file")
