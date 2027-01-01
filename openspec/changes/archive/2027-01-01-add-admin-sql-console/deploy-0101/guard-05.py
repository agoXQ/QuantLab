"""Local guard. Only use for the two reviewed exports, with both production checks.
Locks are held by the same remote shell across the local checks and all release steps.
The backup command cannot stage the sites or alter the database.
"""
import base64, datetime, hashlib, json, os, shlex, subprocess as sp, sys, time
from pathlib import Path
Q = Path(__file__).resolve().parent
P = Q.parent
ROOT = P.parents[2]
CLI = ROOT.parent/'AiNativeDevFlow/bin/devflow'
META=json.loads((Q/'exports.json').read_text())
QA=Path(META['qa'])
W=QA/'release'
CAND=json.loads((Q/'candidates.json').read_text())
BATCH='sql-0b46dae-da55eb1-04'
HOST='root@43.139.151.228'
SSH=['ssh','-T','-o','BatchMode=yes','-o','ConnectTimeout=8','-o','StrictHostKeyChecking=yes',
     '-o','UpdateHostKeys=no','-o','ServerAliveInterval=20','-o','ServerAliveCountMax=5',HOST,'bash -s']
DIR='/opt/quantlab/'+BATCH
OLD='/var/www/quantlab/releases/stock-directory-c436ac7a-6be5dbe3-01'
LOCK=r'''
set -euo pipefail
umask 077
ulimit -c 0
export LC_ALL=C
test "$(hostname -s)" = VM-0-11-ubuntu
for f in /run/quantlab-install.lock /run/quantlab-release.lock /run/lock/quantlab-formula-release.lock; do
 test -f "$f" && test ! -L "$f" || exit 11
done
exec 7</run/quantlab-install.lock 8</run/quantlab-release.lock 9</run/lock/quantlab-formula-release.lock
flock -n -x 7 && flock -n -x 8 && flock -n -x 9 || exit 12
echo LOCKED
date -Is
'''
BASE=r'''
test "$(readlink -ef /var/www/quantlab/current)" = '''+OLD+r'''
cd /var/www/quantlab/current
test "$(find . -type f|wc -l)" = 1752
test "$(find . -type f -printf '%P\0' | sort -z | xargs -0 sha256sum | sha256sum | cut -d' ' -f1)" = f51a10b2481927a8849a7d898600f682d584b52ae0da6623a80591cf417e975b
sha256sum -c - <<'PRIOR'
332d6f73dec9383763ce84e33f0cc2bc03b1dd9a10f466fbf4dfcb766caa09b0  /opt/quantlab/bin/gateway
19460ae8b0aaa8b866377981e4a52b140f4d2e32b2589f5a4be9a73f57d5d931  /opt/quantlab/bin/user
640a4516c2d9398e328859e14ce7a5625baf70a5a74a2696216effee493b8a44  /opt/quantlab/bin/market
17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac  /etc/nginx/conf.d/quantlab.conf
PRIOR
for service in quantlab@gateway quantlab@user quantlab@market nginx; do systemctl is-active --quiet "$service"; done
nginx -t
curl -fsS --max-time 10 http://127.0.0.1:8000/healthz >/dev/null
curl -fsS --max-time 10 http://127.0.0.1/healthz >/dev/null
curl -fsS --max-time 10 http://127.0.0.1/api/v1/dashboard/metrics | python3 -IB -c 'import json,sys; d=json.load(sys.stdin);sys.exit(0 if d["code"]==0 and "today_backtests" in d["data"] else 1)'
test "$(curl -fsS --resolve quantlab.wang:443:127.0.0.1 --max-time 10 https://quantlab.wang/ | sha256sum | cut -d' ' -f1)" = 687abf9c622400af0e5c2f1bdab2fdf3c8f6411f6b050ac922ef2a77070e5c37
echo live_baseline_verified
cd /opt/quantlab
'''
def require(ok,label):
    if not ok:raise RuntimeError(label)
def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()
def run(*cmd,cwd=ROOT):
    return sp.check_output(cmd,cwd=cwd,timeout=60,text=True)
def artifacts():
    return [Path(META[k]['build'])/META[k]['file'] for k in ('QuantLab','QuantLab-FE')]
