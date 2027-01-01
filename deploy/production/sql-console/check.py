"""Check the staged production manifest and the dedicated secrets directory offline."""
import argparse
import json
from pathlib import Path
import re
import sys
from urllib.parse import parse_qsl, unquote, urlsplit


def require(condition):
    if not condition:
        raise ValueError("invalid console deployment")


def unique_pairs(items):
    fields = dict(items)
    require(len(fields) == len(items))
    return fields


def validate(path, secrets):
    cfg = json.loads(path.read_text(), object_pairs_hook=unique_pairs)
    require(set(cfg) == {"origin", "enabled", "gatewayUid", "revision", "controlFile", "keyFile", "targets"})
    origin = urlsplit(cfg["origin"])
    require(origin.scheme == "https" and origin.hostname and not origin.username and not origin.password)
    require(cfg["origin"] == "https://" + origin.netloc and not any(c.isspace() for c in cfg["origin"]))
    require(origin.port is None or origin.port > 0)
    require(type(cfg["enabled"]) is bool)
    require(type(cfg["gatewayUid"]) is int and 0 < cfg["gatewayUid"] < 2**32 and cfg["gatewayUid"] != 10003)
    require(type(cfg["revision"]) is int and cfg["revision"] > 0)
    require(not secrets.is_symlink() and secrets.is_dir() and not secrets.stat().st_mode & 0o077)
    roles = set()
    ids = set()
    dbs = set()
    used = set()

    def secret(name):
        require(re.fullmatch(r"/run/secrets/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*", name))
        f = secrets / Path(name).name
        require(f.is_file() and not f.is_symlink() and not f.stat().st_mode & 0o077)
        require(0 < f.stat().st_size <= 8192)
        return f

    def credential(name, db):
        require(name not in used)
        used.add(name)
        dsn = urlsplit(secret(name).read_text().strip())
        require(dsn.scheme == "postgres" and dsn.hostname and dsn.password and not dsn.fragment)
        username = unquote(dsn.username or "")
        require(re.fullmatch("[a-z_][a-z0-9_]{0,62}", username))
        require(username not in roles | {"postgres", "quantlab", "ql_monitor"})
        roles.add(username)
        require(unquote(dsn.path) == "/" + db)
        params = unique_pairs(parse_qsl(dsn.query, keep_blank_values=True, strict_parsing=True))
        require(set(params) == {"sslmode", "sslrootcert"} and params["sslmode"] == "verify-full")
        secret(params["sslrootcert"])

    key = secret(cfg["keyFile"]).read_bytes().strip()
    require(len(key) >= 32 and len(set(key)) >= 12)
    used.add(cfg["keyFile"])
    credential(cfg["controlFile"], "ql_console_control")
    require(isinstance(cfg["targets"], list) and cfg["targets"])
    for target in cfg["targets"]:
        fields = {"targetId", "generation", "env", "database", "writeEnabled", "admins", "readers", "readFile"}
        require(fields <= set(target) <= fields | {"writeFile", "tables", "directSql"})
        direct = target.get("directSql", False)
        require(type(direct) is bool)
        tid = target["targetId"]
        require(re.fullmatch("[A-Za-z0-9_-]{1,64}", tid) and tid not in ids)
        ids.add(tid)
        require(type(target["generation"]) is int and target["generation"] > 0)
        require(target["env"] == "prod" and type(target["writeEnabled"]) is bool)
        db = target["database"]
        require(re.fullmatch("[a-z_][a-z0-9_]{0,62}", db) and db not in dbs | {"ql_console_control", "postgres", "template0", "template1"})
        dbs.add(db)
        require(isinstance(target["admins"], list) and isinstance(target["readers"], list))
        members = target["admins"] + target["readers"]
        require(len(members) == len(set(members)) and all(re.fullmatch("[1-9][0-9]{0,18}", a) and int(a) < 2**63 for a in members))
        require(not cfg["enabled"] or members)
        require(not target["writeEnabled"] or (cfg["enabled"] and target["admins"] and target.get("writeFile")))
        credential(target["readFile"], db)
        if target.get("writeFile"):
            credential(target["writeFile"], db)
        tables = target.get("tables", [])
        require(isinstance(tables, list))
        if direct:
            require(target["admins"] == ["1"] and not target["readers"] and not tables)
            continue
        require(tables)
        seen = set()
        for rule in tables:
            require(set(rule) == {"schema", "table", "read", "insert", "update", "delete", "primaryKey", "structureVersion"})
            require(re.fullmatch("[a-f0-9]{64}", rule["structureVersion"]))
            require(not cfg["enabled"] or rule["structureVersion"] != "0" * 64)
            obj = (rule["schema"], rule["table"])
            require(obj not in seen and obj[0] not in {"ql_console", "information_schema"} and not obj[0].startswith("pg_"))
            seen.add(obj)
            for field in ("read", "insert", "update", "primaryKey"):
                require(isinstance(rule[field], list) and len(set(rule[field])) == len(rule[field]))
            require(type(rule["delete"]) is bool and rule["read"])
            writable = rule["insert"] or rule["update"] or rule["delete"]
            require(not writable or rule["primaryKey"])
            require(set(rule["insert"] + rule["update"] + rule["primaryKey"]) <= set(rule["read"]))
            require(not set(rule["primaryKey"]).intersection(rule["update"]))
            require(all(re.fullmatch("[a-z_][a-z0-9_]{0,62}", n) for n in [*obj, *rule["read"]]))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("config", type=Path)
    parser.add_argument("--secrets", type=Path, required=True)
    args = parser.parse_args()
    try:
        validate(args.config, args.secrets)
    except (OSError, KeyError, ValueError, TypeError, AttributeError, RecursionError):
        sys.exit(2)
    print("SQL console deployment manifest and credential policy checked. Database grants still require verification.")
