from plan import *
out=pathlib.Path(sys.argv[1])
def data(n):return json.loads((out/'raw'/(n+'.json')).read_bytes())['items']
days=sorted([t for t,x in data('cal') if str(x)=='1' and t<='20261211'],reverse=True)
assert days[0]=='20261211' and all({x[1] for x in data('index_'+c)}>=set(days[:60]) for c in ['000001.SH','000300.SH','000905.SH','000852.SH'])
def months(n):
 for m in sorted({t[:6] for t in days[:n]},reverse=True):
  a=[t for t in days[:n] if t.startswith(m)]
  yield m,min(a),max(a)
def daily(ds):
 for t in ds:
  for api,cols in [('daily','ts_code,trade_date,close,pre_close'),('adj_factor','ts_code,trade_date,adj_factor'),('bak_basic','ts_code,trade_date,name,list_date')]:
   req(api,api+'_'+t,cols,trade_date=t)
if __name__=='__main__':
 for m,l,r in months(309):
  req('suspend_d','halt_'+m,'ts_code,trade_date,suspend_type,suspend_timing',start_date=m+'01',end_date=r)
 for m,l,r in months(83):
  for c in ['000300.SH','000905.SH','000852.SH']:req('index_weight','pool_'+c+'_'+m,'index_code,con_code,trade_date,weight',index_code=c,start_date=m+'01',end_date=r)
 daily(days[:309])
