import subprocess as sp,json,sys,base64,zlib,hashlib,shlex,os
from pathlib import Path
assert __debug__
folder=Path(__file__).resolve().parent
root=Path('/Users/agoxq/Documents/Project/QuantLab')
tree=Path('/Users/agoxq/.devflow/worktrees/ca68851d7fc93398b7cfb320/QuantLab')
change=folder.parent.parent
artifact=Path('/Users/agoxq/.devflow/test-runs/forward-ipo-7ef9b358-03-build/dist/backtest')
H='e675dc23ce49dedb517b32cf23cb884274a108ee'
M='908bab73387871a15959639c89672a67305393ed'
R='729f3b870d3d54cf7e1818c0ee27d60c66c025140975380a9fe9a96f3e9980ab'
attempt='forward-ipo-e675dc23-01'
def read(name):return json.loads((folder/name).read_text())
def sha(path):return hashlib.sha256(path.read_bytes()).hexdigest()
data=read('deploy.json')
assert data['execution']['attempt']==attempt and data['observed']['base']==M and data['observed']['main']==H
assert data['execution']['artifact']=='e6967c799ceb20496a5e45265c15cf938958b1f925acb2c15095fb4989f5f420'
assert data['observed']['revision']=='sql-0b46dae-da55eb1-05'
assert data['target']['targetId']=='prod/quantlab.wang/backend'
assert sha(change/'test-report.md')=='b1f55be77916789ad176ee5d9ba465ce6968a3a0ed50b97a783a49001fd0434e'
assert sha(change/'release.md')=='e4a0e4a056adabc3cae5b6e312da520b21d746645fd9de87909779c8d2a8965e'
def verify():
 assert sha(artifact)==data['execution']['artifact'] and artifact.stat().st_size==73638072
 assert sp.check_output(['git','rev-parse',H+'^1'],cwd=tree,text=True).strip()==M
 assert sp.check_output(['git','ls-remote','origin','refs/heads/dev'],cwd=tree,text=True).split()[0]==H
def gate(action,name):
 args=['/Users/agoxq/Documents/Project/AiNativeDevFlow/bin/devflow','check' if action=='production' else 'release',*shlex.split('--change fix-forward-ipo-window --change-root /Users/agoxq/Documents/Project/QuantLab --root /Users/agoxq/.devflow/worktrees/ca68851d7fc93398b7cfb320/QuantLab --json'),'--action',action,'--input',str(folder/('after-status.json' if action=='status' else 'deploy.json'))]
 if action!='status':args+=['--release',R]
 if action=='production':args+=['--observed-base',M]
 r=sp.run(args,cwd=tree,capture_output=True,text=True,timeout=30)
 (folder/(name+'.json')).open('x').write(r.stdout)
 o=json.loads(r.stdout)
 print(name,r.returncode,o.get('state'),o.get('missing'),flush=True)
 if action=='status' and o.get('state')=='pending':return o
 assert r.returncode==0 and o['allowed']
 if action=='production':assert o['groups']==read('authorized.json')['groups'] and o['memberScopes']==read('authorized.json')['memberScopes']
 return o
assert gate('status','execution-status')['state']=='merged'
verify()
gate('production','execution-pre')
raw=(folder/'remote.py').read_bytes()
compile(raw,'remote.py','exec')
remote='import base64,zlib;exec(compile(zlib.decompress(base64.b64decode('+repr(base64.b64encode(zlib.compress(raw)))+')),"remote.py","exec"))'
with sp.Popen(['ssh','-o','BatchMode=yes','-o','ServerAliveInterval=15','-o','ServerAliveCountMax=10','root@43.139.151.228','python3 -u -c '+shlex.quote(remote)],stdin=sp.PIPE,stdout=sp.PIPE) as p:
 first=p.stdout.readline()
 print(first.decode(),end='',flush=True)
 assert json.loads(first)['event']=='locked' and json.loads(first)['attempt']==attempt
 for cwd in [root,tree]:
  sp.run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',H,H],cwd=cwd,timeout=45,check=True)
 verify()
 gate('production','locked-auth')
 intent=gate('begin','deployment-ready')
 assert intent['state']=='ready' and intent['next']=='deploy' and intent['operationId']==attempt and intent['commit']==H and intent['releaseId']==R
 assert intent['expectedBase']==M and intent['expectedRevision']==data['observed']['revision']
 pending=gate('status','locked-pending')
 assert pending['state']=='pending' and pending['operationId']==attempt and pending['releaseId']==R and pending['members']==['fix-forward-ipo-window']
 copy=next((change/'releases').glob('*/'+R+'/'+hashlib.sha256(attempt.encode()).hexdigest()+'.intent.json'))
 actual=json.loads(copy.read_text())
 assert actual['execution']==data['execution'] and actual['groups']==read('authorized.json')['groups']
 assert actual['decisions']['fix-forward-ipo-window']['production'] in json.loads((change/'gates.json').read_text())['approvals']
 verify()
 p.stdin.write(('authorized '+attempt+' '+H+'\n').encode())
 with artifact.open('rb') as f:
  for chunk in iter(lambda:f.read(1048576),b''):p.stdin.write(chunk)
 p.stdin.flush()
 print('sent verified artifact',flush=True)
 for line in p.stdout:print(line.decode().strip(),flush=True)
 sys.exit(p.wait())
