import subprocess as sp,shlex,base64,os,sys,time,json,hashlib,re
from pathlib import Path
D=Path(__file__).resolve().parent
E=D.parent/'test-v2'
B=Path('/Users/agoxq/.devflow/worktrees/ql-picker-0101/test-1901-build')
W=Path('/Users/agoxq/.devflow/worktrees/ql-picker-0101/QuantLab-FE')
root=Path('/Users/agoxq/Documents/Project/QuantLab')
os.chdir(W)
def check(x):
    if not x:raise RuntimeError('check failed')
def run(cmd,wd=W,limit=90,**kw):
    return sp.run(cmd,cwd=wd,timeout=limit,check=True,**kw)
def until(proc,prefix):
    for raw in proc.stdout:
        line=raw.decode().strip()
        print(line)
        if line.startswith(prefix):return
    raise RuntimeError('missing '+prefix)
def send(proc,msg):
    proc.stdin.write(msg+b'\n')
    proc.stdin.flush()
def logjson(name,args):
    with (D/name).open('x') as f:run(args,stdout=f)
    a=json.loads((D/name).read_text())
    print(name,a.get('allowed'),a.get('state'),a.get('next'),a.get('missing'))
    check(a['allowed'] and not a['missing'])
    return a
def baseline():
    for wd,h in [(root,'6cb652c93dddaa8dc10d6587426e2d5a6fa9976a'),(root.parent/'QuantLab-FE','a7b5752cbf8bdbe68dd1aa161491dacf356ace7f')]:
        run(['git','merge-base','--is-ancestor','origin/dev',h],wd)
        run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],wd)
def fetch(url):
    return sp.check_output(['curl','--max-time','15','-fsS','https://quantlab.wang'+url],timeout=20)
def sha(b):return hashlib.sha256(b).hexdigest()
def checkweb(new):
    digest='98a1977377a51b708d911b2196c2010d37ea4369ee718147a5beba451bb9ae34' if new else '506cabd80e646c7fe7d3c94e2aa6567343df913f9504b990a1f43a184ed30c83'
    html=fetch('/')
    check(sha(html)==digest)
    print('HTTPS',digest)
    check(json.loads(fetch('/healthz'))['status']=='ok')
    for path in ['/strategies','/workspace','/rankings','/formulas/screener','/trainings','/backtests']:
        check(sha(fetch(path))==digest)
    for path in re.findall(r'(?:src|href)="(/assets/[^"]+)"',html.decode()):
        buf=fetch(path)
        if new:check(buf==(B/'dist'/path[1:]).read_bytes())
        print('asset',path,len(buf),sha(buf))
    run(['bash','deploy/verify-web.sh'],B,env=dict(os.environ,QUANTLAB_URL='https://quantlab.wang'))
def start():
    return sp.Popen(shlex.split('ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ConnectTimeout=10 -o ServerAliveInterval=10 -p 22 root@43.139.151.228')+['python3 -IBu -c '+shlex.quote((D/'web-host.py').read_text())],stdin=sp.PIPE,stdout=sp.PIPE)
def close(p):
    if p.poll() is None:
        try:p.stdin.close()
        except BrokenPipeError:pass
    for line in p.stdout:print(line.decode().strip())
    return p.wait(timeout=90)
if sys.argv[1:]==['preflight']:
    p=start()
    until(p,'LOCKED')
    send(p,b'STOP')
    check(close(p)==0)
    checkweb(False)
    run(['node',str(D/'public.mjs')],B)
    print('Preflight OK')
    sys.exit(0)
check(sys.argv[1:]==['publish'])
cli=shlex.split('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow')
args=shlex.split('--change refine-strategy-picker-and-detail-layout --change-root /Users/agoxq/Documents/Project/QuantLab --root . --json --release d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70')+['--input',str(D/'production.json')]
def authority():
    pv=json.loads((D/'production.json').read_text())
    check(pv['execution']['attempt']=='web-picker-a7b5752c-0101-01' and pv['execution']['artifact']=='bba19ec29e4c43e722659b9f389fb7dcd6de4029112ec31866f433dafb87d2ea')
    for f in ['gates.json','review.md','test-report.md','release.md','evidence/deploy-v2/production.json']:
        yield sha((D.parent.parent/f).read_bytes())
run(['openspec','validate','refine-strategy-picker-and-detail-layout','--strict'],root)
run(['python3',str(D/'artifact.py')],B)
check(sha((B/'web-a7b5752cbf8b.tar.gz').read_bytes())=='bba19ec29e4c43e722659b9f389fb7dcd6de4029112ec31866f433dafb87d2ea')
browser=sp.Popen(['node',str(D/'public.mjs'),'live'],cwd=B,stdin=sp.PIPE,stdout=sp.PIPE)
until(browser,'READY')
p=start()
try:
    until(p,'LOCKED')
    baseline()
    fingerprint=list(authority())
    result=logjson('production-locked.json',cli+['check','--action','production','--observed-base','1977399120d4c0d9ac67a53a9546f9cdfd2c8c24']+args)
    check(result['releaseId']=='d030ec9cf42afab182202f96df83cb7dfb139ded31cedb1d434888cad6822c70' and result['groups']==json.loads((D/'approved.json').read_text())['groups'])
    check(not (D/'begin-deploy.json').exists())
    b=logjson('begin-deploy.json',cli+['release','--action','begin']+args)
    check(b['state']=='ready' and b['next']=='deploy' and b['operationId']=='web-picker-a7b5752c-0101-01' and b['commit']=='a7b5752cbf8bdbe68dd1aa161491dacf356ace7f')
    check(list(authority())==fingerprint)
    send(p,b'PREPARE')
    send(p,base64.b64encode((E/'dist.sha256').read_bytes()))
    send(p,base64.b64encode((B/'web-a7b5752cbf8b.tar.gz').read_bytes()))
    until(p,'STAGED')
    baseline()
    check(list(authority())==fingerprint)
    send(p,b'SWITCH')
    until(p,'ACTIVE')
    send(browser,b'VERIFY')
    until(browser,'OK fresh')
    check(close(browser)==0)
    checkweb(True)
    run(['node',str(D/'strategy.mjs')],B)
    run(['node',str(D/'history.mjs')],B)
    send(p,b'COMMIT')
    until(p,'SUCCESS')
except BaseException:
    if browser.poll() is None:browser.terminate()
    close(p)
    raise
check(close(p)==0)
print('Released and verified web-picker-a7b5752c-0101-01')
