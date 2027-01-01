"""Re-pin metadata in two read-only verifiers. No grants, mutations or changes of authorization."""
from pathlib import Path
import re,json,hashlib,sys
def need(x):
    if not x: raise ValueError("unexpected discovery or source")
def sha(data): return hashlib.sha256(data).hexdigest()
INPUTS={18:'459f89ed27d200dd95b90acea1933146d35ea66e7cb8900a34240ea4ad1003d3',
        24:'da3285e15d39530b5098be53bfd4916182cb35426109aee422f9f1184e468a96'}
def update(num,src,changes):
    need(num in INPUTS and sha(src)==INPUTS[num] and src.startswith(b'BEGIN READ ONLY;'))
    s=src.decode()
    old,=re.findall(r"decode\('([a-f0-9]+)','hex'\)",s)
    base=json.loads(bytes.fromhex(old))
    db=base[0]['database']
    rows={(e['schema'],e['table']):e for e in base[1:]}
    additions={'market_ingest.forward_calendar','market_ingest.suspension_correction'}
    need(set(changes)==(additions if num==24 else {'public.backtest_order','public.backtest_report'}))
    for name,row in changes.items():
        key=(row['schema'],row['table'])
        need(name=='.'.join(key) and row['database']==db)
        if num==18:
            need(dict(rows[key],version=row['version'])==row and not row['delete'])
        else:
            need(key not in rows)
        rows[key]=row
    live=[base[0]]+[rows[key] for key in sorted(rows)]
    new=json.dumps(live,ensure_ascii=True,allow_nan=False).encode().hex()
    s=s.replace(old,new)
    if num==24:
        check=' AND o."schema" <> \'replay_pack\''
        need(s.count(check)==1)
        # Only compute the original rights after verifying the full new catalog.
        s=s.replace(check,check+''' AND NOT (o."schema"='market_ingest'
     AND o."table" IN ('forward_calendar','suspension_correction'))''')
        extra="""IF EXISTS (
 SELECT FROM pg_roles r CROSS JOIN pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE r.rolname=ANY(roles) AND n.nspname='market_ingest'
 AND c.relname IN ('forward_calendar','suspension_correction') AND (
 has_any_column_privilege(r.oid,c.oid,'SELECT,INSERT,UPDATE,REFERENCES')
 OR has_table_privilege(r.oid,c.oid,'DELETE,TRUNCATE,TRIGGER'))
) THEN RAISE EXCEPTION 'new market objects unexpectedly accessible'; END IF;
"""
        s=s.replace('END $acl$;',extra+'END $acl$;')
    return s.encode()
if __name__=='__main__':
    root,dest=map(Path,sys.argv[1:])
    raw=(dest/'delta.json').read_bytes()
    need(sha(raw)=='f1844ebff569181d947e8e13d383b4687bf570d20eb56d253bd0ce9a19017361')
    for num,db in ((18,'quantlab_backtest'),(24,'quantlab_market_data')):
        data=update(num,(root/f'{num}-verify-{db}-check.sql').read_bytes(),json.loads(raw)[db])
        print(num,sha(data))
        with (dest/f'check-{num}.sql').open('xb') as f:f.write(data)
