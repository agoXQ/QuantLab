import json
from pathlib import Path
def need(ok,what):
    if not ok:raise RuntimeError(what)
def validate_rows(output):
    rows=[]
    for row in output:
        if row.startswith('{'):
            meta=json.loads(row)
            need(meta.get('level')=='stat' and meta.get('caller')=='stat/usage.go:61' and meta.get('content','').startswith('CPU: '),'unrecognized probe message')
            continue
        rows.append(row)
    need(rows[:3]==['pool=000792,600000 kept="600000" excluded="000792" empty=false','pool=000792,600145 kept="" excluded="000792,600145" empty=true','pool=600000 kept="600000" excluded="" empty=false'],'three pools')
    need(len(rows)==11,'window count')
    for i,(first,last,count,pool,verified,removed,gaps) in enumerate([(2021,2022,172,5028,2208314,0,820),(2023,2024,241,5309,2450119,0,97),(2025,2025,241,5327,1255768,1,31),(2026,2026,241,4946,1180498,401,1691)]):
        prefix=f'start={first}-01-01 end={last}-12-31 '
        need(rows[3+i].startswith(prefix+f'strict=false candidates={pool+removed+count} flags={count} checked_pool={pool+removed} daily_removed={removed} remaining={pool} ') and f' verified={verified} unknown=0 ' in rows[3+i],'research evidence')
        need(rows[7+i].startswith(prefix+f'strict=true candidates=5588 flags=241 checked_pool=5347 coverage=PRICE_GAP gaps={gaps} opening=not_evaluated '),'strict evidence')
    return rows
def smoke():
    note('smoke.json',validate_rows(execute(probe,'verify')))

lines=Path(__file__).with_name("switch.log").read_text().splitlines()
rows=[r.split(' ',1)[1] for r in lines if 'T' in r[:15] and r.split(' ',1)[-1].startswith(('pool=','start=','{'))]
assert len(rows)>11
assert len(validate_rows(rows))==11
print(f'passed 3 pools, 8 windows, {len(rows)-11} stats')
for bad in [rows[:-1],rows+['extra'],rows+['{"level":"error"}'],[x.replace(" unknown=0 "," unknown=1 ") for x in rows],rows+[rows[0]], [x.replace("gaps=1691","gaps=0") for x in rows]]:
    try:validate_rows(bad)
    except RuntimeError:continue
    raise AssertionError('invalid evidence passed')
print('rejected missing, extra, error log, unknown price, duplicate, wrong strict gap')

