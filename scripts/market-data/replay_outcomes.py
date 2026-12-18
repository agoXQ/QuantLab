"""Post-run diagnostics over a local immutable research export. Never feed decisions."""
import csv,gzip,json,statistics,sys
from pathlib import Path
from datetime import date
from collections import Counter,defaultdict

def main(root,out):
    jobs=defaultdict(lambda:defaultdict(list))
    for line in (root/'observations').open():
        k,j,*fields=json.loads(line)
        jobs[j][k].append(fields)
    assert sorted(jobs)==list(range(45,51))
    sessions=[r[0] for r in jobs[45]['log']]
    assert len(sessions)==1455 and sessions==sorted(set(sessions))
    daynum={d:i for i,d in enumerate(sessions)}
    epoch=date(2000,1,1)
    offset={(date.fromisoformat(d)-epoch).days:i for i,d in enumerate(sessions)}
    horizon=[1,3,5,10,20]
    needed=defaultdict(set)
    for j,v in jobs.items():
        assert [r[0] for r in v['log']]==sessions==[r[0] for r in v['pos']]
        for i,(_,a,*_) in enumerate(v['log']):
            for z in a or []:
                needed[z['stock_code']].update(i+h for h in horizon)
    px={}
    with gzip.open(root/'prices.gz','rt') as src:
        for line in src:
            c,data=line.strip().split('|')
            if c not in needed:continue
            for cell in data.split(';'):
                if not cell:continue
                d,o,x=cell.split(',')
                i=offset.get(int(d))
                if i in needed[c] and float(o)>0 and float(x)>0:px[c,i]=(float(o),float(x))
    tables={}
    def emit(name,cols,row):
        tables.setdefault(name,[cols]).append(row)
    for j,v in sorted(jobs.items()):
        name='V'+str(j-44)
        order={(d,c):s for d,c,side,s,_ in v['ord'] if side=='BUY'}
        buckets=defaultdict(list)
        denom=Counter()
        for i,(d,a,*_) in enumerate(v['log']):
            for z in a or []:
                c=z['stock_code']
                tag={'FILLED':'实际买入','REJECTED':'拒单'}.get(order.get((d,c)),z['reason'])
                for group in ['留存信号',tag]:
                    for h in horizon:
                        denom[group,h]+=1
                        if (c,i+1) in px and (c,i+h) in px:
                            buckets[group,h].append(px[c,i+h][1]/px[c,i+1][0]-1)
        for (g,h),n in sorted(denom.items()):
            a=buckets[g,h]
            emit('signals',['版本','任务','样本','交易日数','日志数','双端有行情','平均收益率','中位数','正收益占比'],
                 [name,j,g,h,n,len(a),*([statistics.mean(a),statistics.median(a),sum(x>0 for x in a)/len(a)] if a else ['','',''])])
            if h==5 and g in ['留存信号','实际买入','not_selected'] and a:
                print(name,g,len(a),round(statistics.mean(a)*100,3),round(statistics.median(a)*100,3))
        fills=defaultdict(list)
        for d,*r in v['fill']:fills[d].append(r)
        book={}
        bycode=Counter()
        closed=[]
        commission=tax=slip=fees5=turnover=0
        for i,(d,positions,mv,total) in enumerate(v['pos']):
            for c,side,pr,q,com,tax0,s in fills[d]:
                commission+=com;tax+=tax0;slip+=s;fees5+=com==5;turnover+=pr*q
                r=book.setdefault(c,[d,0,0,0,0,0,0])
                raw=pr*q
                cash=(-raw if side=='BUY' else raw)-com-tax0
                bycode[c]+=cash
                r[1]+=q if side=='BUY' else -q
                r[2]+=cash;r[3]+=com;r[4]+=tax0;r[5]+=s
                if side=='BUY':r[6]+=raw+com
                assert r[1]>=0
                if not r[1]:
                    closed.append(r[2])
                    emit('cycles',['版本','任务','证券','首次成交','清仓','交易日间隔','买入资金含佣金','佣金','印花税','价内滑点','净损益','同成交路径成本前损益'],
                         [name,j,c,r[0],d,i-daynum[r[0]],r[6],r[3],r[4],r[5],r[2],sum(r[2:6])])
                    del book[c]
            active={r['stock_code']:r for r in positions or []}
            for c in list(book):
                if c not in active:del book[c]
            for c,p in active.items():
                assert p['quantity']==book[c][1]
                emit('positions',['版本','任务','交易日','证券','首次成交','持仓交易日含首日','股数','市价','市值','权重'],[name,j,d,c,book[c][0],i-daynum[book[c][0]]+1,p['quantity'],p['market_price'],p['market_value'],p['market_value']/total])
        for c,p in active.items():bycode[c]+=p['market_value']
        net=total-100000
        cost=commission+tax+slip
        print(j,'reconcile',net-sum(bycode.values()),'net',net,'cost',cost,'floor',fees5,'fills',len(v['fill']))
        assert abs(net-sum(bycode.values()))<max(1,turnover*.00001)
        for c,p in bycode.most_common():
            emit('symbols',['版本','任务','证券','净损益含期末持仓市值'],[name,j,c,p])
        emit('costs',['版本','任务','净损益','佣金','印花税','价内滑点','总成本','同成交路径成本前损益','成本占亏损','成交额','5元佣金笔数','成交笔数','闭合周期数','盈利周期平均盈利','亏损周期平均亏损','重建残差'],
            [name,j,net,commission,tax,slip,cost,net+cost,cost/-net,turnover,fees5,len(v['fill']),len(closed),statistics.mean(x for x in closed if x>0),statistics.mean(x for x in closed if x<0),net-sum(bycode.values())])
    out.mkdir(exist_ok=True)
    for name,rows in tables.items():
        with (out/(name+'.csv')).open('w',encoding='utf-8-sig',newline='') as f:csv.writer(f).writerows(rows)

if __name__=='__main__':main(Path(sys.argv[1]),Path(sys.argv[2]))
