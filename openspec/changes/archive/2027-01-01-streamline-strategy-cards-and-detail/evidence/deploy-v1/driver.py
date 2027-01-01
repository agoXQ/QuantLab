import subprocess as sp,shlex,base64,os,sys,time,json,hashlib,re
from pathlib import Path
D=Path(__file__).resolve().parent
E=D.parent/'test-v1'
B=Path('/Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/validation-1609-build')
W=Path('/Users/agoxq/.devflow/worktrees/ql-strategy-cards-0101/QuantLab-FE')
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
    for wd,h in [(root,'f81848c8e9279cb536160b10862a5287cf430f99'),(W,'399d53e5f10e828b2f790f39dfc79b05cc4b0dbd')]:
        run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',h,h],wd)
def fetch(url):
    return sp.check_output(['curl','--max-time','15','-fsS','https://quantlab.wang'+url],timeout=20)
def sha(b):return hashlib.sha256(b).hexdigest()
def checkweb(new):
    digest='0180245b27f9feb5064668f871b8ee93dddadd832ff40a632ab2fe9789e3c750' if new else '8b840c12ca705a6f7ce8bf38bb7d0903e5486c218a6a454c07ccc6e0db90ca7b'
    html=fetch('/')
    check(sha(html)==digest)
    print('HTTPS',digest)
    check(json.loads(fetch('/healthz'))['status']=='ok')
    for path in ['/strategies','/strategies/95','/trainings','/backtests']:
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
args=shlex.split('--change streamline-strategy-cards-and-detail --change-root /Users/agoxq/Documents/Project/QuantLab --root . --json --release 05fa49f3f81288b3cad0b2b28768f7c325e39ec4d96f028a6e2e1696be35cf15')+['--input',str(D/'production.json')]
def authority():
    pv=json.loads((D/'production.json').read_text())
    check(pv['execution']['attempt']=='web-strategy-399d53e5-0101-01' and pv['execution']['artifact']=='e21a6065ae2deae489b03c39c014d18daea6bd29b90eea2ba5823921ad557353')
    for f in ['gates.json','review.md','test-report.md','release.md','evidence/deploy-v1/production.json']:
        yield sha((D.parent.parent/f).read_bytes())
run(['openspec','validate','streamline-strategy-cards-and-detail','--strict'],root)
run(['python3',str(D/'artifact.py')],B)
check(sha((B/'web-399d53e5f10e.tar.gz').read_bytes())=='e21a6065ae2deae489b03c39c014d18daea6bd29b90eea2ba5823921ad557353')
browser=sp.Popen(['node',str(D/'public.mjs'),'live'],cwd=B,stdin=sp.PIPE,stdout=sp.PIPE)
until(browser,'READY')
p=start()
try:
    until(p,'LOCKED')
    baseline()
    fingerprint=list(authority())
    result=logjson('production-locked.json',cli+['check','--action','production','--observed-base','da55eb1bf177328e5d425777e4694ff3604eac66']+args)
    check(result['groups']==json.loads((D/'approved.json').read_text())['groups'])
    check(not (D/'begin-deploy.json').exists())
    b=logjson('begin-deploy.json',cli+['release','--action','begin']+args)
    check(b['state']=='ready' and b['next']=='deploy' and b['operationId']=='web-strategy-399d53e5-0101-01' and b['commit']=='399d53e5f10e828b2f790f39dfc79b05cc4b0dbd')
    check(list(authority())==fingerprint)
    send(p,b'PREPARE')
    send(p,base64.b64encode((E/'dist.sha256').read_bytes()))
    send(p,base64.b64encode((B/'web-399d53e5f10e.tar.gz').read_bytes()))
    until(p,'STAGED')
    baseline()
    check(list(authority())==fingerprint)
    send(p,b'SWITCH')
    until(p,'ACTIVE')
    send(browser,b'VERIFY')
    until(browser,'OK fresh')
    check(close(browser)==0)
    checkweb(True)
    run(['node',str(D/'author.mjs')],B)
    send(p,b'COMMIT')
    until(p,'SUCCESS')
except BaseException:
    if browser.poll() is None:browser.terminate()
    close(p)
    raise
check(close(p)==0)
print('Released and verified web-strategy-399d53e5-0101-01')

