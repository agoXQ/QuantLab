from pathlib import Path
import re,json,sys,hashlib,datetime as dt,subprocess as sp
db="ql-pgdiag-20261226-2317"
cmd=['docker','exec','-i',db,'psql','-XAtq','-v','ON_ERROR_STOP=1','-U','postgres','-d','quotes_date']
tick=chr(96)
def const(text,key):
    return re.search('const '+key+' = '+tick+'([^'+tick+']+)'+tick,text).group(1)
def prep(source,sub):
    return re.sub(r'\$(\d+)',lambda m:sub[int(m[1])-1],source)
daily=Path('sql/daily_window.go.txt').read_text()
cov=Path('sql/coverage.go.txt').read_text()
pool=const(cov,'coveragePool')
packed=const(cov,'packedCoverage')
proof=const(daily,'dailyProof')
def extract(key):
    seg=cov.split('const '+key+' = coveragePool + ',1)[1].split(tick)
    assert seg[2]==' + packedCoverage + '
    return pool+seg[1]+packed+seg[3]
wide=extract('coverageByRange')
lateral=extract('coverageByCode')
pred=" FROM market_bar b WHERE b.stock_code=p.code AND b.trade_date BETWEEN $2::date AND $3::date AND b.period='day' AND b.data_version=$4"
outer=" FROM (SELECT * FROM pool ORDER BY code OFFSET 0) p ORDER BY p.code"
scalar=pool+" SELECT p.*, (SELECT "+packed+pred+") AS data"+outer
# One separate same-view metadata query for the column-stream cost probe.
cols="b.trade_date-date '2000-01-01',b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,b.adj_factor"
stream="SELECT p.code,x.* FROM (SELECT code FROM unnest($1::text[]) c(code) ORDER BY code OFFSET 0) p CROSS JOIN LATERAL (SELECT "+cols+pred+" ORDER BY b.trade_date DESC OFFSET 0) x"
def quote(codes):
    return "'{"+','.join(codes)+"}'"
codes=['%06d'%i for i in range(1,5001)]
days=[dt.date(2020,9,1)+dt.timedelta(i) for i in range(1948)]
days=[d.isoformat() for d in days if d.weekday()<5]
ds=[d for d in days if d>='2021-01-01']
assert len(ds)==1304 and ds[-1]=='2025-12-31'
start=days[days.index(ds[0])-60]
def lit(v):return "'"+v+"'"
def queries(variant):
    if variant.startswith("pre"):
        n=int(variant[4:]) if variant.startswith('preB') else 5000
        text=wide if variant.startswith('preB') else dict(preA=wide,preL=lateral,preS=scalar,preR=stream)[variant]
        if variant=='preR':yield prep(pool+' SELECT * FROM pool ORDER BY code',[quote(codes)])
        for i in range(0,5000,n):
            yield prep(text,[quote(codes[i:i+n]),lit(start),lit(ds[-1]),"'price-test'",'false','false'])
        return
    v,n=variant.split('-')
    n=int(n)
    # D14's eligibility proof and guarded ranked alternative stay together.
    base=const(daily,'batchColumns')
    projection=const(daily,'batchProjection')+', direct'
    if 'N' in v:
        base='stock_code,trade_date,open_price,high_price,low_price,close_price,volume,amount'
        projection=projection.replace('trade_date,period,','trade_date,').split('COALESCE(adj_factor')[0]+'direct'
    source=' FROM market_bar WHERE stock_code = ANY($1) AND period = $2 AND trade_date >= $3 AND trade_date <= $4 AND data_version = $5'
    recent=' FROM (SELECT '+base+', ROW_NUMBER() OVER (PARTITION BY stock_code ORDER BY trade_date DESC) AS rn'+source+') ranked WHERE rn <= 10000'
    stmt=proof+' SELECT '+projection+' FROM (SELECT '+base+', true AS direct'+source+' AND (SELECT ok FROM eligible) UNION ALL (SELECT '+base+', false AS direct'+recent+' LIMIT (SELECT CASE WHEN ok THEN 0 END FROM eligible))) recent_bars'
    if 'U' not in v: stmt+=' ORDER BY stock_code,trade_date'
    for i in range(0,len(ds),60):
        dayslice=ds[i:i+60]
        for j in range(0,len(codes),n):
            yield prep(stmt,[quote(codes[j:j+n]),"'day'",lit(dayslice[0]),lit(dayslice[-1]),"'price-test'"])
def sql(s):
    p=sp.run(cmd,input=s,text=True,capture_output=True)
    if p.returncode:raise ValueError(p.stderr[:260])
    return p.stdout.strip()
def walk(node):
    yield node
    for p in node.get('Plans',[]):yield from walk(p)
def explain(name):
    statements=queries(name)
    q=next(statements)
    if name=='preR':q=next(statements)
    out=json.loads(sql('BEGIN READ ONLY;SET LOCAL statement_timeout=90000;EXPLAIN (ANALYZE,BUFFERS,TIMING OFF,FORMAT JSON) '+q+';COMMIT;'))[0]
    plan=out["Plan"]
    for node in walk(plan):
        for key in ('Filter','Index Cond','Recheck Cond','One-Time Filter'):
            if len(node.get(key,''))>400: node[key]='[synthetic codes omitted]'
    Path(name+'.plan.json').write_text(json.dumps(out,indent=2)+'\n')
    print(name,round(out['Execution Time'],1),plan['Actual Rows'],plan['Temp Written Blocks'],plan['Shared Hit Blocks'],plan['Shared Read Blocks'],[(n['Node Type'],n['Actual Loops'],n.get('Sort Method'),n.get('Peak Memory Usage')) for n in walk(plan) if n.get('Relation Name')=='market_bar' or n['Node Type'] in ('Aggregate','WindowAgg','Sort')],flush=True)
if __name__=='__main__':
    for name in sys.argv[1:]:explain(name)
