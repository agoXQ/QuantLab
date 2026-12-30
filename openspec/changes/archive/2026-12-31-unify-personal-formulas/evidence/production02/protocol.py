from pathlib import Path as P
import os,sys,tempfile,shutil,hashlib
import remote as r
base=P(tempfile.mkdtemp(prefix='simulation-',dir=P.cwd()))
print('simulation-only',base,base.stat().st_dev,base.stat().st_ino)
os.umask(0o022)
# This runs in an unprivileged local fixture, with no remote connection.
for key in ('root','link','rel','old','new','back','opt','backups','backup','stage','package','prior','conf','tmp','snapshot'):
 setattr(r,key,base/getattr(r,key).relative_to('/'))
r.rel.mkdir(parents=True);r.backups.mkdir(parents=True)
shutil.copytree('/private/tmp/ql-formula-release.RqP5iMmu/old',r.old);r.link.symlink_to(r.old)
r.conf.parent.mkdir(parents=True);r.conf.write_text('simulation');r.C['site']=r.digest(r.conf)
r.prior.parent.mkdir();shutil.copy2('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/archive/2026-12-30-clarify-web-feedback/evidence/production/deployed.json',r.prior)
for n in range(1541-118):(r.old/'assets'/('extra-%04d'%n)).write_text(str(n))
def localmanifest(p):
 assert p.is_relative_to(base) and p.resolve()==p and all(not f.is_symlink() for f in p.rglob('*'))
 return {str(f.relative_to(p)):r.digest(f) for f in p.rglob('*') if f.is_file()}
r.manifest=localmanifest
m=r.manifest(r.old);n={str(f.relative_to(P('/private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01/dist'))):r.digest(f) for f in P('/private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01/dist').rglob('*') if f.is_file()}
for v,o in [('live',m),('published',{**m,**n}),('rollback',{**n,**m})]:
 assert [len(o),o['index.html']]==r.C['sets'][v][::2]
 r.C['sets'][v][1]=r.sha(r.listing(o))
def checked(src):
 assert r.link.resolve()==src and src.is_relative_to(base)
def run(*args):
 assert args[:3]==('mv','-Tf','--')
 assert args[3:]==(str(r.tmp),str(r.link))
 os.replace(r.tmp,r.link)
r.run=run;r.checked=checked;r.initial=lambda: {};r.idle=lambda: {};r.referenced=lambda:False
import json,base64
r.time.monotonic=lambda:1000.0+clock[0]
clock=[0]
r.access=r.errlog=r.prior
r.acquire=lambda:None
r.services=lambda:'local'
r.alerts=lambda:[]
r.recent=lambda:{'assets404':0,'critical5xx':0,'nginxErrors':0}
r.initial_again=lambda:{}
r.counters=lambda x:{}
r.inspect=lambda v,f: {'version':v,'ok':True}
r.run=lambda *args:None if args[0]=='nginx' else run(*args)
payload=P('/private/tmp/ql-formula-tests.9jXvAIln/QuantLab-FE-unify-personal-formulas-d7c0a1dd-build01/quantlab-fe-d7c0a1dd.tar.gz').read_bytes()
rollback=sys.argv[1]=='rollback'
cmds=iter([b'BACKUP',b'UPLOAD '+base64.b64encode(payload),b'SWITCH',b'AT0',b'POLL',b'AT5']+([b'ROLLBACK',b'RECHECK'] if rollback else [b'AT15',b'COMMIT']))
def recv(*args):
 s=next(cmds)
 if s==b'AT5':clock[0]=300
 if s==b'AT15':clock[0]=900
 return s
r.recv=recv
events=[]
def event(name,**data):
 json.dumps(data)
 events.append(name)
r.event=event
try:r.main()
except ValueError as e:
 assert rollback and 'requested rollback' in str(e)
assert events[:3]==['READY','BACKUP','STAGED']
assert events[3]=='SWITCHED'
if rollback:
 assert events[-2:]==['RECOVERED','CLOSED'] and r.link.resolve()==r.back
 assert r.package.exists() and (r.backup/'recovery.json').exists() and not (r.backup/'deployed.json').exists()
else:
 assert events[-1]=='SUCCESS' and r.link.resolve()==r.new and not r.stage.exists() and (r.backup/'deployed.json').exists()
print('simulation',sys.argv[1],events)
