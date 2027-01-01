import subprocess as sp,shlex,base64,os,sys,time,json,hashlib,re
from pathlib import Path
D=Path(__file__).resolve().parent
E=D.parent
B=Path('/Users/agoxq/.devflow/test-runs/align-panels-23d327b-01-build')
W=Path('/Users/agoxq/.devflow/worktrees/adb19edaebd1bc3d9e953d56/QuantLab-FE')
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
    for wd,h in [(root,'5a7f284e221a84f7d550ac9eaad7042bc234badd'),(W,'1977399120d4c0d9ac67a53a9546f9cdfd2c8c24')]:
        run(['git','merge-base','--is-ancestor','origin/dev',h],wd)
        run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],wd)
def fetch(url):
    return sp.check_output(['curl','--max-time','15','-fsS','https://quantlab.wang'+url],timeout=20)
def sha(b):return hashlib.sha256(b).hexdigest()
def checkweb(new):
    digest='506cabd80e646c7fe7d3c94e2aa6567343df913f9504b990a1f43a184ed30c83' if new else '0180245b27f9feb5064668f871b8ee93dddadd832ff40a632ab2fe9789e3c750'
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
    print('Preflight OK')
    sys.exit(0)
check(sys.argv[1:]==['publish'])
cli=shlex.split('/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow')
args=shlex.split('--change align-responsive-workspace-panels --change-root /Users/agoxq/Documents/Project/QuantLab --root . --json --release 4951d10bc53cfab0e630edf00f9077010f9559a9ee2185160e59991e7e042167')+['--input',str(D/'production.json')]
def authority():
    pv=json.loads((D/'production.json').read_text())
    check(pv['execution']['attempt']=='web-panels-19773991-0101-01' and pv['execution']['artifact']=='fdf2e5c8499f53a8b5838e3469bb95ef951355130baca3c8942d18a9f84063d6')
    for f in ['gates.json','review.md','test-report.md','release.md','evidence/deploy/production.json']:
        yield sha((D.parent.parent/f).read_bytes())
run(['openspec','validate','align-responsive-workspace-panels','--strict'],root)
run(['python3',str(D/'artifact.py')],B)
check(sha((B/'web-1977399120d4.tar.gz').read_bytes())=='fdf2e5c8499f53a8b5838e3469bb95ef951355130baca3c8942d18a9f84063d6')
browser=sp.Popen(['node',str(D/'public.mjs'),'live'],cwd=B,stdin=sp.PIPE,stdout=sp.PIPE)
until(browser,'READY')
p=start()
try:
    until(p,'LOCKED')
    baseline()
    fingerprint=list(authority())
    result=logjson('production-locked.json',cli+['check','--action','production','--observed-base','399d53e5f10e828b2f790f39dfc79b05cc4b0dbd']+args)
    check(result['groups']==json.loads((D/'approved.json').read_text())['groups'])
    check(not (D/'begin-deploy.json').exists())
    b=logjson('begin-deploy.json',cli+['release','--action','begin']+args)
    check(b['state']=='ready' and b['next']=='deploy' and b['operationId']=='web-panels-19773991-0101-01' and b['commit']=='1977399120d4c0d9ac67a53a9546f9cdfd2c8c24')
    check(list(authority())==fingerprint)
    send(p,b'PREPARE')
    send(p,base64.b64encode((E/'dist.sha256').read_bytes()))
    send(p,base64.b64encode((B/'web-1977399120d4.tar.gz').read_bytes()))
    until(p,'STAGED')
    baseline()
    check(list(authority())==fingerprint)
    send(p,b'SWITCH')
    until(p,'ACTIVE')
    send(browser,b'VERIFY')
    until(browser,'OK fresh')
    check(close(browser)==0)
    checkweb(True)
    run(['node',str(D/'layout.mjs')],B)
    send(p,b'COMMIT')
    until(p,'SUCCESS')
except BaseException:
    if browser.poll() is None:browser.terminate()
    close(p)
    raise
check(close(p)==0)
print('Released and verified web-panels-19773991-0101-01')

