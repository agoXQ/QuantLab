"""Operate only the authorized immutable pair. --probe stops before any staging or maintenance."""
import subprocess as sp,signal,hashlib,datetime,sys,os,shlex,json,shutil,time
from pathlib import Path
def check(ok,why):
    if not ok:raise RuntimeError(why)
def log(*x):print(datetime.datetime.now().astimezone().isoformat(timespec='seconds'),*x,flush=True)
def digest(p):
    h=hashlib.sha256()
    with p.open('rb') as f:
        for b in iter(lambda:f.read(1024**2),b''):h.update(b)
    return h.hexdigest()
def run(*cmd,root=None,env=None,timeout=35):
    return sp.check_output([str(x) for x in cmd],cwd=root,timeout=timeout,env=env,stdin=sp.DEVNULL).decode().strip()
def baseline():
    log(run('openspec','validate',change,'--strict',root=master))
    for a in cfg['archives']:
        d=deliveries[a['file']]
        root=d['root']
        check(run('git','rev-parse','HEAD',root=root)==a['commit'] and not run('git','status','--porcelain',root=root),'worktree changed')
        args=['--root','.', '--change-root',master,'--change',change,'--json']
        j=json.loads(run('python3','scripts/devflow.py','inspect',*args,root=root))
        check(j['stages']['deploy']['sources']==['.devflow/skills/deploy/SKILL.md'],'deploy guidance')
        log(run('sh','.devflow/skills/deploy/scripts/check-baseline.sh',a['commit'],a['base'],root=root))
        check(digest(Path(d['build'])/d['file'])==a['artifact'],'archive changed')
        for action in ['prepare-release','production']:
            r=json.loads(run('python3','scripts/devflow.py','check',*args,'--action',action,'--observed-base',a['base'],root=root))
            check(r['allowed'] and not r['missing'],'gate '+action)
            log(Path(root).name,action,r['scopes'][action])
def public(maintenance=False,old=False):
    if maintenance:
        code=run('curl','-sS','--max-time','10','-o','/dev/null','-w','%{http_code}',url+'/healthz')
        check(code=='503','maintenance was not proven')
        log('public maintenance 503')
        return
    h=run('curl','-fsS','--max-time','10',url+'/healthz')
    check(json.loads(h)['status']=='ok','public health')
    html=sp.check_output(['curl','-fsS','--max-time','10',url+'/'])
    check(hashlib.sha256(html).hexdigest()==('b0064f1cf351d0b1fb350b4bb699c75f370e46c11ea18ed1c5621bd2a5f236fe' if old else '4bdda04e5ba810bdf9557139480984a0d0c7de593a4954b51bc32fe3326ec16b'),'public index')
    metrics=json.loads(run('curl','-fsS','--max-time','10',url+'/api/v1/dashboard/metrics'))
    check(metrics['code']==0 and 'today_backtests' in metrics['data'],'public dashboard')
    log('public health, HTML and dashboard OK', 'old' if old else 'new')
def verify():
    log(run('bash','deploy/verify-web.sh',root=fe,env=dict(os.environ,QUANTLAB_URL=url),timeout=60))
