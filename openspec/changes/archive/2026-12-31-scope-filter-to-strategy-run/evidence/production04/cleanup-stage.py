import os,sys,subprocess as sp,hashlib,shutil,socket,json,fcntl,tarfile
from pathlib import Path as F
assert socket.gethostname()=='VM-0-11-ubuntu' and not sys.flags.optimize
tag='filter-6a7984ba-9109c653-04'
stage=F('/opt/quantlab/.stage-filter-6a7984ba-9109c653-04')
bk=F('/opt/quantlab/backups')/tag
web=F('/var/www/quantlab/current')
locks=[]
for p in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
 fd=os.open(p,os.O_RDONLY|os.O_NOFOLLOW)
 fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB);locks.append(fd)
def sha(p):
 with p.open('rb') as f:return hashlib.file_digest(f,'sha256').hexdigest() if hasattr(hashlib,'file_digest') else hashlib.sha256(f.read()).hexdigest()
def run(*args):return sp.check_output(list(args)).decode().strip()
def identity(p):
 s=p.lstat()
 return [s.st_dev,s.st_ino]
def space():
 for p in ['/opt','/srv/quantlab-data','/var/lib/docker','/var/www/quantlab']:
  print(p,shutil.disk_usage(p).free)
def validate():
 assert web.resolve()==web.parent/'releases'/tag and identity(web.resolve())==receipt['web']
 assert sha(web/'index.html')==entry
 assert all(run('systemctl','is-active',s)=='active' for s in units+['quantlab-forward-calendar.timer'])
 assert json.loads(run('curl','-fsS','--max-time','6','http://127.0.0.1/healthz'))['status']=='ok'
 print('live',web.resolve(),entry)
assert sha(bk/'deployed.json')==sys.argv[1]
receipt=json.loads((bk/'deployed.json').read_text())
assert receipt['tag']==tag and sha(bk/'backup-sha.json')==receipt['backup']
events=[json.loads(t) for t in (bk/'events.log').read_text().splitlines()]
assert events[-1]['event']=='done'
entry=next(x['entry'] for x in events if x['event']=='web-live')
units=json.loads((bk/'units.json').read_text())['services']
owned=json.loads((bk/'owned.json').read_text())
space()
validate()
assert stage.resolve()==stage and stage.is_dir() and identity(stage)==owned[str(stage)]==[64514,134990]
for x in [stage/'be',stage/'BE6.tgz',stage/'FE4.tgz']:
 assert x.resolve()==x and identity(x)==owned[str(x)]
assert set(stage.iterdir())=={stage/'be',stage/'BE6.tgz',stage/'FE4.tgz'}
for x in [stage,*stage.rglob('*')]:
 assert not x.is_symlink() and not x.is_mount() and x.stat().st_dev==64514 and (x.is_dir() or (x.is_file() and x.stat().st_nlink==1))
for k in ['BE6','FE4']:
 assert sha(stage/(k+'.tgz'))==receipt['artifacts'][k]
with tarfile.open(stage/'BE6.tgz') as tf:
 inv={str(F(i.name)):hashlib.sha256(tf.extractfile(i).read()).hexdigest() for i in tf if i.isfile()}
assert {str(x.relative_to(stage/'be')):sha(x) for x in (stage/'be').rglob('*') if x.is_file()}==inv
for path,h in inv.items():
 if path.startswith('bin/'):assert sha(F('/opt/quantlab')/path)==h
assert str(stage) not in F('/proc/self/mountinfo').read_text()
assert str(stage) not in run('docker','inspect','--format','{{json .Mounts}}',*run('docker','ps','-aq').split())
for f in [F('/etc/systemd/system'),F('/run/systemd/system'),F('/etc/nginx')]:
 for x in f.rglob('*'):
  if x.is_symlink():assert not str(x.resolve()).startswith(str(stage))
  elif x.is_file():assert str(stage).encode() not in x.read_bytes()
assert not os.path.lexists('/var/www/quantlab/.next-'+tag)
assert not os.path.lexists('/run/quantlab-filter-worker-04.env')
assert not os.path.lexists('/run/systemd/system/quantlab@backtest.service.d/zzzzz-filter-04.conf')
for p in F('/proc').glob('[0-9]*'):
 try:
  for x in [p/'cwd',p/'exe',p/'root',*(p/'fd').iterdir()]:
   try: assert not os.readlink(x).startswith(str(stage))
   except FileNotFoundError:pass
  assert str(stage).encode() not in (p/'maps').read_bytes()
  assert str(stage).encode() not in (p/'cmdline').read_bytes()
 except (FileNotFoundError,ProcessLookupError):pass
assert identity(stage)==owned[str(stage)] and stage.resolve()==stage
print('verified',stage,identity(stage),len(inv))
shutil.rmtree(stage)
assert not os.path.lexists(stage)
print('absent',stage)
space()
validate()
