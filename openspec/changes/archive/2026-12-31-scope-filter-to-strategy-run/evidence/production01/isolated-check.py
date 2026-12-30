from pathlib import Path
import time,subprocess as sp,json,socket
assert socket.gethostname()=='VM-0-11-ubuntu'
tag='filter-6a7984ba-9109c653-01'
d=Path('/opt/quantlab/backups')/tag
assert d.resolve()==d
h=json.loads((d/'isolated.json').read_text())
def state():
 c=json.loads(sp.check_output(['docker','inspect','ql-restore-'+tag]))[0]
 assert c['Id']==h['id'] and c['HostConfig']['NetworkMode']=='none' and len(c['Mounts'])==1 and c['Mounts'][0]['Name']==h['mount'] and c['Mounts'][0]['Type']=='volume' and c['Image']=='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5'
 return c['State']['Status']
def events():
 return [json.loads(x) for x in (d/'events.log').read_text().splitlines() if x.endswith('}')]
print('isolated',h['id'],state())
until=time.monotonic()+2200
while time.monotonic()<until:
 e=events()
 names=[x['event'] for x in e]
 if set(names)&{'error','recovery-start','done','migrations-pass'}:break
 if 'backups-ready' in names:
  assert len([x for x in e if x['event']=='restore-pass'])==5 and state()=='exited'
  assert 'error' not in [x['event'] for x in events()]
  sp.run(['docker','start',h['id']],check=True)
  for _ in range(30):
   if sp.run(['docker','exec',h['id'],'pg_isready','-q','-U','quantlab','-h','127.0.0.1']).returncode==0:break
   time.sleep(.5)
  else:raise RuntimeError('isolated not ready')
  print('restored isolated DB ready for migration check',time.ctime())
  while time.monotonic()<until:
   names=[x['event'] for x in events()]
   if 'error' in names:break
   if 'migrations-pass' in names:
    if state()=='running':sp.run(['docker','stop',h['id']],check=True)
    print('migration verified, isolated stopped',state())
    break
   time.sleep(1)
  break
 time.sleep(0.4 if 'quiescent' in names else 2)
print('last phase',events()[-1]['event'])
