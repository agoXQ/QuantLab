"""Separate read-only plan inspection after all measured samples, aggregate nodes only."""
from pathlib import Path
import sys,re,json,subprocess,hashlib
repo=Path(sys.argv[1])/'app/market/infrastructure/postgres'
tick=chr(96)
def constant(code,name):
    return re.search('const '+name+' = '+tick+'([^'+tick+']+)'+tick,code).group(1)
def quote(codes):
    assert all(re.fullmatch('[0-9]{6}',x) for x in codes)
    return "'{"+','.join(codes)+"}'"
pool=Path('universe').read_text().splitlines()
assert len(pool)==5166 and hashlib.sha256(Path('universe').read_bytes()).hexdigest()==json.loads(Path('universe.json').read_text())['pool_digest']
def explain(label,query,args):
    call="PREPARE sample AS "+query+"; EXPLAIN (ANALYZE, BUFFERS, SUMMARY, TIMING OFF, FORMAT JSON) EXECUTE sample("+','.join(args)+");"
    run=subprocess.run(['docker','exec','-i','ql-real-history-20261226','psql','-qXAt','-U','press','-d','quotes','-v','ON_ERROR_STOP=1'],input="BEGIN READ ONLY;SET LOCAL statement_timeout='120s';"+call+"ROLLBACK;",text=True,capture_output=True)
    if run.returncode:raise ValueError(run.stderr.splitlines()[0][:125])
    plan=json.loads(run.stdout)[0]
    fields=('Node Type','Actual Rows','Actual Loops','Workers Planned','Workers Launched','Sort Method','Sort Space Used','Sort Space Type','Temp Read Blocks','Temp Written Blocks','Shared Hit Blocks','Shared Read Blocks','Relation Name','Index Name','Peak Memory Usage','Disk Usage','HashAgg Batches','Strategy','Worker Number')
    def clean(x):
        y={k:x[k] for k in fields if k in x}
        for k in ['Plans','Workers']:
            if k in x:y[k]=[clean(p) for p in x[k]]
        return y
    result=dict(label=label,plan=clean(plan['Plan']),elapsed_ms=plan['Execution Time'],query_sha256=hashlib.sha256(query.encode()).hexdigest())
    Path(label+'-plan.json').write_text(json.dumps(result,indent=2)+'\n')
    def brief(x):
        if x.get('Node Type') in ('WindowAgg','Sort','Aggregate','Gather Merge','Gather','Incremental Sort') or 'Worker Number' in x:
            print(label,x.get('Node Type','worker'),*(x.get(k,'-') for k in ('Actual Loops','Actual Rows','Temp Written Blocks','Strategy','Sort Method','Sort Space Used','Sort Space Type','Disk Usage')))
        for k in ('Plans','Workers'):
            for p in x.get(k,[]):brief(p)
    brief(result['plan'])
daily=(repo/'daily_window.go').read_text()
where="stock_code = ANY($1) AND period = $2 AND trade_date >= $3 AND trade_date <= $4 AND data_version = $5"
source=" FROM market_bar WHERE "+where
cols=constant(daily,'batchColumns')
recent=" FROM (SELECT "+cols+", ROW_NUMBER() OVER (PARTITION BY stock_code ORDER BY trade_date DESC) AS rn"+source+") ranked WHERE rn <= $6"
stmt=constant(daily,'dailyProof')+" SELECT "+constant(daily,'batchProjection')+", direct FROM (SELECT "+cols+", true AS direct"+source+" AND (SELECT ok FROM eligible) UNION ALL (SELECT "+cols+", false AS direct"+recent+" LIMIT (SELECT CASE WHEN ok THEN 0 END FROM eligible))) recent_bars ORDER BY stock_code,trade_date"
explain('daily',stmt,[quote(pool[:128]),"'day'","'2021-01-04'","'2021-04-02'","'tdx-none-64e4a632'",'10000'])
cov=(repo/'coverage.go').read_text()
chunks=cov.split('const coverageByRange = coveragePool + ',1)[1].split(tick)
assert chunks[2]==' + packedCoverage + '
stmt=constant(cov,'coveragePool')+chunks[1]+constant(cov,'packedCoverage')+chunks[3]
explain('coverage',stmt,[quote(pool),"'2020-10-09'","'2025-12-31'","'tdx-none-64e4a632'",'false','false'])
