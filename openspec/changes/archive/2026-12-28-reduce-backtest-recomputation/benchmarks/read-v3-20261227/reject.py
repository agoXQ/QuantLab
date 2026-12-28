"""Isolated negative controls, preserving all raw measurements."""
import json, pathlib, shutil, sys, tempfile
import replay_read_bench as r
from test_replay_read_bench import PLAN,series
from sql.summarize import report, walk
from pathlib import Path

def check():
    bad=series()
    assert r.report(bad,PLAN)['within_limits']
    bad[1]['counters']['ordinary_projected']=0
    result=r.report(bad,PLAN)
    assert not result['within_limits']
    print('disabled projection',result['failures'])
    bad=series()
    for row in bad:
        if row['workload']=='research' and row['version']=='candidate' and row['state']=='cold':
            row['counters']['spool_bytes']*=2
            row['counters']['stage_file_written_bytes']*=2
    result=r.report(bad,PLAN)
    assert 'stock/research/cold: app_written_bytes' in result['failures']
    print('spool transfer',result['failures'])
    with tempfile.TemporaryDirectory() as tmp:
        target=Path(tmp)/"trial"
        shutil.copytree('sql/trial4',target)
        assert not report(Path(sys.argv[1]),target)['issues']
        path=target/'date-packed-0027.json'
        obj=json.loads(path.read_text())
        for node in walk(obj['plan'][0]['Plan']):
            if node.get('Relation Name')=='market_bar':
                node['Node Type']='Seq Scan'
        path.write_text(json.dumps(obj))
        issues=report(Path(sys.argv[1]),target)['issues']
        assert ['date','packed','full scan',27] in issues
        print('repeated full scan',issues)

if __name__=='__main__':
    check()
