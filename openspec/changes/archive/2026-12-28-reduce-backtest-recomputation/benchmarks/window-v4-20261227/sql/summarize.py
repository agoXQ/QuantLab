"""Recompute SQL-only measurements. This cannot approve a service or formal run."""
import argparse
from collections import defaultdict
import json
from pathlib import Path
from statistics import median
import sys


def walk(plan):
    yield plan
    for node in plan.get("Plans", []):
        yield from walk(node)


def explain(path):
    data = json.loads(path.read_text())
    execution, = data.pop("plan")
    plan = execution["Plan"]
    scans = [node for node in walk(plan) if node.get("Relation Name") == "market_bar"
             and node.get("Actual Loops", 0)]
    data.update(
        duration_ms=execution["Execution Time"],
        temp_written_blocks=plan["Temp Written Blocks"],
        temp_read_blocks=plan["Temp Read Blocks"],
        shared_hits=plan["Shared Hit Blocks"],
        shared_reads=plan["Shared Read Blocks"],
        market_scans=[dict(node=node["Node Type"], loops=node["Actual Loops"],
                           rows_per_loop=node["Actual Rows"]) for node in scans],
        sorts=[node.get("Sort Method") for node in walk(plan)
               if node.get("Actual Loops") and node.get("Sort Method")],
    )
    return data


def report(root, out):
    sys.path.insert(0, str(root.resolve() / "scripts"))
    from replay_profile import measure
    spec = json.loads((out / "manifest.json").read_text())
    samples = defaultdict(dict)
    if not spec["plans_only"]:
        for line in (out / "samples.jsonl").read_text().splitlines():
            row = json.loads(line)
            key = row["layout"], row["variant"]
            if row["trial"] in samples[key]:
                raise ValueError(f"duplicate sample {key} {row['trial']}")
            raw = measure(row["read_profile"], row)
            for k, v in raw.items():
                if row[k] != v:
                    raise ValueError(f"sample mismatched for {key} {k}")
            samples[key][row["trial"]] = row
    summaries = {}
    issues = []
    for layout in spec["layouts"]:
        groups = summaries[layout] = {}
        for variant in spec["variants"]:
            key = layout, variant
            group = groups[variant] = {}
            if not spec["no_plans"]:
                plans = [explain(f) for f in sorted(out.glob(f"{layout}-{variant}-*.json"))]
                group["plans"] = plans
                if len(plans) != (1 if variant == "legacy" else 3):
                    issues.append([layout, variant, "incomplete plans"])
                for p in plans:
                    if not p["market_scans"]:
                        issues.append([layout, variant, "no active market_bar scan", p["query"]])
                    if variant != "legacy" and any("Seq Scan" in s["node"] for s in p["market_scans"]):
                        issues.append([layout, variant, "full scan", p["query"]])
            if spec["plans_only"]:
                continue
            rows = list(samples[key].values())
            if set(samples[key]) != set(range(1, spec["rounds"]+1)):
                issues.append([layout, variant, "missing trials"])
            if not rows:
                continue
            if len({(r["statement_sha256"], r["queries"], r["rows"]) for r in rows}) != 1:
                issues.append([layout, variant, "shape changed"])
            for r in rows:
                if not r["sampling_complete"]:
                    issues.append([layout, variant, r["trial"], r["sampling_issues"]])
            group.update(
                rounds=len(rows), queries=rows[0]["queries"], rows=rows[0]["rows"],
                elapsed_s_median=median(r["elapsed_ns"] for r in rows) / 1e9,
                cpu_s_median=median(r["db_cpu_ns"] for r in rows) / 1e9,
                cpu_s_total=sum(r["db_cpu_ns"] for r in rows) / 1e9,
                anon_peak=max(r["db_anon_peak"] for r in rows),
                anon_shmem_peak=max(r["db_anon_shmem_peak"] for r in rows),
                container_peak=max(r["db_peak_bytes"] for r in rows),
                client_sampled_peak=max(r["app_sampled_rss_bytes"] for r in rows),
                temp_peak=max(r["temp_peak_bytes"] for r in rows),
                temp_files=sum(r["temp_files"] for r in rows),
                temp_writes=sum(r["temp_written_bytes"] for r in rows),
            )
        for variant, base in (("packed","legacy"), ("raw","legacy"), ("new8","old11")):
            group, ref = groups.get(variant, {}), groups.get(base, {})
            if "rounds" not in group or "rounds" not in ref:
                continue
            group["ratios_to_" + base] = {k: group[k]/ref[k] for k in
                ("anon_peak", "anon_shmem_peak", "cpu_s_total", "elapsed_s_median") if ref[k]}
            if group["anon_peak"] * 100 > ref["anon_peak"] * (105 if variant=="new8" else 50):
                issues.append([layout,variant,"anonymous peak above target"])
            if group["temp_peak"] or group["temp_files"] or group["temp_writes"]:
                issues.append([layout,variant,"temporary files observed"])
    return {"kind":"isolated SQL only","groups":summaries,"issues":issues}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", required=True, type=Path)
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    data = report(args.root,args.out)
    print(json.dumps(data,indent=2))
    if data["issues"]:
        sys.exit(1)
