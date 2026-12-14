from blocks import *
from collections import Counter,defaultdict
import datetime,csv,re,math
def dt(t):return datetime.datetime.strptime(t,'%Y%m%d').date()
cal=dict(data('cal'))
assert len(cal)==(dt('20261214')-dt('20240101')).days+1
master=defaultdict(list)
for st in 'LDP':
 for r in data('stock_'+st):
  assert r[3]==st
  master[r[0]].append(r)
life={c:(rows[0][4],max(r[5] or '' for r in rows) or '99999999') for c,rows in master.items()}
halt=defaultdict(dict)
for path in sorted((out/'raw').glob('halt_*.json')):
 for c,t,k,v in data(path.stem):
  assert t[:6]==path.stem[-6:] and t in days and k in ('R','S')
  halt[t].setdefault(c,[]).append((k,v))
def full(t):return {c for c,v in halt[t].items() if ('S',None) in v or ('S','') in v}
def required():
 n=309
 while True:
  h=Counter(c for t in days[59:n] for c in full(t))
  if 309+max(h.values())<=n:return n
  n=309+max(h.values())
def read(api,t):
 x=data(api+'_'+t)
 assert x and all(a[1]==t for a in x) and len(x)==len(set(a[0] for a in x)) and len(x)<6000
 return {r[0]:r[2:] for r in x}
def audit():
 n=required()
 print('dates',days[0],days[59],n,days[n-1],Counter(c for t in days[59:n] for c in full(t)).most_common(3))
 gaps=Counter();seen=Counter();stats=[];issues=[];proofs=[]
 evidence={r['code']:r for r in csv.DictReader((out.parent/'issuance-v8.csv').open())}
 for t in days[:n]:
  if not (out/'raw'/('bak_basic_'+t+'.json')).exists():continue
  m,q,f=map(lambda a:read(a,t),['bak_basic','daily','adj_factor'])
  a={c for c,(l,r) in life.items() if l<=t<r}
  s=full(t);allh=set(halt[t]);unknown=m.keys()-life.keys()
  def issue(reason,c):
   gaps[reason]+=1;seen[(reason,c)]+=1;issues.append([t,reason,c,m.get(c),q.get(c),f.get(c),halt[t].get(c),master.get(c)])
  for c in unknown:
   if c in evidence and m[c][0]==evidence[c]['name'] and not m[c][1] and t<='20261211' and c not in q and c not in allh and c not in f:
    proofs.append([t,c,m[c][0],evidence[c]['source_ref']])
   else:issue('缺主档',c)
  for reason,codes in [('主档有效但名单缺失',a-m.keys()),('名单外报价',q.keys()-a),('无行情且无全天停牌',a-q.keys()-s),('缺因子',a-f.keys()),('报价且全天停牌',s&q.keys()),('名单外停复牌',allh-a)]:
   for c in codes:issue(reason,c)
  for c,(name,l) in m.items():
   if l and c in life and l!=life[c][0]:issue('上市日期不同',c)
  for c,v in f.items():
   if not v[0] or v[0]<=0:issue('因子异常',c)
  for c,v in q.items():
   if not v[0] or v[0]<=0:issue('报价异常',c)
  stats.append([t,len(m),len(a),len(q),len(s),len(f),len(f.keys()-a),len(unknown)])
 print('days',len(stats),'gaps',gaps,seen.most_common(10),'proof candidates',len(proofs))
 for name,head,rows in [('coverage',['日期','历史名单','主档有效','日线','全天停牌','因子','额外因子','缺主档'],stats),('exceptions',['日期','问题','代码','名单','行情','因子','停复牌','主档'],issues),('issuance-review',['日期','代码','名字','首次发行依据'],proofs)]:
  with (out/(name+'.csv')).open('w',encoding='utf-8-sig',newline='') as file:
   z=csv.writer(file);z.writerow(head);z.writerows(rows)
if __name__=='__main__':audit()
