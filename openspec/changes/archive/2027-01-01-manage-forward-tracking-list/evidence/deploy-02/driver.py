import os,sys,subprocess as sp,hashlib,json,pathlib,time,shlex,urllib.request as req,urllib.error as err
P=pathlib.Path
d=P(__file__).resolve().parent
main=P('/Users/agoxq/Documents/Project/QuantLab')
name='manage-forward-tracking-list'
dev='/Users/agoxq/Documents/Project/QuantLab/../AiNativeDevFlow/bin/devflow'
trees=list(map(P,["/Users/agoxq/.devflow/worktrees/ca7a8c84fecf8329ef4b2c5c/QuantLab","/Users/agoxq/.devflow/worktrees/43687874d0d7d9e2f2db6678/QuantLab-FE"]))
builds=list(map(P,["/Users/agoxq/.devflow/validation/forward-0101-2130/b-build","/Users/agoxq/.devflow/validation/forward-0101-2130/f-build"]))
data=[json.loads((d/(k+'-prod.json')).read_text()) for k in 'bf']
rid=[json.loads((d/(k+'-prod-scope.json')).read_text())['releaseId'] for k in 'bf']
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
def digest(b):return hashlib.sha256(b).hexdigest()
def manifest(path):
    return {line.split(None,1)[1].removeprefix("dist/"):line.split()[0] for line in path.read_text().splitlines() if not '.tar.gz' in line}
bm={'gateway':'0710a6b0b426f285c4936ae041efdfd90c5d82d7f759494a1e4ea6eac79dba47','backtest':'fc40c7476b9e388a17f8cfa1437c25f28ea624774d9e33497a4d741f682a71c7','0009_forward_tracking.sql':'c262f7e85051c20b0cbcdf1fd3264f6b369fe3c63fb4731dfdd5b40bfd7ec344'}
fm=manifest(d.parent/'test-03/dist.sha256')
need(len(bm)==3 and len(fm)==133,'manifest')
payload=[(p/a['execution']['file']).read_bytes() for p,a in zip(builds,data)]
for b,a in zip(payload,data):need(digest(b)==a['execution']['artifact'],'artifact')
values=dict(bh=digest(payload[0]),fh=digest(payload[1]),bs=len(payload[0]),fs=len(payload[1]),bm=bm,fm=fm,bc=data[0]['observed']['main'],fc=data[1]['observed']['main'],updated={s:bm[s] for s in ['gateway','backtest']})
src=''.join((d/f).read_text()+'\n' for f in ['runtime.py'])
src+='\n'.join(k+'='+repr(v) for k,v in values.items())+'\n'+(d/'launch.py').read_text()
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
    for kind in ['report','benchmark']:
        try:request('/api/v1/backtests/269/'+kind)
        except err.HTTPError as e:
            need(e.code==401,'guest denied '+kind)
        else:raise RuntimeError('guest exposed')
    print('public health and 401 report/benchmark PASS',flush=True)
def web():
    b,h=request('/forward')
    need(digest(b)==fm['index.html'],'entry digest')
    for n in fm:
        if n.startswith(('assets/Forward-','assets/StrategyDetail-','assets/index-')) and n.endswith(('.js','.css')):
            blob,h=request('/'+n)
            need(digest(blob)==fm[n] and ('css' if n.endswith('css') else 'javascript') in h.get('Content-Type',''),'MIME or hash '+n)
    print('public strategy entry and JS/CSS digest MIME PASS',flush=True)
    sp.run(['bash','deploy/verify-web.sh'],cwd=builds[1],env={**os.environ,'QUANTLAB_URL':'https://quantlab.wang'},timeout=90,check=True)
def step(fn):
    for i in range(3):
        try:return fn()
        except Exception as e:
            print('check',fn.__name__,str(e)[:100],flush=True)
            if i==2:raise
            time.sleep(2)
def live():
    for i,t in enumerate(trees):
        a=data[i]
        need(json.loads((d/('bf'[i]+'-prod.json')).read_text())==a,'execution changed')
        rows=json.loads((d.parent.parent/'gates.json').read_text())['approvals']
        last=[r for r in rows if r['action']=='production' and r['targetId']==a['target']['targetId']][-1]
        need(last['status']=='approved' and last['group']==json.loads((d/('bf'[i]+'-locked-prod.json')).read_text())['groups']['production'] and last['reference'] in (d.parent.parent/'review.md').read_text(),'authorization')
def execute():
    sync('before-lock')
    for i in range(2):cli(i,'production','unlocked-prod')
    cmd="python3 -Bu -c "+shlex.quote("import sys;exec(compile(sys.stdin.buffer.read("+str(len(src.encode()))+"),'host','exec'))")
    p=sp.Popen(['ssh','-T','-o','StrictHostKeyChecking=yes','-o','BatchMode=yes','-o','ServerAliveInterval=15','-p','22','root@43.139.151.228',cmd],stdin=sp.PIPE,stdout=sp.PIPE)
    browser=None
    try:
        send(p,src.encode())
        until(p,'UPLOAD')
        for b in payload:
            for pos in range(0,len(b),4194304):
                send(p,b[pos:pos+4194304]);print('uploaded',min(pos+4194304,len(b)),len(b),flush=True)
        until(p,'LOCKED')
        sync('locked')
        for i in range(2):cli(i,'production','locked-prod')
        live()
        send(p,b'BACKUP\n')
        until(p,'CHECKED')
        sync('before-begin')
        for i in range(2):cli(i,'begin','deploy-begin')
        sync('pre-switch')
        live()
        send(p,b'BEGIN\n')
        until(p,'BACKEND')
        step(gateway)
        send(p,b'WEB\n')
        until(p,'ACTIVE')
        step(web)
        step(gateway)
        send(p,b'MONTHLY\n')
        until(p,'SCHEDULED')
        step(gateway)
        step(web)
        print('AWAIT_VERIFIED_UI',flush=True)
        need(input()=='UI_OK','UI checks incomplete')
        send(p,b'VERIFIED\n')
        until(p,'SUCCESS')
        need(p.wait(timeout=20)==0,'receipt')
    finally:
        p.stdin.close()
        for line in p.stdout:print(line.decode().strip(),flush=True)
        p.wait(timeout=140)
if __name__=='__main__':execute()
