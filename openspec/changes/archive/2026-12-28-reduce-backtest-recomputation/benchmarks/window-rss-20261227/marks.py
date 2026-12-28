import csv,json,sys,statistics
from pathlib import Path
M=1048576
def load(f):
 r=list(csv.DictReader(open(f+'/marks.csv')))
 for a in r:
  for k in a:
   if k not in ('event','phase'):a[k]=int(a[k])
  a['committed']=a['sys']-a['released']
 return r
def report(f):
 a=load(f); marks=[r for r in a if r['event']=='mark'];forced=[r for r in a if r['event']=='forced']
 print(f,len(a),round(a[-1]['maxrss']/M,2),'MiB',len(marks),'markers',len(forced),'forced')
 if forced:
  for r in forced:
   if r['window']!=8:print(r['window'],r['phase'],r['rows'],r['capRows'],*(round(r[k]/M,1) for k in ('live','objects','scan','goal','committed','maxrss')))
  return
 for k in ('live','goal','objects','committed','unused','free'):
  r=max(a,key=lambda r:r[k]);print(k,round(r[k]/M,1),r['window'],r['phase'])
 rises=[]; events=[]
 for prev,r in zip(a,a[1:]):
  if r['cycles']!=prev['cycles']:events.append((round(r['live']/M,1),r['window'],prev['phase']))
  if r['maxrss']>prev['maxrss'] and r['maxrss']>300*M:rises.append((r['window'],prev['phase'],round(r['maxrss']/M,1),round((r['maxrss']-prev['maxrss'])/M,1),round(r['objects']/M),round(r['free']/M),round(r['unused']/M),round(r['committed']/M)))
 print('high GC live',sorted(events,reverse=True)[:9])
 print('new RSS', sorted(rises,key=lambda p:-p[3])[:6])
 for ph in ('beforeLoad','loaded','beforeMerge','mergeHalf','indexed','played','tailHalf','tailEnd','afterTail','handoff'):
  group=[(n['allocs']-r['allocs'])/M for r,n in zip(marks,marks[1:]) if 3<=r['window']<=21 and r['phase']==ph]
  if group:print(ph,round(statistics.median(group),2),end=" ")
 print()
if __name__=='__main__':
 for f in sys.argv[1:]:report(f)
