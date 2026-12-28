"""Run ablations first. Preserve every plan, invalid sample and threshold violation."""
from paired import *
from replay_window_bench import report
def screen(meter,build,name,only):
    disabled=','.join(i for i in ('detach','exact','share','segments') if i not in only)
    paired(meter,name,build,'p0',disabled,['plain'],5)
    rows=collect(here/name)
    assert len(rows)==10
    results={}
    for v in ('base','candidate'):
        group=[r for r in rows if r['variant']==v]
        for row in group:
            for path,key,expected in [('detach','window_detached',21),('exact','window_exact',105000),('share','window_shares',109978)]:
                assert row['counters'].get(key,0)==(expected if v=='candidate' and path in only else 0),key
            assert not row['counters'].get('decode_segment_windows',0)
        results[v]=dict(peak=max(r['rss_bytes'] for r in group),allocated=statistics.median(r['allocated_bytes'] for r in group),time=statistics.median(r['elapsed_ns'] for r in group))
    save(here/name/'result.json',results)
    print('p0',name,results,flush=True)
def main():
    build=sys.argv[1]
    with Monitor(container) as meter:
        for phase in sys.argv[2:]:
            if phase in ('share','detach','exact','all'):
                screen(meter,build,'part'+phase,['share','detach','exact'] if phase=='all' else [phase])
            if phase=='segments':
                paired(meter,'segments',build,'segments','')
            if phase in ('final','follow'):
                paired(meter,phase,build,'final','')
            if phase=='forced':
                paired(meter,'forced',build,'attribution','',['forced'],1)
if __name__=='__main__':main()
