import os,sys,subprocess as sp,hashlib,json,pathlib,time,shlex,urllib.request as req,urllib.error as err
P=pathlib.Path
d=P(__file__).resolve().parent
main=P('/Users/agoxq/Documents/Project/QuantLab')
name='add-admin-password-reset-link'
dev='/Users/agoxq/Documents/Project/QuantLab/../AiNativeDevFlow/bin/devflow'
trees=[P('/Users/agoxq/.devflow/worktrees/a12dca1a5859ed74dee1b8d8/QuantLab'),P('/Users/agoxq/.devflow/worktrees/3b8fba0d3ad6df82fb797b7e/QuantLab-FE')]
builds=[P('/Users/agoxq/.devflow/test-runs/admin-reset-0101-03-b-final'),P('/Users/agoxq/.devflow/test-runs/admin-reset-0101-03-f-build')]
data=[json.loads((d/(k+'-prod.json')).read_text()) for k in 'bf']
rid=[json.loads((d/(k+'-scope.json')).read_text())['releaseId'] for k in 'bf']
def need(x,label):
    if not x:raise RuntimeError(label)
def cli(i,action,step):
    k='bf'[i]
    inp=k+'-prod.json'
    args=[dev,'check' if action=='production' else 'release','--action',action,'--root',str(trees[i]),'--change-root',str(main),'--change',name,'--release',rid[i],'--json','--input',str(d/inp)]
    if action=='production':args+=['--observed-base',data[i]['observed']['base']]
    res=sp.run(args,cwd=trees[i],stdout=sp.PIPE,timeout=75)
    (d/(k+'-'+step+'.json')).write_bytes(res.stdout)
    obj=json.loads(res.stdout)
    need(res.returncode==0 and obj['allowed'] and obj['releaseId']==rid[i],step)
    if action=='begin':need(obj['state']=='ready' and obj['next']=='deploy' and obj['operationId']==data[i]['execution']['attempt'], 'new intent')
    print(step,k,'PASS',flush=True)
def sync(tag):
    for i,t in enumerate(trees):
        h=data[i]['observed']['main']
        with (d/(tag+'.log')).open('ab') as out:sp.run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],cwd=t,stdout=out,stderr=out,check=True,timeout=45)
def manifest(p,prefix):
    result={}
    for s in p.read_text().splitlines():
        h,n=s.split('  ',1)
        need(n.startswith(prefix),'path')
        result[n[len(prefix):]]=h
    return result
def digest(b):return hashlib.sha256(b).hexdigest()
bm=manifest(d.parent/'test-02/b-release.sha256','')
fm=manifest(d/'build.sha256','dist/')
payload=[(p/a['execution']['file']).read_bytes() for p,a in zip(builds,data)]
for b,a in zip(payload,data):need(digest(b)==a['execution']['artifact'],'artifact')
values=dict(bh=digest(payload[0]),fh=digest(payload[1]),bs=len(payload[0]),fs=len(payload[1]),bm=bm,fm=fm,bc=data[0]['observed']['main'],fc=data[1]['observed']['main'],updated={s:bm['release/'+s] for s in ('user','gateway')})
src=''.join((d/f).read_text()+'\n' for f in ['common.py','migrate.py','host.py'])
src+='\n'.join(k+'='+repr(v) for k,v in values.items())+'\n'+(d/'apply.py').read_text()
compile(src,'host','exec')
def until(p,label):
    while True:
        line=p.stdout.readline()
        if not line:raise RuntimeError('stopped before '+label)
        print(line.decode().strip(),flush=True)
        if line.startswith(label.encode()):return
def send(p,b):
    p.stdin.write(b)
    p.stdin.flush()
def request(path):
    with req.urlopen('https://quantlab.wang'+path,timeout=14) as r:return r.read(),r.headers
def gateway():
    need(json.loads(request('/healthz')[0])['status']=='ok','public health')
    for path in ['/api/v1/admin/password-reset/access','/api/v1/password-reset/inspect']:
        try:
            req.urlopen(req.Request('https://quantlab.wang'+path,data=b'{}',headers={'Content-Type':'application/json','Origin':'https://quantlab.wang'}),timeout=10)
        except err.HTTPError as e:
            need(e.code==503 and json.loads(e.read())['reason']=='UNAVAILABLE' and 'no-store' in e.headers.get('cache-control',''),'policy')
        else:raise RuntimeError('expected closed')
    print('Public HTTPS gateway health + disabled POST checks PASS',flush=True)
def web():
    b,headers=request('/')
    need(digest(b)==fm['index.html'],'homepage')
    import re
    for path in re.findall(r'(?:src|href)="(/assets/[^"]+)"',b.decode())+[next('/'+s for s in fm if s.endswith('.css')),next('/'+s for s in fm if '/Public-' in s and s.endswith('.js'))]:
        v,h=request(path)
        need(digest(v)==fm[path[1:]] and ('css' if path.endswith('.css') else 'javascript') in h.get('Content-Type',''),'mime')
    print('JS CSS hashes and MIME PASS',flush=True)
    sp.run(['bash','deploy/verify-web.sh'],cwd=builds[1],env={**os.environ,'QUANTLAB_URL':'https://quantlab.wang'},timeout=65,check=True)
def execute():
    sync('before-lock')
    cmd="python3 -Bu -c "+shlex.quote("import sys;exec(compile(sys.stdin.buffer.read("+str(len(src.encode()))+"),'host','exec'))")
    p=sp.Popen(['ssh','-T','-o','StrictHostKeyChecking=yes','-o','BatchMode=yes','-o','ServerAliveInterval=15','-p','22','root@43.139.151.228',cmd],stdin=sp.PIPE,stdout=sp.PIPE)
    browser=None
    try:
        send(p,src.encode())
        until(p,'LOCKED')
        for b in payload:send(p,b)
        until(p,'CHECKED')
        browser=sp.Popen(['node',str(d/'site.mjs')],cwd=builds[1],stdin=sp.PIPE,stdout=sp.PIPE)
        until(browser,'OLD_READY')
        sync('locked')
        for i in range(2):cli(i,'production','locked-prod')
        for i in range(2):cli(i,'begin','deploy-begin')
        sync('pre-switch')
        for i,a in enumerate(data):
            row=json.loads((d.parent.parent/'gates.json').read_text())['approvals']
            last=[r for r in row if r['action']=='production' and r['targetId']==a['target']['targetId']][-1]
            need(last['status']=='approved' and last['group']==json.loads((d/('bf'[i]+'-locked-prod.json')).read_text())['groups']['production'],'authorization')
        send(p,b'BEGIN\n')
        until(p,'BACKEND')
        gateway()
        send(p,b'WEB\n')
        until(p,'ACTIVE')
        send(browser,b'go\n')
        until(browser,'Login and protected')
        need(browser.wait(timeout=15)==0,'browser')
        web()
        gateway()
        send(p,b'VERIFIED\n')
        until(p,'SUCCESS')
        need(p.wait(timeout=20)==0,'receipt')
    finally:
        p.stdin.close()
        for line in p.stdout:print(line.decode().strip())
        p.wait(timeout=120)
        if browser and browser.poll() is None:browser.terminate()
if __name__=='__main__':execute()

