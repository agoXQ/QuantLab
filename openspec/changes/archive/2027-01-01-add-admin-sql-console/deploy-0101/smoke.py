"""Read-only public routes and negative SQL checks. No login/token synthesis."""
from pathlib import Path
import sys,json,subprocess,hashlib,urllib.parse,re
from html.parser import HTMLParser
def need(cond,why):
    if not cond: raise ValueError(why)
def get(path,code=200,secure=True,post=False,session=False):
    origin='https://quantlab.wang'
    host=origin if secure else 'http://quantlab.wang'
    cmd=['curl','--noproxy','*','--silent','--show-error','--max-time','9','--resolve',
         'quantlab.wang:'+('443' if secure else '80')+':127.0.0.1','-i','-w','\n%{http_code}',host+path]
    if post:cmd+=['-H','Origin: '+origin,'-H','Content-Type: application/json',
                  '-H','X-QuantLab-Control: 1','--data-binary','{}']
    if session:
        cmd+=['-H','X-SQL-Session: '+'A'*43]
    data,num=subprocess.check_output(cmd).rsplit(b'\n',1)
    need(int(num)==code,path+' '+num.decode())
    header,body=data.split(b'\r\n\r\n',1)
    return header.lower(),body
def base():
    for unit in ['gateway','market','user','backtest','billing','community','formula','notification',
                 'portfolio','ranking','strategy','training']:
        subprocess.run(['systemctl','is-active','--quiet','quantlab@'+unit],check=True)
    for unit in ['quantlab-mcp','nginx']:
        subprocess.run(['systemctl','is-active','--quiet',unit],check=True)
    subprocess.run(['nginx','-t'],check=True)
    for url in ['http://127.0.0.1:8000/healthz','http://127.0.0.1/healthz']:
        subprocess.run(['curl','-fsS','--max-time','5',url],stdout=subprocess.DEVNULL,check=True)
    get('/healthz')
    d=json.loads(get('/api/v1/dashboard/metrics')[1])
    need(d['code']==0 and 'today_backtests' in d['data'],'dashboard')
    need(b'application/json' in get('/.well-known/oauth-authorization-server')[0],'MCP')
    print('PASS RPC services, MCP, nginx, health, dashboard')
def web():
    root=Path('/var/www/quantlab/current').resolve(strict=True)
    index=(root/'index.html').read_bytes()
    for path in ['/','/admin/sql','/admin/monitor']:
        h,b=get(path)
        need(b'text/html' in h and b==index,'wrong page '+path)
    assets=re.findall(rb'(?:href|src)="(/assets/[-_a-zA-Z0-9.]+\.(?:css|js))"',index)
    need(assets,'no web assets')
    for a in set(assets):
        path=a.decode()
        h,b=get(path)
        need((b'javascript' if path.endswith('.js') else b'text/css') in h and
             b==(root/path[1:]).read_bytes(),'asset mismatch')
    print('PASS public web and deep links',root.name,len(set(assets)),hashlib.sha256(index).hexdigest())
def access(enabled):
    path='/api/v1/admin/sql/access'
    get(path,403)
    get(path,403,False,True)
    h,b=get(path,401 if enabled else 200,True,True)
    need(b'no-store' in h and b'application/json' in h,'cache/content')
    j=json.loads(b)
    need(j.get('reason')=='LOGIN_REQUIRED' if enabled else j['data']['enabled'] is False,'flag')
    for op in ('open','catalog','query','preview','confirm','cancel','status','history','revoke'):
        for session in (False,True):
            correct = enabled and (session == (op!='open'))
            h,body=get('/api/v1/admin/sql/'+op,401 if correct else 403,True,True,session)
            need(b'no-store' in h and b'application/json' in h,'private response headers')
            need(json.loads(body)['reason']==('LOGIN_REQUIRED' if correct else 'DENIED'),'anonymous '+op)
    print('PASS HTTP, anonymous, cache, POST, flag',enabled)
if __name__=='__main__':
    base()
    if sys.argv[1]!='base': web()
    if sys.argv[1] in ('closed','open'):access(sys.argv[1]=='open')
