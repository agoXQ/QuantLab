"""Audit complete or preview-only pressure runs without filtering out failures."""
import json
import math
import re
import sys
import statistics as st
from pathlib import Path
from datetime import datetime

def check(value, message):
    if not value:
        raise ValueError(message)

def parse(name):
    lines=Path(name+".log").read_text().splitlines()
    check(lines and lines[-1].startswith("finish ") and "PASS" in lines, name+" incomplete: inspect raw log")
    start=datetime.fromisoformat(lines[0].split()[1].replace("Z","+00:00")).timestamp()
    end=datetime.fromisoformat(lines[-1].split()[1].replace("Z","+00:00")).timestamp()
    def values(path, col):
        return [int(x.split()[col]) for x in Path(path).read_text().splitlines()
                if start<=int(x.split()[0])<end]
    output=[json.loads(x[14:]) for x in lines if x.startswith("REPLAY_SAMPLE ")]
    check(len(output)==1, name+" expected one cold round")
    x=output[0]
    c=x["counters"]
    stages=x.get("stages",{})
    v=x["version"]
    check(x["workload_size"]==5000 and x["start"]=="2021-01-01" and x["end"]=="2025-12-31",name+" wrong load")
    check(x.get("ready",x.get("reports"))==5,name+" not all previews ready")
    check(c["source_scans"]==(10 if v=="base" else 1),name+" scan count")
    check(c["source_rows"]==6820000*c["source_scans"],name+" unexpected rows")
    check(c["blocks"]==(310 if v=="base" else 62),name+" block count")
    check(x["binary_sha256"] in Path("worker.sha").read_text(),name+" wrong build")
    seconds=x.get("preparation_ns",stages.get("preparation"))/1e9
    stats=dict(name=name,version=v,preparation_s=seconds,rss_mib=x["rss_bytes"]/2**20,
               pg_container_peak_mib=max(values("db.tsv",1))/2**20,
               pg_anon_peak_mib=max(values("db.tsv",3))/2**20,
               counters=c)
    if stages:
        check(x.get("ok") and x["submitted"]==x["reports"]==len(set(x["operation_ids"]))==5 and not x["failures"] and x["duplicate_charges"]==0,name+" invalid operations")
        if v=="candidate":
            check(c["raw_retained"]==0,"unreleased raw input")
        for k in range(5):
            check(x[f"slot_{k}_table_0"]==x[f"slot_{k}_table_3"]==1304 and x[f"slot_{k}_table_4"]==1,name+" missing records")
        stats.update(elapsed_s=x["elapsed_ns"]/1e9,report_times_s=[int(x.split()[-1])/1e9 for x in lines if x.startswith("PRESS report ")],
                     trades=[x[f"slot_{k}_table_2"] for k in range(5)],
                     orders=[x[f"slot_{k}_table_1"] for k in range(5)],
                     stages_s={k:v/1e9 for k,v in stages.items()},
                     allocated_gib=x["allocated_bytes"]/2**30)
    return x,stats

def compare(pairs):
    records=[]
    allstats=[]
    for i in range(1,pairs+1):
        left,base=parse(f"base{i:02d}")
        right,cand=parse(f"cand{i:02d}")
        check(left["binary_sha256"]!=right["binary_sha256"],"expected two builds")
        check(left["order"]==1+i%2 and right["order"]==2-i%2,"unpaired order")
        if i==1:
            for key in ["resources","resource_digest","input_digest","output_digest"]:
                check(left.get(key) and left[key]==right.get(key),"divergence: "+key)
            check(not set(left["operation_ids"])&set(right["operation_ids"]),"duplicate commands")
        allstats.append([base,cand])
        records.extend([left,right] if left["order"]==1 else [right,left])
    med=[st.median(p[j]["preparation_s"] for p in allstats) for j in range(2)]
    summary=dict(runs=allstats,median_preparation_s=med,preparation_ratio=med[1]/med[0],
                 elapsed_ratio=allstats[0][1]["elapsed_s"]/allstats[0][0]["elapsed_s"],
                 rss_ratio=allstats[0][1]["rss_mib"]/allstats[0][0]["rss_mib"])
    return records,summary

if __name__=="__main__":
    rec,summary=compare(int(sys.argv[1]))
    Path("service-samples.jsonl").write_text("".join(json.dumps(x,sort_keys=True)+"\n" for x in rec))
    Path("service-summary.json").write_text(json.dumps(summary,indent=2)+"\n")
    print({k:v for k,v in summary.items() if k!="runs"})