def wait_ready(*args):raise TimeoutError('old page')
def operate():
    global browser
    sources={x:(home/x).read_text() for x in ['remote.py','check_formula.py','isolated_reactions.py','browser.mjs']}
    for k,v in sources.items():log(k,hashlib.sha256(v.encode()).hexdigest())
    header='cfg='+repr(cfg)+'\nprobe='+repr(probe)+'\nqa_source='+repr(sources['isolated_reactions.py'])+'\n'
    code=header+sources['check_formula.py']+'\n'+sources['remote.py']
    compile(code,'production','exec')
    baseline()
    public(old=True)
    if not probe:
        browser=sp.Popen(['node',home/'browser.mjs'],env=dict(os.environ,QL_NODE_ROOT=fe),stdin=sp.PIPE,stdout=sp.PIPE,text=True)
        signal.signal(signal.SIGALRM,wait_ready)
        signal.alarm(60)
        try:
            for event in browser.stdout:
                log(event.rstrip())
                if event.strip()=='READY':break
            else:raise RuntimeError('unable to open old tab')
        finally:signal.alarm(0)
    ssh=shlex.split('ssh -T -o BatchMode=yes -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no -o ClearAllForwardings=yes -o ConnectTimeout=10 -o ConnectionAttempts=1 -o ServerAliveInterval=10 -o ServerAliveCountMax=6 -p 22 root@43.139.151.228')
    proc=sp.Popen([*ssh,'python3 -u -c '+shlex.quote(code)],stdin=sp.PIPE,stdout=sp.PIPE)
    success=False
    try:
        for line in proc.stdout:
            msg=line.decode().strip()
            if not msg.startswith('@'):
                print(msg,flush=True)
                if ' DEPLOYED ' in msg or probe and 'precheck complete' in msg:success=True
                continue
            action=msg[1:]
            log('checkpoint',action)
            if action in ('LOCKED','BEFORE_GATE','BEFORE_SWITCH'):baseline()
            elif action=='MAINTENANCE':public(maintenance=True)
            elif action=='PUBLIC':
                public()
                browser.stdin.write('SWITCHED\n');browser.stdin.flush()
                out,_=browser.communicate(timeout=70)
                log(out)
                check(browser.returncode==0 and 'PASS anonymous browser checks' in out,'browser')
                verify()
            elif action=='MONITOR':public()
            else:check(action=='PACKAGES','unknown checkpoint')
            proc.stdin.write(('OK '+action+'\n').encode());proc.stdin.flush()
            if action=='PACKAGES':
                for a in cfg['archives']:
                    d=deliveries[a['file']]
                    path=Path(d['build'])/d['file']
                    check(digest(path)==a['artifact'] and path.stat().st_size==a['size'],'upload guard')
                    with path.open('rb') as f:shutil.copyfileobj(f,proc.stdin,length=1024**2)
                    proc.stdin.flush()
        check(proc.wait()==0 and success,'remote execution incomplete')
    finally:
        if proc.poll() is None:
            try:proc.stdin.close()
            except BrokenPipeError:pass
            for line in proc.stdout:print(line.decode().strip(),flush=True)
            proc.wait()
home=Path(__file__).resolve().parent
master=home.parents[4]
change='fix-core-web-workflows'
check(home==master/'openspec'/'changes'/change/'evidence'/'release','change directory')
url='https://quantlab.wang'
cfg=json.loads((home/'batch.json').read_text())
bindings=json.loads((home.parent.parent/'isolation.json').read_text())['repos']
gates=json.loads((home.parent.parent/'gates.json').read_text())['deliveries']
deliveries={}
for repo,binding in bindings.items():
    d=gates[repo]
    a=next(x for x in cfg['archives'] if x['file']==d['file'])
    check(all(v['attempt']!=cfg['batch'] and v.get('recovery') for v in binding['attempts']) and d['attempt']==cfg['batch'] and d['environment']=='production' and d['guard']=='mutex','attempt')
    check(all(a[k]==d[k] for k in ['commit','base','file','artifact']),'version drift')
    build=next(x['path'] for x in binding['exports'] if x['run']==d['buildRun'])
    deliveries[d['file']]=dict(build=build,root=binding['history'][-1]['path'],file=d['file'])
fe=deliveries['dist-web.tgz']['root']
check(sys.argv[1:] in (['--probe'],['--execute',cfg['batch']]),'specify authorized action')
probe=sys.argv[1]=='--probe'
browser=None
try:operate()
finally:
    if browser and browser.poll() is None:
        browser.stdin.close()
        try:browser.wait(timeout=10)
        except sp.TimeoutExpired:browser.terminate()
