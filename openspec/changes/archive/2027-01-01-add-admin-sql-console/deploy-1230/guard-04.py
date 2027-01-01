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
META=json.loads((Q/'market-exports.json').read_text())
QA=Path(META['qa'])
W=QA/'release'
CAND=json.loads((Q/'market-candidates.json').read_text())
BATCH='sql-b95e7d9-dd67624-01'
HOST='root@43.139.151.228'
SSH=['ssh','-T','-o','BatchMode=yes','-o','ConnectTimeout=8','-o','StrictHostKeyChecking=yes',
     '-o','UpdateHostKeys=no','-o','ServerAliveInterval=20','-o','ServerAliveCountMax=5',HOST,'bash -s']
DIR='/opt/quantlab/'+BATCH
OLD='/var/www/quantlab/releases/stock-directory-921a0dd1-2958332f-03-rollback'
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
test "$(find . -type f|wc -l)" = 1475
test "$(find . -type f -printf '%P\0' | sort -z | xargs -0 sha256sum | sha256sum | cut -d' ' -f1)" = 2fd706b70d7eefd7b1fd3048d1e86ebdbe4f9610306b5dd7ccbb46c63d971ecf
sha256sum -c - <<'PRIOR'
29dd8cd0499b32101d16c4a05dba0922c9e67cd0cf2b1baa650f506215a382e7  /opt/quantlab/bin/gateway
19460ae8b0aaa8b866377981e4a52b140f4d2e32b2589f5a4be9a73f57d5d931  /opt/quantlab/bin/user
a4cac640d7201b4ead58e4eea2ed1e62094a670fcfd6283640b2d6ff7cf0794d  /opt/quantlab/bin/market
17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac  /etc/nginx/conf.d/quantlab.conf
PRIOR
for service in quantlab@gateway quantlab@user quantlab@market nginx; do systemctl is-active --quiet "$service"; done
nginx -t
curl -fsS --max-time 10 http://127.0.0.1:8000/healthz >/dev/null
curl -fsS --max-time 10 http://127.0.0.1/healthz >/dev/null
curl -fsS --max-time 10 http://127.0.0.1/api/v1/dashboard/metrics | python3 -IB -c 'import json,sys; d=json.load(sys.stdin);sys.exit(0 if d["code"]==0 and "today_backtests" in d["data"] else 1)'
test "$(curl -fsS --resolve quantlab.wang:443:127.0.0.1 --max-time 10 https://quantlab.wang/ | sha256sum | cut -d' ' -f1)" = 4bdda04e5ba810bdf9557139480984a0d0c7de593a4954b51bc32fe3326ec16b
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
def local(sync):
    g=json.loads((P/'gates.json').read_text())['deliveries']
    require(len(CAND)==2 and [a['commit'][:7] for a in CAND]==BATCH.split('-')[1:3],'wrong release')
    for i,c in enumerate(CAND):
        b=c['binding']
        r=b['repo']
        d=g[r]
        require(d['attempt']=='sql-b95e7d9-dd67624-04' and d['base']==b['base'] and d['commit']==c['commit'] and
          d['environment']=='production' and d['artifact']==digest(artifacts()[i]) and d['guard']=='mutex'
          and 'status' not in d and d['result']=='pass','wrong delivery')
    if sync:
        for cwd in [ROOT,ROOT.parent/'QuantLab-FE']+[Path(x['binding']['path']) for x in CAND]:
            c=CAND[int(cwd.name.endswith('-FE'))]
            require(run('git','rev-parse','--show-toplevel',cwd=cwd).strip()==str(cwd),'wrong checkout')
            print(cwd,run('sh','.devflow/skills/deploy/scripts/check-baseline.sh',
                 c['commit'],c['binding']['base'],cwd=cwd).strip(),flush=True)
    run('openspec','validate',P.name,'--strict')
    for c in CAND:
        for a in ('prepare-release','production'):
            result=json.loads(run(str(CLI),'check','--root','.','--change',P.name,'--change-root',
                str(ROOT),'--action',a,'--observed-base',c['binding']['base'],'--json',cwd=c['binding']['path']))
            require(result['allowed'] and not result['missing'],'blocked '+a)
            print(c['binding']['repo'],a,result['scopes'][a],flush=True)

