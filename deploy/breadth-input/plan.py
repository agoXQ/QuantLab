import json,sys,pathlib
def req(a,n,cols,**p):
 print(json.dumps(dict(Name=n,Api=a,Fields=cols,Params=dict(limit=6000,offset=0,**p))))
if __name__=='__main__':
 req('trade_cal','cal','cal_date,is_open',exchange='SSE',start_date='20240101',end_date='20261214')
 for s in 'LDP':req('stock_basic','stock_'+s,'ts_code,name,exchange,list_status,list_date,delist_date',list_status=s)
 for c in ['000001.SH','000300.SH','000905.SH','000852.SH']:req('index_daily','index_'+c,'ts_code,trade_date,close',ts_code=c,start_date='20260801',end_date='20261214')
