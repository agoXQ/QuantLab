"""Require a PG CPU reduction on both fixtures before proceeding to service measurements."""
import json
import sys
from pathlib import Path

doc = json.loads(Path(sys.argv[1]).read_text())
if doc["issues"]:
    raise SystemExit(doc["issues"])
for layout in ("stock", "date"):
    g = doc["groups"][layout]
    if len({g[name]["rounds"] for name in ("legacy", "packed")}) != 1 or g["legacy"]["rounds"] < 3:
        raise SystemExit("missing SQL samples")
    old, new = [g[name]["cpu_s_total"] for name in ("legacy", "packed")]
    print(layout, old, new, new / old)
    if new >= old:
        raise SystemExit("packed CPU regression on " + layout)