def backup(op):
    body=run('python3','-IB',str(Q/'host-backup.py'),'assemble')
    require(hashlib.sha256(body.encode()).hexdigest()=='6753b11101110622ee9c73a95190202ab8c3e43ffdac811b6bc9276d98a98436','backup source')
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
    send("samples=$(bash <<'QSAMPLE'\n"+window+"\nQSAMPLE\n)\necho \"$samples\"\n"+
       "python3 -IB - /dev/fd/3 3<<<\"$samples\" <<'QCHECK'\n"+check+"\nQCHECK\n"+
       "date -Is\necho LEASE_OK")
    # These fetches run while all three releases are locked.
    time.sleep(50)
    local(True)
    receive('LEASE_OK')
    send(BASE+'date -Is\necho REVALIDATED')
    receive('REVALIDATED')
    require(stage=='resume','wrong action')
    send("cd "+DIR+"\ntest \"$(stat -c '%d:%i:%u:%a' .)\" = 64514:145656:0:700\ntest ! -e progress-04\necho PREVIOUS")
    receive("PREVIOUS")
    prior=json.loads((Q/'manifest-files.json').read_text())
    prior.update(json.loads((Q/'manifest-02.json').read_text()))
    prior.update(json.loads((Q/'manifest-03.json').read_text()))
    prior['check.py']='ffa0fcb048a6e1a0a44cdb06e2b49324f70a8794361271a1c8afdd8e4bd5297d'
    require(len(prior)==82,'prior files')
    send("test -f progress-03 && tail -1 progress-03 | grep -E ' STOP line=11$' >/dev/null || exit 17\ntest -f verify.ok && test -f verify-03.ok || exit 17\ntest -f /opt/quantlab/backups/targets-sql-b95e7d9-dd67624-03/complete\ntest ! -e instance-cold\necho CHECKPOINT_03")
    receive("CHECKPOINT_03")
    send("sha256sum --quiet -c - <<'PRIOR_FILES'\n"+''.join(v+"  "+k+"\n" for k,v in prior.items())+"PRIOR_FILES\necho ORIGINAL_82")
    receive('ORIGINAL_82')
    send(backup('verify')+"echo VERIFIED_ARCHIVE")
    receive('VERIFIED_ARCHIVE')
    send("python3 -IB - "+BATCH+" --lock-fds 7 8 9 <<'QRECHECK'\n"+(Q/'recheck-04.py').read_text().rstrip()+"\nQRECHECK\necho RECHECKED")
    receive("RECHECKED")
    rollout()

def stream(path,filename):
    require(path.is_file() and not path.is_symlink() and Path(filename).name==filename,'bad source')
    name=shlex.quote(filename)
    send("test ! -e "+name+"\nset -C\nbase64 -d > "+name+" <<'TRANSFER'")
    with path.open('rb') as f:
        while True:
            data=f.read(57*1024)
            if not data:break
            proc.stdin.write(base64.encodebytes(data))
    send("TRANSFER\nset +C\nchmod 600 "+name+"\ntest \"$(sha256sum "+name+"|cut -d' ' -f1)\" = "+digest(path))
def rollout():
    files=json.loads((W/'payload-04.json').read_text())
    require({v['name']:v['sha256'] for v in files.values()}==json.loads((Q/'manifest-04.json').read_text()),'payload manifest')
    require(files and all(digest(Path(x))==v['sha256'] for x,v in files.items()),'payload drift')
    send("test ! -e progress-04\nstat -c '%n dev=%d inode=%i owner=%u mode=%a' .\necho STAGING")
    receive('STAGING')
    for src,m in files.items():stream(Path(src),m['name'])
    send("echo TRANSFER_VERIFIED")
    receive('TRANSFER_VERIFIED')
    send('bash ./continue-04.sh\necho RELEASE_CHECKED')
    receive('RELEASE_CHECKED')

if __name__=='__main__':
    require(sys.argv[1:]==['resume'],'choose a bounded stage')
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
