"""Run only on the Grafana host, via its loopback admin channel."""
import base64
import json
import os
import secrets
import shutil
import urllib.request
from pathlib import Path

root = Path(__file__).resolve().parent.parent
org_name = "QuantLab Shared"
port = int(os.environ.get("QL_GRAFANA_PORT", "13000"))
password = Path(os.environ.get("QL_GRAFANA_SECRET", root / "secrets/grafana-admin")).read_text().strip()
auth = base64.b64encode(("quantlab-ops:" + password).encode()).decode()
client = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def api(path, method="GET", body=None):
    req = urllib.request.Request(f"http://127.0.0.1:{port}/api/" + path,
        data=json.dumps(body).encode() if body is not None else None, method=method,
        headers={"Authorization": "Basic " + auth, "Content-Type": "application/json"})
    with client.open(req, timeout=10) as reply:
        return json.load(reply)


def configure():
    ids = set(os.environ["QUANTLAB_GRAFANA_EDITOR_IDS"].split(","))
    if not all(i.isascii() and i.isdecimal() and 0 < int(i) < 2**63 and str(int(i)) == i for i in ids):
        raise ValueError("Invalid editor IDs")
    org = next((o["id"] for o in api("orgs") if o["name"] == org_name), None)
    if not org:
        org = api("orgs", "POST", {"name": org_name})["orgId"]
    if org == 1:
        raise RuntimeError("Refusing default organization")
    for actor in sorted(ids):
        login = "ql-ops-" + actor
        found = api("users/search?query=" + login)["users"]
        uid = next((u["id"] for u in found if u["login"] == login), None)
        if not uid:
            uid = api("admin/users", "POST", dict(login=login, name=login,
                email=login+"@users.invalid", password=secrets.token_urlsafe(32), OrgId=org))["id"]
        user = api(f"users/{uid}")
        memberships = api(f"users/{uid}/orgs")
        if (user["isGrafanaAdmin"] or user["orgId"] != org or
                [o["orgId"] for o in memberships] != [org] or user["login"] != login):
            raise RuntimeError("Unsafe identity or membership: " + login)
        api(f"orgs/{org}/users/{uid}", "PATCH", {"role": "Editor"})
        if api(f"users/{uid}/orgs")[0]["role"] != "Editor":
            raise RuntimeError("Role check failed")

    dest = root / "grafana-admin/generated"
    shutil.copytree(root / "provisioning", dest, dirs_exist_ok=True)
    for directory in ("datasources", "dashboards"):
        for path in (root / "provisioning" / directory).glob("*.yaml"):
            data = path.read_text().replace("  - name:", f"  - orgId: {org}\n    name:")
            if directory == "datasources" and path.name == "database.yaml":
                # The database feed belongs only to the explicitly authorized org.
                (dest / directory / path.name).write_text(data)
                continue
            if directory == "dashboards":
                data = data.replace("name: QuantLab", "name: QuantLab Shared").replace(
                    "    options:", "    disableDeletion: true\n    options:")
            (dest / directory / ("shared-" + path.name)).write_text(data)
    print("Verified organization", org, "editors", len(ids))


if __name__ == "__main__":
    configure()
