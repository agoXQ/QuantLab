from pathlib import Path as P
import os,sys,tempfile,shutil,hashlib
import remote as r
base=P(tempfile.mkdtemp(prefix="simulation-",dir=P.cwd()))
os.umask(0o022)
# This runs in an unprivileged local fixture, with no remote connection.
for key in ('root','link','rel','old','new','back','opt','backups','backup','stage','package','prior','conf','tmp','snapshot'):
 setattr(r,key,base/getattr(r,key).relative_to('/'))
r.rel.mkdir(parents=True);r.backups.mkdir(parents=True)
shutil.copytree('/private/tmp/ql-acceptance-1230/QuantLab-FE-fix-core-web-workflows-926455abf8-build4/dist',r.old);r.link.symlink_to(r.old)
r.prior.parent.mkdir();shutil.copy2('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/archive/2026-12-30-fix-core-web-workflows/evidence/release/deployed.json',r.prior)
for n in range(1475-116):(r.old/'assets'/('extra-%04d'%n)).write_text(str(n))
def localmanifest(p):
 assert p.is_relative_to(base) and p.resolve()==p and all(not f.is_symlink() for f in p.rglob('*'))
 return {str(f.relative_to(p)):r.digest(f) for f in p.rglob('*') if f.is_file()}
r.manifest=localmanifest
m=r.manifest(r.old);n={str(f.relative_to(P('/private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-build6/dist'))):r.digest(f) for f in P('/private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-build6/dist').rglob('*') if f.is_file()}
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
print(r.takebackup()['files'],'independent files verified')
payload=P('/private/tmp/ql-fb-retest-nhCYZZtv/final/QuantLab-FE-clarify-web-feedback-246c95518a-build6/quantlab-fe-246c9551.tar.gz').read_bytes()
try:r.prepare(payload[:-1]+b'a')
except AssertionError:print('wrong digest refused')
else:raise Exception('bad package accepted')
assert not r.package.exists()
print(r.prepare(payload)['copies'],'copies')
r.restorecheck()
r.switch(r.old,r.new)
assert r.verify(r.link.resolve(),'published')['index.html']==n['index.html']
r.offsets=();r.access=r.errlog=r.prior
def no_logs(x):raise FileNotFoundError('simulated log rotation')
r.counters=no_logs;r.inspect=lambda v,f: {'version':v}
r.newlink=r.identity(r.link)
print(r.rollback('simulated smoke failure'))
assert r.verify(r.link.resolve(),'rollback')['index.html']==m['index.html']

r.switch(r.back,r.new)
r.cleanup()
assert not r.stage.exists() and r.backup.exists() and r.old.exists() and r.new.exists() and r.back.exists()
print('verified reversible targets and cleanup')

