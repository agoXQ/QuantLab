from pathlib import Path
import sys,os,json,hashlib,subprocess as sp,shutil
e=Path(__file__).resolve().parent
d=e.parent.parent
m=d.parents[2]
v=Path(sys.argv[1])
probe=sys.argv[2]=='--probe'
assert probe or sys.argv[2]=='--deploy'
g=json.loads((d/'gates.json').read_text())['deliveries']
iso=json.loads((d/'isolation.json').read_text())['repos']
fe=v/'QuantLab-FE-3a15b44d-test'
def gates():
 sp.run(['openspec','validate',d.name,'--strict'],cwd=m,check=True)
 for name in ('QuantLab','QuantLab-FE'):
  w=v/name
  r=g[name]
  assert sp.check_output(['git','rev-parse','HEAD'],cwd=w).decode().strip()==r['commit']
  assert not sp.check_output(['git','status','--porcelain'],cwd=w)
  sp.run(['sh','.devflow/skills/deploy/scripts/check-baseline.sh',r['commit'],r['base']],cwd=w,check=True,timeout=60)
  for action in ('prepare-release','production'):
   j=json.loads(sp.check_output(['python3','scripts/devflow.py','check','--root','.','--change-root',str(m),'--change',d.name,'--action',action,'--observed-base',r['base'],'--json'],cwd=w))
   assert j['allowed'] and j['scopes'][action]==json.loads((e.parent/'approval-checks.json').read_text())[name][action]['scopes'][action]
   print(name,action,'passed')
  path=Path(iso[name]['exports'][-1]['path'])/r['file']
  assert hashlib.sha256(path.read_bytes()).hexdigest()==r['artifact']
  yield path
src=(e/'switch.py').read_bytes()
compile(src,'switch.py','exec')
cmd="""python3 -u -c 'import sys;exec(compile(sys.stdin.buffer.read(%d),"switch.py","exec"))'"""%len(src)
if probe:cmd+=' --probe'
p=sp.Popen(['ssh','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ServerAliveInterval=10','root@43.139.151.228',cmd],stdin=sp.PIPE,stdout=sp.PIPE)
try:
 p.stdin.write(src);p.stdin.flush()
 for line in p.stdout:
  print(line.decode().strip(),flush=True)
  if line.strip()==b'LOCKED' and not probe:
   files=list(gates())
   if not probe:
    tab=sp.Popen(['node','-e',(e/'old.cjs').read_text()],cwd=fe,stdin=sp.PIPE,stdout=sp.PIPE)
    assert tab.stdout.readline().strip()==b'READY'
   p.stdin.write(b'PROCEED\n');p.stdin.flush()
   for path in files:
    p.stdin.write(str(path.stat().st_size).encode()+b'\n')
    with path.open('rb') as inp:shutil.copyfileobj(inp,p.stdin)
    p.stdin.flush()
  if line.strip()==b'BROWSER' and not probe:
   print(tab.communicate(b'check\n',timeout=55)[0].decode())
   assert tab.returncode==0
   sp.run(['bash','deploy/verify-web.sh'],cwd=fe,env=dict(os.environ,QUANTLAB_URL='https://quantlab.wang'),timeout=80,check=True)
   p.stdin.write(b'PROCEED\n');p.stdin.flush()
finally:
 try:p.stdin.close()
 except BrokenPipeError:pass
 for l in p.stdout:print(l.decode().strip())
 p.wait()
 if 'tab' in globals() and tab.poll() is None:tab.stdin.close()
sys.exit(p.returncode)