def sync_baseline(c,cwd):
    previous=run('git','rev-parse','refs/remotes/origin/dev',cwd=cwd).strip()
    if c['binding']['repo']!='QuantLab':
        return run('sh','.devflow/skills/deploy/scripts/check-baseline.sh', c['commit'],c['binding']['base'],cwd=cwd).strip()
    base='2582ccb1bd1524de8ae847b321364ab304c06226'
    tip='f9259212356fda297275a5130b7f457748ba07a5'
    candidate='0b46dae025350e5fdd473d9364a44a33961b19ad'
    def git(*args):
        return run('git',*args,cwd=cwd).strip()
    require(c['commit']==candidate and c['binding']['base']==base,'changed authorization')
    git('fetch','--no-tags','origin','refs/heads/dev:refs/remotes/origin/dev')
    require(git('rev-parse','refs/remotes/origin/dev')==tip and git('show','-s','--format=%P',tip)==base,'another baseline')
    git('merge-base','--is-ancestor',previous,tip)
    git('merge-base','--is-ancestor',base,candidate)
    files=git('diff','--name-status','--no-renames',base,tip).splitlines()
    require(len(files)==93 and all(f.startswith('A\topenspec/changes/archive/2027-01-01-expand-formula-backtest-coverage/') or f=='A\topenspec/specs/formula-backtest-coverage/spec.md' for f in files),'scope drift')
    for commit,pin in [(tip,'8da217316636fa921e671f7dd94a0d4166762baa0c1d374d3075b25b5fbdcad2'),(candidate,'069418a75dd9aa7087f36166d9756bfc909745521e7e727f79f275d49439740a')]:
        delta=sp.check_output(['git','diff','--no-ext-diff','--no-textconv','--binary','--full-index',base,commit],cwd=cwd,timeout=30)
        require(hashlib.sha256(delta).hexdigest()==pin,'delta changed')
    return f'old={previous} dev={tip} candidate={candidate} reviewed={base} approved 93 OpenSpec additions only'

def local(sync):
    g=json.loads((P/'gates.json').read_text())['deliveries']
    require(len(CAND)==2 and [a['commit'][:7] for a in CAND]==BATCH.split('-')[1:3],'wrong release')
    for i,c in enumerate(CAND):
        b=c['binding']
        r=b['repo']
        d=g[r]
        require(d['attempt']=='sql-0b46dae-da55eb1-05' and d['base']==b['base'] and d['commit']==c['commit'] and
          d['environment']=='production' and d['artifact']==digest(artifacts()[i]) and d['guard']=='mutex'
          and 'status' not in d and d['result']=='pass','wrong delivery')
    if sync:
        for cwd in [ROOT,ROOT.parent/'QuantLab-FE']+[Path(x['binding']['path']) for x in CAND]:
            c=CAND[int(cwd.name.endswith('-FE'))]
            require(run('git','rev-parse','--show-toplevel',cwd=cwd).strip()==str(cwd),'wrong checkout')
            print(cwd,sync_baseline(c,cwd),flush=True)
    run('openspec','validate',P.name,'--strict')
    for c in CAND:
        for a in ('prepare-release','production'):
            result=json.loads(run(str(CLI),'check','--root','.','--change',P.name,'--change-root',
                str(ROOT),'--action',a,'--observed-base',c['binding']['base'],'--json',cwd=c['binding']['path']))
            require(result['allowed'] and not result['missing'],'blocked '+a)
            print(c['binding']['repo'],a,result['scopes'][a],flush=True)

def backup(op):
    body=run('python3','-IB',str(Q/'host-backup.py'),'assemble')
    require(hashlib.sha256(body.encode()).hexdigest()=='bc02e833244fbc37f55bb8e1cfdc1714cd97f643662683832fc7d4899a1f25fc','backup source')
    return 'python3 -IB - '+op+' '+BATCH+" --lock-fds 7 8 9 <<'BKSRC'\n"+body.rstrip()+"\nBKSRC\n"

def send(s):
    proc.stdin.write(s.encode()+b'\n')
    proc.stdin.flush()
def receive(marker):
    while True:
        line=proc.stdout.readline()
        require(line,'remote stopped, inspect receipt before any retry')
        s=line.decode().rstrip()
        print(s,flush=True)
        if s==marker:return
