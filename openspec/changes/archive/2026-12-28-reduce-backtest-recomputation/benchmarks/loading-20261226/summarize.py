"""Read saved samples with no connection to either database."""
from pathlib import Path
import json, statistics as st, hashlib, sys
modes="ref01 tail01 lean01 sql01 stream01 stream02 ref02 web01 direct01".split()
def extract(path):
    log=path.read_text()
    assert '\nPASS\n' in log and '\nfinish ' in log, path
    [row]=[json.loads(line[14:]) for line in log.splitlines() if line.startswith('REPLAY_SAMPLE ')]
    assert row['ok'] and not row['failures'] and not row['duplicate_charges'],path
    return row
def check(row,prior):
    assert (row["input_digest"],row["output_digest"],row["resource_digest"])==(prior["input_digest"],prior["output_digest"],prior["resource_digest"])
    assert {k:v for k,v in row.items() if k.startswith("slot_")}=={k:v for k,v in prior.items() if k.startswith("slot_")}
prior=extract(Path(sys.argv[1])/'cand01.log')
rows={}
summary={}
for name in modes:
    row=extract(Path(name+'.log'))
    rows[name]=row
    m=name[:-2]
    c=row["counters"]
    batch=row["workload"]=="batch"
    assert row["reports"]==row["submitted"]==(5 if batch else 1)
    assert c["raw_retained"]==0
    f=Path(m+".test")
    if f.exists(): assert hashlib.sha256(f.read_bytes()).hexdigest()==row["binary_sha256"]
    if batch:
        check(row,prior)
        assert (c["source_scans"],c["source_rows"],c["windows"],c["blocks"],c["block_reads"],c["used"],c["history_rows"])==(1,6820000,110,62,1345,34100000,32025000)
        assert (c["publish_calls"],c["verify_calls"],c["load_calls"]+c.get("hit_calls",0))==(310,620,415)
        assert c["block_read_bytes"]==sum(c.get(k+"_bytes",0) for k in ["publish","verify","hit","load"])
        assert c["index_rows"]==(34100000 if m=="stream" else 66125000)
        assert (c["decodes"],c.get("carry_hits",0),c["decoded"])==((415,0,45725000) if m=="ref" else (310,105,34100000))
        assert c["block_read_bytes"]==(232994665+1035*32 if m in ("sql","stream") else 1011495895)
    else:
        check(row,rows["web01"])
        assert c["batch_calls"]==880 and c["ordinary_rows"]==6520000 and c.get("decodes",0)==0
    a={k:v/1e9 for k,v in row["stages"].items()}
    a.update({k[:-3]:v/1e9 for k,v in c.items() if k.endswith("_ns")})
    a.update(total=row["elapsed_ns"]/1e9,alloc_GiB=row["allocated_bytes"]/2**30,rss_MiB=row["rss_bytes"]/2**20,reply_MiB=c.get("block_read_bytes",0)/2**20)
    if batch:
        a["verify_publish"]=sum(a[k] for k in ("verify_fetch","verify_hash","publish_fetch","publish_hash"))
        a["read"]=sum(a.get(k,0) for k in ("load_fetch","load_hash","hit_fetch","hit_hash"))
        a["remaining"]=a["load"]-sum(a.get(k,0) for k in ("read","inflate","gob","filter","carry","merge","cal","index"))
    summary[name]=a
    print(name,*[round(a.get(k,0),3) for k in ('total','preparation','load','verify','provider','read','inflate','gob','filter','carry','cal','index','merge','remaining','alloc_GiB','rss_MiB','reply_MiB','range','scan')])
for m in ["ref","stream"]:
    summary[m+"_mean"]={k:st.mean([summary[m+"01"][k],summary[m+"02"][k]]) for k in summary[m+"01"]}
for k in ['load','total','alloc_GiB','rss_MiB','verify','reply_MiB','provider']:
    a,b=summary['ref_mean'][k],summary['stream_mean'][k]
    print(k,round(a,4),round(b,4),round((b/a-1)*100,2))
Path('summary.json').write_text(json.dumps(summary,indent=2,sort_keys=True)+'\n')
Path('samples.jsonl').write_text(''.join(json.dumps(dict(sample=k,**v),sort_keys=True)+'\n' for k,v in rows.items()))

