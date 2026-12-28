"""Reconcile event order, geometry, row counts and cycle/phase boundaries.
No current worker data is fabricated for instrumentation only available in v4.
"""
import bisect
import csv
import json
from pathlib import Path
import sys

from replay_window_bench import parse_gc, report
from replay_profile import measure

root=Path(__file__).resolve().parent
def js(p):return json.loads(p.read_text())
def rows(p):
    with p.open() as f:
        return [{k:v if k in ('phase','event') else int(v) for k,v in row.items()} for row in csv.DictReader(f)]
def write(path,items):
    with path.open('w') as f:
        dst=csv.DictWriter(f,fieldnames=items[0].keys())
        dst.writeheader()
        dst.writerows(items)

def phases(n):
    return ('beforeLoad decode loaded beforeMerge mergeHalf indexed played '+
            ('tailHalf tailEnd ' if n<22 else '')+'afterTail handoff'+(' persist' if n==22 else '')).split()

def check_events(d,c):
    events=[json.loads(x) for x in (d/'events.jsonl').read_text().splitlines()]
    assert [x['Phase'] for x in events]==[p for i in range(1,23) for p in phases(i)], d
    by_phase=lambda name: [x['Stats'] for x in events if x['Phase']==name]
    chunks=by_phase('decode')
    for key,total in dict(Decoded='decoded',Materialized='used',CarryHits='carry_hits',Buffered='decode_buffered_rows',
                          Allocations='decode_allocations',Copied='decode_copied_rows',Moved='decode_moved_rows').items():
        assert sum(s[key] for s in chunks)==c.get(total,0), (d,key)
    assert sum(s['Parts'] for s in chunks)==c['decodes']+c['carry_hits']
    assert all(s['OldRefs']==2500 for s in by_phase('tailHalf'))
    assert all(s['OldRefs']==1 for s in by_phase('tailEnd'))
    for i,dec in enumerate(chunks):
        start=by_phase('beforeLoad')[i]
        history=305000 if i else 0
        assert start['Capacity']==start['Rows']==history
        assert (start['FromDay'],start['ToDay'])==(dec['FromDay'],dec['ToDay'])
        expected=5000*(120 if i==0 else 44 if i==21 else 60)
        assert dec['Rows']==dec['Materialized']==expected and dec['Stocks']==5000
        for k in ['loaded','beforeMerge']:
            item=by_phase(k)[i]
            assert item['Rows']==expected and item['Capacity']==dec['Capacity']
        for k in ['indexed','played']:
            item=by_phase(k)[i]
            assert item['Rows']==item['Capacity']==expected+history
        assert by_phase('indexed')[i]['Shared']==4999
        for k in ['afterTail','handoff']:
            item=by_phase(k)[i]
            assert item['Rows']==item['Capacity']==(305000 if i<21 else 0) and not item['OldRefs']
            if k=='afterTail':assert item['Copied']==item['Rows']
    assert sum(s['Shared'] for s in by_phase('indexed'))==c['window_shares']
    assert sum(s['Built']+s['Verified'] for s in by_phase('indexed'))==c['index_rows']

def check_probe(d,r,detailed):
    pts=rows(d/'marks.csv')
    marks=[s for s in pts if s['event']=='mark']
    assert [(m['window'],m['phase']) for m in marks]==[(i,n) for i in range(1,23) for n in phases(i) if n!='decode']
    assert all(a['cycles']<=b['cycles'] and a['ns']<=b['ns'] for a,b in zip(pts,pts[1:]))
    assert marks[0]['cycles']==r['gc_start'] and marks[-1]['cycles']==r['gc_end']
    assert marks[-1]['allocs']-marks[0]['allocs']==r['window_allocated_bytes']
    if r['counters'].get('window_detached'):check_events(d,r['counters'])
    points=[]
    if detailed:
        curve=rows(d/'rss.csv')
        times=[x['ns'] for x in curve]
        assert times[0]<=marks[0]['ns']<=marks[-1]['ns']<=times[-1]
        assert max(b-a for a,b in zip(times,times[1:]))<=500000000
        for s in pts:
            t=s['ns'];pos=bisect.bisect_left(times,t)
            x=min(curve[max(0,pos-1):pos+1],key=lambda x:abs(t-x['ns']))
            points.append(dict(**s,rss=x['rss'],delta_ns=x['ns']-t,committed=s['sys']-s['released']))
        write(d/'aligned.csv',[p for p in points if p['event']!='tick'])
    if r['kind']=='forced':
        forced=[s for s in points if s['event']=='forced']
        assert len(forced)==21 and forced[-1]['forcedCycles']==42
        assert len(list(d.glob('*.pprof')))==11
        return
    r['gc_log']=(d/'gc.log').read_text()
    gc=parse_gc(r['gc_log'],r['gc_start'],r['gc_end'])
    assert gc==r['gc'] and not pts[-1]['forcedCycles']
    peak=gc['max_pause_cycle']
    s=next(t for t in pts if t['cycles']>=peak)
    i=next(j for j,m in enumerate(marks) if m['cycles']>=peak)
    info=dict(tag=r['tag'],variant=r['variant'],start=r['gc_start'],end=r['gc_end'],
        pause_window=marks[i]['window'],pause_interval=marks[i-1]['phase']+' to '+marks[i]['phase'],
        nearest_cycle_gap=s['cycles']-peak,allocated=r['window_allocated_bytes'],
        **{k:v for k,v in gc.items() if k!='process'},**{'process_'+k:v for k,v in gc['process'].items()})
    if detailed:
        peak=max(points,key=lambda x:x['rss'])
        info.update({('rss_peak_'+k):v for k,v in peak.items()})
        info.update(max_abs_offset_ns=max(abs(x['delta_ns']) for x in points),
                    rss_samples=len(times),rss_mean_interval_ns=(times[-1]-times[0])//(len(times)-1))
    return info

def check(name):
    folder=root/name
    plan=js(folder/'plan.json')
    records=[]
    traces=[]
    for path in folder.glob('*/record.json'):
        r=js(path)
        r["read_profile"]=js(path.parent/"profile.json")
        assert all(r[k]==v for k,v in measure(r["read_profile"],r).items())
        if r['kind']!='plain':
            t=check_probe(path.parent,r,name in ('final','follow','forced'))
            if t:traces.append(t)
        records.append(r)
    assert records
    if traces:write(folder/'cycles.csv',sorted(traces,key=lambda r:r['tag']))
    if plan['mode'] in ('final','segments'):
        result=report(sorted(records,key=lambda r:r['events']['begin']),plan)
        assert result==js(folder/'report.json') and result['status']!='blocked',result.get('failures')
    if name=='forced':assert len(records)==2
    print('checked',name,len(records),'rows',len(traces),'traces')
if __name__=='__main__':
    for name in sys.argv[1:]:check(name)
