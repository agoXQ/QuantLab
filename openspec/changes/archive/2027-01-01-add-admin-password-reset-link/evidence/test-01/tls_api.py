"""Only drives the loopback QA fixture created by tls_fixture."""
from tls_fixture import A, D, N, run, sql
import os, json, ssl, secrets, time, urllib.request as req, urllib.error, re
from concurrent.futures import ThreadPoolExecutor
site=(A/'origin').read_text()
assert re.fullmatch(r'https://127\.0\.0\.1:\d+',site)
ctx=ssl._create_unverified_context()
secrets_used=[]
def marker():
    val=secrets.token_hex(12)
    secrets_used.append(val)
    return val
def call(path,body=None,auth=None,want=(200,),origin=site):
    headers={'Origin':origin,'Content-Type':'application/json'}
    if auth:headers['Authorization']='Bearer '+auth['access_token']
    r=req.Request(site+'/api/v1/'+path,data=None if body is None else json.dumps(body).encode(),headers=headers)
    try:resp=req.urlopen(r,context=ctx,timeout=10)
    except urllib.error.HTTPError as ex:resp=ex
    raw=resp.read()
    out=json.loads(raw) if raw and raw.startswith(b'{') else {}
    assert resp.status in want,(path,want,resp.status,out.get('reason'),out.get('code'))
    if 'password-reset' in path:
        assert resp.headers.get('Cache-Control')=='no-store'
        assert out['request_id']==resp.headers.get('X-Request-Id')
        if resp.status!=200:assert 'data' not in out
    return resp.status,out.get('data') or out
def email(n):return 'fixture'+str(n)+'@example.org'
def register(n,p):
    s,d=call('users/register',dict(username='subject'+str(n),email=email(n),password=p),want=(201,))
    assert int(d['user_id'])==n
def login(n,p):
    s,d=call('users/login',dict(email=email(n),password=p))
    assert int(d['user_id'])==n
    secrets_used.extend([d['access_token'],d['refresh_token']])
    return d
adm='admin/password-reset/'
pub='password-reset/'
def lookup(a,n):
    s,d=call(adm+'lookup',dict(email=email(n).upper()),a)
    assert d['found'] and d['target_id']==str(n) and email(n) not in str(d)
    return d
def prepare(a,n,p):
    d=lookup(a,n)
    assert d['eligible']
    prev=d.get('latest',{}).get('issue_id')
    return dict(email=email(n),target_id=str(n),proof=d['proof'],proof_until=d['proof_until'],previous_id=prev,verified=True,method='PRIOR_PRIVATE',reason='REISSUE' if prev else 'FORGOT',admin_password=p)
def issue(a,n,p):
    start=time.monotonic()
    s,d=call(adm+'issue',prepare(a,n,p),a)
    assert d['link'].startswith(site+'/reset-password#token=')
    tok=d['link'].split('=')[-1]
    secrets_used.append(tok)
    print('issued target',n,'lookup+issue_ms',int((time.monotonic()-start)*1000),flush=True)
    return tok,d['latest']['issue_id']
def complete(tok,p,want=(200,),auth=None):
    s,d=call(pub+'complete',dict(token=tok,password=p,confirmation=p),auth,want)
    if s==200:assert d==dict(completed=True)
    return s,d
def check_logs():
    time.sleep(.2)
    audit=sql("select coalesce(json_agg(a)::text,'[]') from auth_reset_audit a")
    layers={'audit':audit,'app':run('docker','exec',N,'sh','-c','cat /qa/user.log /qa/gateway.log'),'proxy':run('docker','logs',N),'pg':run('docker','logs',D)}
    hashes=sql("select password_hash from app_user").splitlines()
    for src,lines in layers.items():
        exposed=sum(bool(m and m in lines) for m in secrets_used+hashes)
        print('log',src,'markers',len(secrets_used+hashes),'matches',exposed)
        assert not exposed,src
    assert 'LINK_HOLDER' in audit and 'PRIOR_PRIVATE' in audit
    assert sql("select count(*) from (select request_id from auth_reset_audit group by request_id having count(*) filter(where result='START')<>1 or count(*) filter(where result<>'START')=0) t")=='0'
    print('audited requests',sql("select count(distinct request_id) from auth_reset_audit"))
