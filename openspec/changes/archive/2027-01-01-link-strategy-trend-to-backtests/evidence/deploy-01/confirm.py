from pathlib import Path as P
import json,hashlib,subprocess as sp,shutil
def digest(path):return hashlib.sha256(P(path).read_bytes()).hexdigest()
def run(*args):return sp.check_output(args)
bk=P('/opt/quantlab/backups/trend-c85d8002-0101-01')
current=P('/var/www/quantlab/current')
web=current.resolve()
r=json.loads((bk/'receipt.json').read_bytes())
assert r['attempt']==bk.name and r['smoke']=='pass' and r['commit']=='c85d80021914a745384a5e5783bf53e70b70c6b0' and r['artifact']=='29626872789f718bde4c15da241f76a36d0f3630d449a31693dd62ed5554d68e'
assert r['web']['attempt']==web.name=='web-trend-7269807a-0101-01' and r['web']['commit']=='7269807aa4487def04df58217e592728908dcd11' and r['web']['artifact']=='cf54abb6cfae96a068f38b9d33914af1ab73f810b07197f2f761563307b35be3'
print('receipt',digest(bk/'receipt.json'))
for s,h in r['services'].items():
    pid=int(run('systemctl','show','-p','MainPID','--value','quantlab@'+s))
    assert pid>1 and digest('/opt/quantlab/bin/'+s)==digest('/proc/%d/exe'%pid)==h
    print(s,pid,h,'restarts',run('systemctl','show','-p','NRestarts','--value','quantlab@'+s).decode().strip())
for n,row in json.loads((bk/'files.json').read_text()).items():
    assert digest(bk/P(n).relative_to('/'))==row[0]
    if '/bin/' not in n:assert digest(n)==row[0]
prior=json.loads((bk/'old-web.json').read_text())
for n,h in prior['files'].items():
    assert digest(P(prior['path'])/n)==h
    if n.startswith('assets/'):assert digest(web/n)==h
assert not (current.parent/('.current-'+web.name)).is_symlink()
assert not list(P('/opt/quantlab/bin').glob('.ql-trend-c85d8002-*'))
assert json.loads(run('curl','-fsS','http://127.0.0.1/healthz'))['status']=='ok'
print('PASS',web,'index',digest(web/'index.html'),'verified old files',len(prior['files']),'free',shutil.disk_usage(web).free)

