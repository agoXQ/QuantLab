"""Pair runtime/metrics with separate live resident samples, not ru_maxrss."""
from marks import load,M
import csv,statistics,bisect
from pathlib import Path
root=Path(__file__).resolve().parent
windows=[]
for tag in ['m1','m2','m3']:
    d=root/tag
    with (d/'rss.csv').open() as f:
        rss=[(int(r['ns']),int(r['rss'])) for r in csv.DictReader(f)]
    a=load(str(d))
    marks=[x for x in a if x['event']=='mark']
    print(tag,'first load to persistence, cycles and allocated MiB',marks[-1]['cycles']-marks[0]['cycles'],round((marks[-1]['allocs']-marks[0]['allocs'])/M,2))
    for x in a:
        i=bisect.bisect_left(rss,(x['ns'],))
        t,n=min(rss[max(0,i-1):i+1],key=lambda v:abs(v[0]-x['ns']))
        x['resident']=n
        x['distance']=abs(t-x['ns'])/1e6
    print(tag,'max pairing distance ms',max(x['distance'] for x in a))
    print('window, phase, difference ms, resident, maxrss, live, goal, objects, free, unused, sys-released (MiB)')
    def brief(x):
        return (x['window'],x['phase'],round(x['distance'],2),
                *(round(x[k]/M,2) for k in ['resident','maxrss','live','goal','objects','free','unused','committed']))
    for stat in ['live','objects','resident','free']:
        print('at peak',stat,brief(max(a,key=lambda x:x[stat])))
    print('last',brief(a[-1]))
    for w in range(1,23):
        pts=[r for r in a if r['window']==w]
        marks={r['phase']:r for r in pts if r['event']=='mark'}
        row=dict(tag=tag,window=w,elapsed_ms=(marks['handoff']['ns']-marks['beforeLoad']['ns'])/1e6,
                 cycles=marks['handoff']['cycles']-marks['beforeLoad']['cycles'])
        for name in ['live','objects','resident','free','unused','committed','goal']:
            row['max_'+name+'_mib']=max(x[name] for x in pts)/M
        for field,start,stop in [('load','beforeLoad','loaded'),('merge','beforeMerge','indexed'),('play','indexed','played'),('tail','played','afterTail')]:
            row[field+'_alloc_mib']=(marks[stop]['allocs']-marks[start]['allocs'])/M
        windows.append(row)
    print('median allocated in W3-21',*(round(statistics.median(x[field+'_alloc_mib'] for x in windows if x['tag']==tag and 3<=x['window']<=21),2) for field in ['load','merge','play','tail']))
with (root/'windows.csv').open('w') as f:
    writer=csv.DictWriter(f,fieldnames=windows[0].keys())
    writer.writeheader()
    writer.writerows(windows)
