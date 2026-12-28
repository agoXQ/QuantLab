"""Follow-up after identifying diverging scan behavior by physical order."""
from query import *
import measure,query
standard=queries
def variants(name):
    if name not in ['preF','preU']:
        yield from standard(name)
        return
    yield prep(pool+' SELECT * FROM pool ORDER BY code',[quote(codes)])
    stmt="SELECT b.stock_code,"+cols+pred.replace('b.stock_code=p.code','b.stock_code=ANY($1::text[])')
    if name=='preF':stmt+=" ORDER BY b.stock_code"
    for i in range(0,len(codes),128):
        yield prep(stmt,[quote(codes[i:i+128]),lit(start),lit(ds[-1]),"'price-test'"])
query.queries=measure.queries=variants
def inspect_extra(name):
    statements=variants(name)
    next(statements)
    stmt=next(statements)
    out=json.loads(sql('BEGIN READ ONLY;SET LOCAL statement_timeout=90000;EXPLAIN (ANALYZE,BUFFERS,TIMING OFF,FORMAT JSON) '+stmt+';COMMIT;'))[0]
    Path(name+'.plan.json').write_text(json.dumps(out,indent=2)+'\n')
    print(name,round(out['Execution Time'],2),out['Plan']['Temp Written Blocks'])
if __name__=='__main__':
    for key in ['preF','preU']:inspect_extra(key)
    path=Path('extra')
    path.mkdir(exist_ok=False)
    meter=measure.meter=sp.Popen(['docker','exec','-i',db,'bash','-c',Path('meter.sh').read_text()],stdin=sp.PIPE,stdout=sp.PIPE,text=True,bufsize=1)
    seq=0
    try:
        for trial,series in enumerate([['preA','preF','preU'],['preU','preF','preA'],['preF','preA','preU']],1):
            for name in series:
                seq+=1
                measure.measure(name,trial,seq,path)
    finally:
        meter.stdin.write('bye\n');meter.stdin.flush();meter.wait(timeout=5)
    print("COMPLETE",seq)