def handoff(stage):
    window=(P/'deploy-prereqs-1228/activity-probe.sh').read_text()
    check=(P/'deploy-prereqs-1228/window-check.py').read_text()
    # Input is the captured output, not a remote temporary file.
    send(LOCK+BASE+"echo BASE_OK")
    receive('BASE_OK')
    send("waited=0\nwhile :; do\nsamples=$(bash <<'QSAMPLE'\n"+window+"\nQSAMPLE\n)\necho \"$samples\"\n"+
       "if python3 -IB - /dev/fd/3 3<<<\"$samples\" <<'QCHECK'\n"+check+"\nQCHECK\n"+
       "then break; else rc=$?; fi; test $rc = 3 && test $waited -lt 480 || exit $rc; waited=$((waited+80)); sleep 5; done; date -Is\necho LEASE_OK")
    # These fetches run while all three releases are locked.
    time.sleep(50)
    local(True)
    receive('LEASE_OK')
    send(BASE+'date -Is\necho REVALIDATED')
    receive('REVALIDATED')
    require(stage=='release','bad operation')
    require(digest(Q/'prepared.json')=='f44a6b003ff565af9517db0eecc642b7f28af636023382396d33fff799d45ae7','prepared files changed')
    prior=json.loads((Q/'prepared.json').read_text())
    require(digest(Q/'resume-05.sh')=='b71dda0e472fb483e425e8fa091538bf4b19b8b43ddc8dfa7487b8a5b8ff8952','resume script')
    script=(Q/'resume-05.sh').read_text()
    site_check="python3 -IB - <<'PRESTAGE'\nimport runpy,types\nw=types.SimpleNamespace(**runpy.run_path('web-host.py'))\nb=types.SimpleNamespace(**runpy.run_path('backup-console.py'))\nb.verify_locks([7,8,9])\nkey=w.authenticate(b,w.BATCH)\nwork=b.ROOT/('sql-web-'+w.BATCH)\nassert not (work/'switch').exists() and not (work/'rollback').exists()\nassert w.journal(b,work/'staged',key)==[w.link(w.CURRENT,w.OLD),w.identity(w.OLD),w.identity(w.NEW),w.identity(w.REVERSE),w.PACKAGE]\nfor p,meta in [(w.OLD,w.PRIOR),(w.NEW,w.MERGED),(w.REVERSE,w.RESTORE)]: w.tree(b,p,meta)\nprint('PASS original, staged and rollback web')\nPRESTAGE"
    require(digest(Q/'manifest.json')=='6d018a91314c83881f0c47884d5ff0887795b5e7a3fe0252c7bbf12d14d8289a','manifest')
    manifest=json.loads((Q/'manifest.json').read_text())
    send("cd "+DIR+"\ntest \"$(stat -c '%d:%i:%u:%a' .)\" = 64514:146123:0:700\ntest ! -e progress-05\ntest ! -e instance-cold\ntest ! -e /opt/quantlab/backups/sql-edge-"+BATCH+"\ntail -1 progress-04 | grep -q ' STOP line=13$'\nsha256sum --quiet -c - <<'LIVE_ID'\n"+''.join(v+'  '+n+'\n' for n,v in manifest.items())+"LIVE_ID\ncd /opt/quantlab/sql-b95e7d9-dd67624-01\ntest \"$(stat -c '%d:%i:%u:%a' .)\" = 64514:145656:0:700\nsha256sum --quiet -c - <<'PREP_ID'\n"+''.join(v+'  '+n+'\n' for n,v in prior.items())+"PREP_ID\npython3 -IB - check sql-b95e7d9-dd67624-01 --lock-fds 7 8 9 < pg-edge.src\ncd "+DIR+"\necho PREPARED_OK")
    receive('PREPARED_OK')
    send(backup('compare')+"python3 -IBu targets-03.py verify targets-"+BATCH+" < /opt/quantlab/sql-b95e7d9-dd67624-01/plan.json\n"+site_check+"\ndate -Is\necho BACKUP_VERIFIED")
    receive('BACKUP_VERIFIED')
    local(True)
    send(BASE+'cd '+DIR+'\necho PRE_SWITCH')
    receive('PRE_SWITCH')
    send('export PRIOR_WAIT=$waited; bash -c '+shlex.quote(script)+'\necho RELEASE_CHECKED')
    receive('RELEASE_CHECKED')

if __name__=='__main__':
    require(sys.argv[1:]==['release'],'choose a bounded stage')
    local(False)
    proc=sp.Popen(SSH,stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.STDOUT)
    try:
        handoff(sys.argv[1])
        send('date -Is\necho LEAVING')
        receive('LEAVING')
    finally:
        proc.stdin.close()
        for line in proc.stdout:print(line.decode().rstrip(),flush=True)
        rc=proc.wait()
    require(rc==0,'nonzero remote status')
    print('unlocked',datetime.datetime.now().isoformat())
