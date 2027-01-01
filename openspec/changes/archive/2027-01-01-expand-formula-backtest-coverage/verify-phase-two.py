"""用获准的 2026-12-25 样本独立核对二期逐项执行结果。参数依次为行情 CSV、当日 daily CSV、Go JSON 日志及 phase_two.txt。"""
import sys,json,re
from decimal import Decimal
from pathlib import Path
import csv,math
bars=[list(map(float,row[2:])) for row in csv.reader(open(sys.argv[1])) if row[0]=='300750']
assert len(bars)==2075
o,h,l,c,v,a=map(list,zip(*bars))
def smooth(xs,k):
 y=[xs[0]]
 for x in xs[1:]:y.append(y[-1]*(1-k)+x*k)
 return y
d=[x-y for x,y in zip(smooth(c,2/3),smooth(c,.5))]
e=smooth(d,2/3)[-1]
delta=[x-y for x,y in zip(c[1:],c)]
tr=[max(x,z)-min(y,z) for x,y,z in zip(h[1:],l[1:],c)]
up=h[2]+l[2]>=h[0]+l[0]
s,b=(min(l[:3]),max(h[:3])) if up else (max(h[:3]),min(l[:3]))
k=.02
for i in range(3,len(c)):
 turn=0
 s+=k*(b-s)
 s=min(s,*l[i-2:i]) if up else max(s,*h[i-2:i])
 if (up and l[i]<s) or (not up and h[i]>s):
  s,b=(max(b,h[i]),l[i]) if up else (min(b,l[i]),h[i])
  up=not up
  turn=1 if up else -1
  k=.02
 elif (up and h[i]>b) or (not up and l[i]<b):
  b=h[i] if up else l[i]
  k=min(.2,k+.02)
expected={}
for names,x in [('AMA DMA',smooth(c,.25)[-1]),('EMA EXPMA EXPMEMA',smooth(c,.5)[-1]),('SMA MEMA',smooth(c,1/3)[-1]),('TMA',smooth(c,.5)[-1]/2),('MACD MACD_DIF',d[-1]),('MACD_DEA',e),('MACD_HIST',2*(d[-1]-e)),('ATR',smooth(tr,1/3)[-1]),('RSI',100*smooth([max(0,x) for x in delta],1/3)[-1]/smooth(list(map(abs,delta)),1/3)[-1]),('SAR',s),('SARTURN',turn),('CALCSTOCKINDEX',sum(c[-20:])/20),('DYNAINFO',sum(a[-3:])),('VALUEWHEN SECURITY INDUSTRY_AVG',c[-1]),('LOWRANGE',next(i for i,x in enumerate(c[::-1]) if x<=c[-1] and i)),('TOPRANGE',next(i for i,x in enumerate(c[::-1]) if x>=c[-1] and i))]:
 for name in names.split():expected[name]=x

assert min(c)>0 and c[-1]>100 and c[-2]<o[-2] and c[-1]>o[-1]
daily=list(csv.reader(open(sys.argv[2])))
assert len(set(x[0] for x in daily))==len(daily)==5577
expected.update(
 BARSLAST=0,BARSLASTCOUNT=1,BARSLASTS=1,BARSSINCE=len(c)-1,FILTER=int((len(c)-1)%3==0),
 SUMBARS=1,SUMBARSX=1,TFILTER=1,TTFILTER=1,
 FINANCE=float(Decimal('462724.9686')*10000),DIVFACTOR=1.9568,
 ADVANCE_RATIO=int(c[-1]>206.41),INDUSTRY_RANK=1,
 LEVEL1HYBLOCK=len('电力设备'.encode('gbk')),MOREHYBLOCK=len('锂电池'.encode('gbk')),
 LIMIT_UP_COUNT=int(c[-1]>=247.69),INDEX_CLOSE=3902.8422,
 TOTALHQINFO=float(sum(Decimal(x[3]) for x in daily)/100000))
data={}
for line in open(sys.argv[3]):
 r=json.loads(line)
 t=r.get('Test','')
 if not t.startswith(('TestPhaseTwo/','TestPhaseTwoSample/')):continue
 x=data.setdefault(t,{})
 if r['Action']=='pass': x['pass']=True
 x.update(re.findall(r'(value|lookback|fill|date)=([^\s]+)',r.get('Output','')))
assert len(data)==82 and len(expected)==41
names=set()
for line in open(sys.argv[4]):
 name,want,expr=line.strip().split(' ',2)
 names.add(name)
 f=data['TestPhaseTwo/'+name]
 p=data['TestPhaseTwoSample/'+name]
 assert f['pass'] and p['pass'] and f['fill']=='49' and p['fill']=='206.2'
 assert f['date']=='2025-02-10' and p['date']=='2026-12-25'
 assert abs(float(f['value'])-float(want))<=1e-8
 assert math.isclose(float(p['value']),expected[name],abs_tol=1e-8,rel_tol=1e-12),(name,p,expected[name])
 print('|{}|\x60{}\x60|{}|{}|{}|{}|{}|{}|'.format(name,expr,want,f['value'],format(expected[name],'.15g'),p['value'] if name!='FILTER' else '0（抑制）',p.get('lookback','全史'),p['fill']))
assert names==set(expected)=={x.split('|')[2] for x in Path(__file__).with_name('prd.md').read_text().splitlines() if '|打通|' in x}

