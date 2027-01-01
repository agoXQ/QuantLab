"""Calculate structural upper bounds from metadata. No grants or business data."""
import csv
from pathlib import Path
import sys
from collections import defaultdict

base = Path(__file__).resolve().parent
excluded = {"mcp.clients", "mcp.codes", "mcp.grants", "mcp.compute_limits", "public.backtest_evidence_access"}
source = Path(sys.argv[1]) if len(sys.argv) == 2 else base / "structure.csv"
rows = defaultdict(lambda:[0]*7)
rows["quantlab_platform"]
details = []
seen = set()
with source.open() as f:
    for r in csv.DictReader(f):
        key = (r["database"], r["schema"], r["table"])
        if key in seen:
            raise ValueError("duplicate table")
        seen.add(key)
        visible = r["base_and_name"] == "1" and int(r["readable_type_name"]) > 0 and ".".join(key[1:]) not in excluded
        full = visible and r["columns"] == r["readable_type_name"]
        writable = full and r["has_stable_pk"] == "1" and all(r[k] == "0" for k in ("trigger","inheritance","constraint","index","float_columns","non_pk_sequences"))
        ins = writable and int(r["assignable_columns"]) > 0
        upd = writable and int(r["nongenerated_nonkey"]) > 0
        reasons = [k for k in ("trigger","inheritance","constraint","index","float_columns","non_pk_sequences") if r[k] != "0"]
        if not visible:
            reasons.append("excluded_object_or_no_visible_column")
        elif not full:
            reasons.append("partial_columns")
        if r["has_stable_pk"] != "1":
            reasons.append("no_stable_pk")
        if not int(r["assignable_columns"]):
            reasons.append("no_assignable_column")
        if not int(r["nongenerated_nonkey"]):
            reasons.append("no_nonkey_column")
        details.append([*key, *map(int,(visible,ins,upd,writable)), "|".join(reasons) or "subject_to_roles_and_confirmation"])
        rows[key[0]] = [a + b for a,b in zip(rows[key[0]], [1, visible, full, writable, ins, upd, writable])]
with (base / "action-bounds.csv").open("w",newline="") as f:
    w = csv.writer(f,lineterminator="\n")
    w.writerow(["database","schema","table","select_max","insert_max","update_max","delete_max","structural_limits"])
    w.writerows(details)
print("database,top_level,any_column,all_columns,write_structure,insert_max,update_max,delete_max")
for name, counts in sorted(rows.items()):
    print(name, *counts, sep=",")
print("total", *map(sum,zip(*rows.values())),sep=",")
