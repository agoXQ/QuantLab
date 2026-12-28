"""Verify saved evidence offline. Run with Python 3 -B in testdata/."""
from pathlib import Path
import hashlib, json, sys, subprocess, tempfile
from extra import variants
root=Path(__file__).resolve().parent
assert Path.cwd()==root and __debug__
summary=json.loads(Path('summary.json').read_text())
positions=['sql01','dates/sql02','extra','dates/extra']
assert list(summary)==positions
history=Path('../../history-20261226')
with tempfile.TemporaryDirectory() as tmp:
    subprocess.run([sys.executable,'-B',str(root/'history.py'),str(history.resolve())],cwd=tmp,stdout=subprocess.DEVNULL,check=True)
    assert (Path(tmp)/'history.json').read_bytes()==Path('history.json').read_bytes()
    subprocess.run([sys.executable,'-B',str(root/'summarize.py'),*[str(root/d) for d in positions]],cwd=tmp,stdout=subprocess.DEVNULL,check=True)
    rebuilt=json.loads((Path(tmp)/'summary.json').read_text())
    assert all(rebuilt[str(root/d)]==summary[d] for d in positions)
seen={}
count=n=sample=0
for path in positions:
    rows=[json.loads(s) for s in Path(path,'samples.jsonl').read_text().splitlines()]
    assert sorted(set(r['trial'] for r in rows))==[1,2,3]
    assert [r['order'] for r in rows]==list(range(1,len(rows)+1))
    for r in rows:
        v=r['variant']
        if v not in seen:
            qs=list(variants(v))
            statement='BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; SET LOCAL statement_timeout=90000;\n'+''.join('COPY ('+q+') TO STDOUT;\n' for q in qs)+'COMMIT;\n'
            seen[v]=hashlib.sha256(statement.encode()).hexdigest(),len(qs)
        assert seen[v]==(r['sha'],r['queries'])
        assert not (r['oom'] or r['throttles']) and r['gap_ms']<150
        assert (r['temp_files']>0)==(r['temp_total']>0)==(r['temp']>0)==(v=='preA')
        sample+=r['samples']
    n+=len(rows)
refs={}
for src,layout,addon in [('compare.log','sql01','extra'),('dates/compare.log','dates/sql02','dates/extra')]:
    lines=Path(src).read_text().splitlines()
    exp=set(summary[layout])|set(summary[addon])
    assert lines[-1]=='OK '+str(len(exp)) and {x.split()[0] for x in lines[:-1]}==exp
    for line in lines[:-1]:
        label,qty,size,moves,chunks,us,rev,sort,width,meta,content=line.split()
        pre=label.startswith('pre')
        assert int(qty)==(6820000 if pre else 6520000)
        assert refs.setdefault(pre,(meta,content))==(meta,content)
        assert int(moves)==int(rev)+int(sort)
        count+=1
assert count==22 and n==72 and sample==4442
print(n,'timed samples,',sample,'resource readings,',count,'separate output checks verified')
