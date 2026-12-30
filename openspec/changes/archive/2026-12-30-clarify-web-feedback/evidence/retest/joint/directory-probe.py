import json
from urllib.request import build_opener, ProxyHandler
from urllib.error import HTTPError
from pathlib import Path
server=Path("live62.log").read_text().split("SIDEBAR_ORIGIN=",1)[1].split()[0].strip()
assert server.startswith("http://127.0.0.1:")
opener=build_opener(ProxyHandler({}))
def read(q, expect=200):
    try:
        response=opener.open(server+"/api/v1/markets/securities?"+q,timeout=5)
    except HTTPError as err:
        response=err
    with response:
        body=json.load(response)
        assert response.status==expect,(q,response.status,body)
        assert body["code"]==(0 if expect==200 else 10001),(q,body)
        data=body.get("data") or {}
        print(q, response.status,body['code'],data.get('applied_exchange'),data.get('total'),[r['stock_code'] for r in data.get('items',[])],data.get('location'))
        return data
def codes(d):
    return [r['stock_code'] for r in d['items']]
for keyword in ('','&keyword=002'):
    d=read('page=1&page_size=1&exchange=SZSE'+keyword)
    assert d['applied_exchange']=='SZSE' and codes(d)==['002493']
assert codes(read('page=1&page_size=1'))==['600232']
assert codes(read('page=1&page_size=10&keyword=60046'))==['600466','600467','600468']
for market in ['SSE','SZSE','BSE']:
    d=read('page=1&page_size=10&keyword=60046&exchange='+market)
    assert d['applied_exchange']==market and codes(d)==[] and d['total']==0
scope='page_size=9&exchange=SZSE&keyword=002'
found=[]
for page,count in [(1,9),(2,9),(3,2)]:
    d=read(scope+'&page='+str(page))
    assert d['page']==page and len(d['items'])==count and d['total']==20
    assert all(r['exchange']=='SZSE' for r in d['items']) and d['applied_exchange']=='SZSE'
    found.extend(codes(d))
assert found==['002493','002654']+['002%03d'%i for i in range(1,19)]
for i,step,status,j in [(0,-1,'boundary',0),(8,1,'found',9),(9,-1,'found',8),(19,1,'boundary',19)]:
    d=read(scope+'&anchor_code='+found[i]+'&step='+str(step))
    assert d['location']==dict(anchor_position=i+1,status=status,position=j+1)
    assert codes(d)[j%9]==found[j] and d['applied_exchange']=='SZSE'
d=read(scope+'&anchor_code=600232')
assert d['location']==dict(anchor_position=0,position=0,status='missing') and codes(d)==found[:9]
for market in ['','szse','XX','SSE&exchange=BSE']:
    read('page=1&page_size=10&exchange='+market,400)
    read('anchor_code=002493&page_size=9&exchange='+market,400)
d=read('limit=15&exchange=XX')
assert len(d['items'])==15 and 'applied_exchange' not in d
print('24 stock directory HTTP assertions passed')
