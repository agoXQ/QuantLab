"""Independently re-assemble service digest framing and reject any slot mismatch.

Run one input set and strategy configuration per invocation. Supply plain worker
logs or the complete paired JSONL. Repeated records are intentionally counted.
"""
import sys, hashlib,json
from pathlib import Path

def check(flag, reason):
    if not flag:
        raise ValueError(reason)
def arc(b):
    return json.dumps(b, ensure_ascii=False, separators=(",",":")).encode()
def check_one(row):
    n=row["submitted"]
    slots=row["trace_slots"]
    check(n==len(slots)==row["reports"],"trace coverage differs")
    check(row.get("first_difference","missing") is None,"result indicates mismatch")
    signal=hashlib.sha256()
    body=hashlib.sha256((row["output_digest"]+"\n").encode())
    for i,slot in enumerate(slots):
        for name in ["days","evaluations","observer_ns"]:
            check(slot[name]>0,f"slot {i}: missing {name}")
        for k,name in enumerate(["days","orders","trades","days",None]):
            count=row[f"slot_{i}_table_{k}"]
            check(count==(1 if name is None else slot[name]),f"slot {i}: {name} count")
        check(not slot.get("error"),f"slot {i}: {slot.get('error')}")
        for h,k in [(signal,"signal_digest"),(body,"trace_digest")]:
            check(len(bytes.fromhex(slot[k]))==32,"wrong digest length")
            h.update(f"{i} {slot[k]}\n".encode())
    if n>1:
        pairs=row["trace_comparisons"]
        check([p["slot"] for p in pairs]==list(range(1,n)),"comparison coverage")
        # Go JSON emits fields in declaration order. Floating-point exponent
        # formatting can differ across runtimes, so compare business fields
        # below and verify the digest from the worker when needed.
        chunks=[]
        def go_float(x):
            k=repr(float(x))
            if "e" in k:
                if 1e-6<=abs(x)<1e21:
                    from decimal import Decimal
                    return format(Decimal(k),"f")
                k=k.replace("e-0","e-")
            if k.endswith(".0"):k=k[:-2]
            return k
        for p in pairs:
            check(p["level"] in ("full","conditional","incomparable"),"invalid comparison level")
            a={k:p[k] for k in ("slot","level","reasons","changed")}
            chunk=arc(a)
            if "delta_pp" in p:chunk=chunk[:-1]+b',"delta_pp":'+go_float(p["delta_pp"]).encode()+b'}'
            chunks.append(chunk)
        body.update(b'['+b','.join(chunks)+b']')
    check(sum(s["observer_ns"] for s in slots)==row["observer_ns"],"observer sum")
    check(signal.hexdigest()==row["ordered_signal_digest"],"invalid signal frame")
    check(body.hexdigest()==row["ordered_trace_digest"],"invalid trace frame")

def main(paths):
    refs={}
    ns={}
    total=0
    for p in paths:
        for line in Path(p).read_text().splitlines():
            if line.startswith("REPLAY_SAMPLE "):line=line[14:]
            if not line.startswith("{"):continue
            r=json.loads(line)
            for row in [r,r.get("warmup")]:
                if not row or row["workload"]=="v2":continue
                w=row["workload"]
                try:
                    check_one(row)
                    ref=refs.setdefault(w,row)
                    check(row["input_digest"]==ref["input_digest"],"input mismatch")
                    for i,s in enumerate(row["trace_slots"]):
                        for k in ("days","evaluations","raw_signals","decision_signals","orders","trades","signal_digest","trace_digest"):
                            val=ref["trace_slots"][i][k]
                            check(s[k]==val,f"{w} slot {i} {k}: {s[k]} vs {val}")
                    for k in ("output_digest","ordered_signal_digest","ordered_trace_digest","trace_comparisons"):
                        check(row.get(k)==ref.get(k),f"{w}: {k} mismatch")
                except (KeyError,ValueError,IndexError) as e:
                    raise RuntimeError(f"{p} {w} {row.get('version')} {row.get('state')} pair={row.get('pair')}: {e}") from e
                ns.setdefault((w,row["version"]),[]).append((row["observer_ns"],row["elapsed_ns"]))
                total+=1
    check(total>0,"no service samples")
    for key,v in ns.items():
        print(*key, len(v),"samples observed_ms",round(sum(n for n,_ in v)/1e6,2),
              "inside_elapsed_pct",round(100*sum(n for n,_ in v)/sum(t for _,t in v),3))
    print(total,"worker traces checked (not an acceptance decision)")
if __name__=="__main__":
    main(sys.argv[1:])
