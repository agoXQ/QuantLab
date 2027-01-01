#!/usr/bin/env python3
"""Derive the #02 market-data ACL scripts offline. Usage: python3 -IB restrict-replay.py QA

The full plan, primary identity, candidate pair, deployment marker, discovery,
old denials and exact ACL comparison stay in place. Only the allocation of
privileges is narrowed. No database operation or backup is performed.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import runpy
import tempfile

HERE = Path(__file__).resolve().parent
DB = "quantlab_market_data"
SCRIPTS = {
    23: "23-initial-quantlab_market_data-migrate-grant.sql",
    24: "24-verify-quantlab_market_data-check.sql",
    45: "45-revoke-quantlab_market_data-revoke.sql",
}
BASE = "26845c99bf48ec93711aa91a820c238ffe9c47aa55006a69d7bcd6e9f5c34c5d"
PLAN = "fe00c5539c2730528942ddfedc56abecb89f17d51beffa5272426f2c7fe6f8dd"
SOURCE = "0adb492533508aff8e18b00b7ab54c1c5018413ff033533dd46bc63c875f4048"


def check(value, why):
    if not value:
        raise ValueError(why)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def read(path, digest):
    check(path.is_file() and not path.is_symlink(), "expected regular file")
    data = path.read_bytes()
    check(sha(data) == digest, "changed input " + path.name)
    return data


read(HERE / "direct-grants.py", SOURCE)
g = runpy.run_path(str(HERE / "direct-grants.py"))
EXPECTED = g["EXPECTED"]
FILTER = 'WHERE o."schema" IS NOT NULL'
check(EXPECTED.count(FILTER) == 1, "unexpected objects CTE")
RESTRICTED = EXPECTED.replace(FILTER, FILTER + " AND o.\"schema\" <> 'replay_pack'")

# has_schema_privilege includes rights granted through PUBLIC. The prior checks
# for role presence, memberships and actual grants remain unchanged.
NO_USAGE = """
IF to_regnamespace('replay_pack') IS NULL OR EXISTS (
  SELECT FROM pg_roles r WHERE r.rolname=ANY(roles)
    AND has_schema_privilege(r.oid,to_regnamespace('replay_pack'),'USAGE')
) THEN RAISE EXCEPTION 'unexpected replay_pack access'; END IF;
"""

# Check effective EXECUTE for each role on all the schemas it is about to
# receive, even where USAGE does not yet exist. A NULL function ACL includes
# PostgreSQL's default PUBLIC EXECUTE. Do not inspect or call the routine body.
FUTURE = RESTRICTED + """
SELECT EXISTS (
  SELECT FROM required q JOIN pg_roles r ON r.rolname=q.who
    JOIN pg_namespace n ON n.nspname=q.ns JOIN pg_proc p ON p.pronamespace=n.oid
  WHERE q.kind='SCHEMA' AND q.privilege='USAGE' AND p.prosecdef
    AND has_function_privilege(r.oid,p.oid,'EXECUTE')
) INTO bad;
IF bad THEN RAISE EXCEPTION 'future schema exposes a security definer'; END IF;
"""


def derive(number, original):
    check(number in SCRIPTS and "reader constant text := 'sql_ro_market_data'" in original
          and "writer constant text := 'sql_rw_market_data'" in original, "wrong database scope")
    copies = {23: 2, 24: 1, 45: 2}[number]
    check(original.count(EXPECTED) == copies and original.count(FILTER) == copies,
          "unexpected privilege expressions")
    check(original.count(g["CHECK"]) == (2 if number == 23 else 1), "missing prior denial")
    updated = original.replace(EXPECTED, RESTRICTED)
    start, end = " bad boolean;\nBEGIN\n", "END $acl$;"
    check(updated.count(start) == updated.count(end) == 1, "unexpected guard placement")
    updated = updated.replace(start, start + NO_USAGE).replace(end, NO_USAGE + end)
    if number == 23:
        grant = g["GRANT"].replace("@EXPECTED@", RESTRICTED)
        check(updated.count(grant) == 1, "missing grant loop")
        updated = updated.replace(grant, FUTURE + grant)
    return updated


def bundle(qa):
    release = qa / "release"
    src = release / "roles"
    check(src.resolve(strict=True) == src, "unexpected source path")
    manifest = json.loads(read(src / "manifest.json", BASE))
    data = read(release / "plan.json", PLAN)
    plan = json.loads(data)
    compact = (json.dumps(plan, sort_keys=True, separators=(",", ":")) + "\n").encode()
    check(sha(compact) == manifest["plan"], "unbound plan")
    affected = [(o["table"], o["delete"]) for o in plan[DB] if o.get("schema") == "replay_pack"]
    check(sorted(affected) == [("bars", True), ("levels", True), ("ready", False)], "scope changed")
    check(len(manifest["entries"]) == 53, "incomplete original")
    output = {"plan.json": data}
    for index, entry in enumerate(manifest["entries"], 1):
        name = entry["file"]
        check(name.startswith(f"{index:02d}-") and Path(name).name == name, "unexpected filename")
        original = read(src / name, entry["sha256"])
        if index in SCRIPTS:
            check(entry["database"] == DB and name == SCRIPTS[index], "wrong market file")
            output[name] = derive(index, original.decode()).encode()
            entry["sha256"] = sha(output[name])
        else:
            output[name] = original
    output["manifest.json"] = (json.dumps(manifest, indent=2) + "\n").encode()
    return output


def save(qa):
    os.umask(0o077)
    result = bundle(qa)
    dest = qa / "release/restricted"
    if not os.path.lexists(dest):
        with tempfile.TemporaryDirectory(dir=dest.parent, prefix=".restricted-") as tmp:
            staging = Path(tmp) / "new"
            staging.mkdir(mode=0o700)
            for name, data in result.items():
                with (staging / name).open("xb") as out:
                    out.write(data)
            check(not os.path.lexists(dest), "concurrent derivation")
            staging.rename(dest)
    check(dest.resolve(strict=True) == dest and set(p.name for p in dest.iterdir()) == set(result),
          "wrong output directory")
    for name, data in result.items():
        read(dest / name, sha(data))
    print("Validated", dest)
    for name in (*SCRIPTS.values(), "manifest.json"):
        print(sha(result[name]), name)
    print("Original plan, role marker, system identity and remaining 50 SQL files unchanged.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("qa", type=Path)
    save(parser.parse_args().qa.resolve(strict=True))
