"""Offline contract tests. Substitute host operations in a disposable copy only."""
import json,runpy,tempfile,subprocess,os,sys
from pathlib import Path
H=Path(__file__).resolve().parent
g=runpy.run_path(str(H/'guard.py'))
batch=g['BATCH']
qa=g['QA']
manifest=json.loads((H/'manifest.json').read_bytes())
payload=json.loads((qa/'release/payload.json').read_bytes())
assert {v['name']:g['digest'](Path(k)) for k,v in payload.items()}==manifest
for op in ('preflight','create','verify','compare'):
    assert g['backup'](op).startswith('python3 -IB - '+op+' '+batch+' --lock-fds 7 8 9 ')
d=json.loads((H/'delivery.json').read_bytes())
edge=runpy.run_path(str(H/'edge-host.py'))
b=edge['module']('backup-console.py')
r=edge['module']('render-edge.py')
api,web=g['artifacts']()
binary,sample,unit=edge['package'](b,api.read_bytes(),d['sha'],d['backend'])
assert b.sha(binary)==d['gateway'] and b.sha(sample)==r.TEMPLATE and b.sha(unit)==r.GATEWAY
site=runpy.run_path(str(H/'web-host.py'))
assert site['BATCH']==batch and site['summary'](site['unpack'](web.read_bytes(),d['web']))==site['BUILD']
m=runpy.run_path(str(H/'login.py'))
tar=m['load']("targets-03.py",base=m['load']("backup-console.py"))
co=runpy.run_path(str(H/'commission.py'))
plan=json.loads(Path(sys.argv[1]).read_bytes())
scope=tar.approved(plan)
co['config'].__globals__['write']=list(scope)
for rev,mode in enumerate(('cold','read','write'),1):
    c=co['config'](mode)
    assert c['revision']==rev and len(c['targets'])==11
    assert sum(i['writeEnabled'] for i in c['targets'])==(6 if rev==3 else 0)
    assert all(i['directSql'] and i['admins']==['1'] and not i['readers'] for i in c['targets'])
print("PASS 14 file digests, pinned modules, backup assembly, real backend and web packages, three config epochs")
mock=r'''
hostname() { echo VM-0-11-ubuntu; }
sleep() { :; }
date() { echo MOCK; }
readlink() { cat current; }
docker() {
 case "$1" in
 inspect) echo true:0;;
 exec) echo "$PENDING";;
 *) exit 60;;
 esac
}
python3() {
 test "$1" = -IBu || exit 61
 echo "$@" >> actions
 case "$2" in
  commission.py)
   test "$4" = "$batch" || exit 62
   if [[ "$3" == cold && ! -e waited ]]; then touch waited; echo "STOP cold Refused busy"; return 1;fi
   case "$3" in cold|read|write) echo id >"instance-$3";;esac ;;
  smoke.py) if [[ "$3" = open && "$FAIL" = open ]]; then return 42;fi ;;
  -|login.py) test "$4" = "$prepared" || exit 63;;
  edge-host.py|web-host.py)
    test "$4" = "$batch" || exit 64
    case "$*" in *"--lock-fds 7 8 9"*) :;; *) exit 65;; esac
    case "$2 $3" in
      "edge-host.py stage") touch "$root/backups/sql-edge-$batch/intent";;
      "edge-host.py enable") echo QUANTLAB_SQL_ENABLED=true > "$root/gateway.env";;
      "web-host.py switch") echo "$root/releases/$batch" > current;;
    esac;;
  *) exit 66;;
 esac
}
'''
for fail,pending,code in [('',0,0),('open',0,1),('open',1,33)]:
 with tempfile.TemporaryDirectory() as tmp:
    root=Path(tmp).resolve()
    work=root/batch
    work.mkdir()
    (root/'backups'/('sql-edge-'+batch)).mkdir(parents=True)
    prior=root/'sql-b95e7d9-dd67624-01'
    prior.mkdir()
    (prior/'pg-edge.src').touch()
    s=(H/'resume-05.sh').read_text().replace('/opt/quantlab',str(root)).replace('/var/www/quantlab',str(root)).replace('/etc/quantlab/sql-console',str(root))
    s=s.replace('\nbatch=',mock+'\nbatch=',1)
    x=subprocess.run(['/bin/bash','-c',s],cwd=work,capture_output=True,text=True,env=dict(root=str(root),FAIL=fail,PENDING=str(pending)))
    assert x.returncode==code,(x.returncode,x.stderr,x.stdout[-400:])
    log=(work/'progress-05').read_text()
    calls=(work/'actions').read_text().splitlines()
    assert all(d['sha'] in a and d['backend'] in a and d['frontend'] in a for a in calls if 'edge-host.py' in a)
    assert all(d['web'] in a for a in calls if 'web-host.py' in a)
    assert 'busy before cold validation, waiting' in log
    if not fail:
        assert log.endswith('success '+batch[:-2]+'05'+'\n') and log.index('verify')<log.index('roles read')<log.index('web switch')<log.index('roles write')
    else:
        assert 'roles write' not in log and log.index('gateway close')<log.index('web rollback')
        if pending:assert 'pending_keep_executor' in log and 'MOCK stop' not in log
        else:assert 'gateway rollback' in log and 'old web and gateway confirmed' in log
    print('PASS simulated shell sequence', fail or 'success', 'pending',pending,'rc',code)
