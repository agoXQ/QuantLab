import base64,fcntl,hashlib,io,json,os,pathlib,shutil,signal,stat,subprocess,sys,tarfile,time
from pathlib import Path
root=Path('/var/www/quantlab')
cur=root/'current'
old=root/'releases/web-strategy-399d53e5-0101-01'
new=root/'releases/web-panels-19773991-0101-01'
tmp=root/'.current-web-panels-19773991-0101-01'
sha=lambda x:hashlib.sha256(x).hexdigest()
def check(x):
    if not x:raise RuntimeError('precondition failed')
def cmd(*args):
    return subprocess.check_output(args,timeout=35)
def backup():
    check(old.resolve()==old and old.is_dir())
    raw=cmd('bash','--norc','-euo','pipefail','-c','cd /var/www/quantlab/releases/web-strategy-399d53e5-0101-01 && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum')
    check(len(raw.splitlines())==1908 and sha(raw)=='5c7efb62e9e226aa4c1c6de12b349ce1ae7b8e7d9db17e315a2834056ae99e81')
    check(not any(p.is_symlink() for p in old.rglob('*')))
def original():
    check(cur.is_symlink() and cur.resolve()==old and cur.lstat().st_ino==674269 and int(cur.lstat().st_ctime)==1798792036)
def ready():
    original()
    check(not os.path.lexists(new) and not os.path.lexists(tmp))
    check(new.parent.resolve()==new.parent)
    check(shutil.disk_usage(root).free>500000000)
def verify_home(folder):
    for path in ['/','/strategies','/trainings','/backtests','/workspace','/rankings']:
        check(cmd('curl','--max-time','8','-fsS','http://127.0.0.1'+path)==(folder/'index.html').read_bytes())
    check(json.loads(cmd('curl','--max-time','8','-fsS','http://127.0.0.1/healthz'))['status']=='ok')
def switch(target):
    os.symlink(target,tmp)
    s=tmp.lstat()
    print('link',tmp,s.st_dev,s.st_ino,'target',target)
    os.replace(tmp,cur)
    check(cur.is_symlink() and cur.resolve()==target and not os.path.lexists(tmp))
def waitmsg():
    signal.alarm(300)
    line=sys.stdin.buffer.readline(3000000)
    signal.alarm(0)
    check(line.endswith(b'\n'))
    return line.strip()
def timeout(*a):raise TimeoutError('verification timed out')
signal.signal(signal.SIGALRM,timeout)
signal.signal(signal.SIGHUP,timeout)
locks=[]
for path in ['/run/quantlab-install.lock','/run/quantlab-release.lock','/run/lock/quantlab-formula-release.lock']:
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW)
    check(stat.S_ISREG(os.fstat(fd).st_mode))
    fcntl.flock(fd,fcntl.LOCK_EX|fcntl.LOCK_NB)
    locks.append(fd)
    print('lock',path,os.fstat(fd).st_ino)
ready()
backup()
cmd('nginx','-t')
verify_home(old)
print('LOCKED',time.time(),cur.resolve(),shutil.disk_usage(root).free)
if waitmsg()==b'PREPARE':
    manifest=base64.b64decode(waitmsg(),validate=True)
    check(sha(manifest)=='6e0c26e687b92968b7b960db605b5d597c68214c8ea6258083a2c29a115e2be5')
    expected={s.split('  dist/',1)[1]:s[:64] for s in manifest.decode().splitlines()}
    data=base64.b64decode(waitmsg(),validate=True)
    check(sha(data)=='fdf2e5c8499f53a8b5838e3469bb95ef951355130baca3c8942d18a9f84063d6' and len(expected)==123)
    ready()
    backup()
    with tarfile.open(fileobj=io.BytesIO(data),mode='r:gz') as f:
        check(f.getnames()==sorted(expected))
        new.mkdir(mode=0o755)
        for member in f:
            p=new/member.name
            check(member.isfile() and p.resolve()==p and new in p.parents and '..' not in p.parts)
            buf=f.extractfile(member).read()
            check(sha(buf)==expected[member.name])
            p.parent.mkdir(parents=True,exist_ok=True)
            with p.open('xb') as out:out.write(buf)
    cmd('cp','-an',str(old/'assets')+'/.',str(new/'assets')+'/')
    cmd('chmod','-R','a+rX',str(new))
    for name,digest in expected.items():check(sha((new/name).read_bytes())==digest)
    for p in (old/'assets').rglob('*'):
        if p.is_file():check((new/p.relative_to(old)).read_bytes()==p.read_bytes())
    print('STAGED',new,sha(data),len(expected),'all legacy assets checked')
    check(waitmsg()==b'SWITCH')
    backup()
    original()
    done=False
    try:
        switch(new)
        verify_home(new)
        print('ACTIVE',time.time(),cur.resolve(),cur.lstat().st_ino)
        check(waitmsg()==b'COMMIT')
        check(cur.resolve()==new and not os.path.lexists(tmp))
        verify_home(new)
        done=True
        print('SUCCESS',time.time(),cur.resolve(),sha((cur/'index.html').read_bytes()),shutil.disk_usage(root).free)
    finally:
        if not done and cur.is_symlink() and cur.resolve()==new:
            backup()
            check(cur.resolve()==new)
            switch(old)
            verify_home(old)
            print('RESTORED',time.time(),cur.resolve())
else:
    print('NO CHANGE')

