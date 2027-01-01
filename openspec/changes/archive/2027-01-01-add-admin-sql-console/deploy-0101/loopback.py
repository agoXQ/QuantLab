"""Route smoke.access through the exported Gateway's loopback httptest server. HTTP-only proxy rules simulated."""
import runpy,sys,urllib.request,urllib.error
src,origin,enabled=sys.argv[1:]
assert origin.startswith('http://127.0.0.1:')
access=runpy.run_path(src)['access']
seen=[]
def get(path,code=200,secure=True,post=False,session=False):
    assert path.startswith('/api/v1/admin/sql/')
    if not secure or not post:
        assert code==403
        return b'',b''
    headers={'Origin':'https://quantlab.wang','Content-Type':'application/json','X-QuantLab-Control':'1'}
    if session:headers['X-SQL-Session']='A'*43
    req=urllib.request.Request(origin+path,data=b'{}',headers=headers)
    try:r=urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req,timeout=4)
    except urllib.error.HTTPError as e:r=e
    with r:
        assert r.code==code,(path,session,r.code,code)
        seen.append((path.split('/')[-1],session,code))
        return str(r.headers).lower().encode(),r.read()
access.__globals__['get']=get
access(enabled=='true')
print(seen)
