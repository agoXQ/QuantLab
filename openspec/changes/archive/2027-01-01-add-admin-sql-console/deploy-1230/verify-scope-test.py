"""Regression for backup scope on the retained discovery plan. No database or customer rows."""
import json, sys, runpy
from pathlib import Path
from types import SimpleNamespace

h = Path(__file__).resolve().parent
t = SimpleNamespace(**runpy.run_path(str(h / sys.argv[1])))
p = json.loads(Path(sys.argv[2]).read_bytes())
scope = t.approved(p)
selected = t.selected(scope)
assert len(selected)==7 and sum(map(len,scope.values()))==38
assert not any(n.startswith("replay_pack.") for l in selected.values() for n in l)
print("38 business tables; 7 archives; no replay_pack")
def fixture(db,names):
    oids = {x["schema"]+"."+x["table"]:x["oid"] for x in p.get(db,[]) if x["delete"]}
    hdr = [f";     dbname: {db}", ";     Format: CUSTOM", ";     Dumped by pg_dump version: 16.16"]
    for n in names:
        obj=n.replace("."," ")
        hdr += [f"1; 1259 {oids.get(n,6789)} TABLE {obj} owner", f"2; 0 {oids.get(n,6789)} TABLE DATA {obj} owner"]
    seq = {oid:f"public seq_{oid}" for x in p.get(db,[]) if x["delete"] and x.get("schema")!="replay_pack" for oid in x["sequence"]}
    if db==t.CONTROL:seq[100]="ql_console event_seq_seq"
    for oid,obj in seq.items():
        hdr += [f"3; 1259 {oid} SEQUENCE {obj} owner", f"4; 0 0 SEQUENCE SET {obj} owner"]
    return ("\n".join(hdr)+"\n").encode()
def reject(f):
    try:f()
    except t.base.Refused:return
    raise AssertionError("damaged TOC accepted")
for db,names in selected.items():
    toc=fixture(db,names)
    check=lambda data:t.check_toc(data,db,names,p.get(db,[]))
    check(toc)
    reject(lambda:check(toc.replace(b" TABLE DATA ",b" MISSING ",1)))
    reject(lambda:check(toc+b"5; 1259 1234 TABLE replay_pack bars owner\n"))
    if b" SEQUENCE SET " in toc:
        reject(lambda:check(toc.replace(b" SEQUENCE SET ",b" MISSING ",1)))
    if db!=t.CONTROL:
        oid=str(next(iter(scope[db].values()))["oid"]).encode()
        reject(lambda:check(toc.replace(b" "+oid+b" TABLE ",b" 0 TABLE ",1)))
print("PASS all 7 TOCs; reject extra table, omitted data, wrong OID, missing sequence values")
