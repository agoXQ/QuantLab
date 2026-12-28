from query import *
from pathlib import Path
import os
p=Path('dates')
p.mkdir(exist_ok=False)
for f in ['query.py','measure.py','meter.sh']:
    t=Path(f).read_text()
    if f!='meter.sh':
        t=t.replace("'quotes'","'quotes_date'").replace('-d quotes ','-d quotes_date ')
        t=t.replace("['preA','preL','preS','preB128','preR','D-128','N-128','U-128','NU-128','NU-256','NU-512']","['preA','preS','preB128','preR','D-128','NU-128','NU-256']")
    (p/f).write_text(t)
os.symlink('../sql',p/'sql')
src=Path('schema-source.sql').read_text()
src=src.replace("FROM security CROSS JOIN trading_calendar CROSS JOIN LATERAL","FROM trading_calendar d CROSS JOIN LATERAL (SELECT stock_code FROM security WHERE d.trade_date IS NOT NULL ORDER BY stock_code OFFSET 0) ss CROSS JOIN LATERAL").replace("ALTER DATABASE quotes SET","ALTER DATABASE quotes_date SET")
(p/'schema.sql').write_text(src)
sp.run(['docker','exec',db,'createdb','-U','postgres','quotes_date'],check=True)
with (p/'seed.log').open('w') as log:
    sp.run(cmd[:-1]+['quotes_date'],input=src,text=True,stdout=log,stderr=sp.STDOUT,check=True)
    probe="SHOW transaction_read_only; SELECT attname,correlation FROM pg_stats WHERE tablename='market_bar' AND attname IN ('trade_date','stock_code');"
    meta=sp.check_output(cmd[:-1]+['quotes_date','-c',probe],text=True)
    log.write(meta)
    print(meta,flush=True)
    assert 'trade_date|1' in meta and meta.startswith('on')

