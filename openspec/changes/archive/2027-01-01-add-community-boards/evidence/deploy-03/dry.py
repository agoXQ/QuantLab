import os,sys,subprocess as sp,hashlib,json,pathlib,time,shlex,urllib.request as req,urllib.error as err
P=pathlib.Path
d=P(__file__).resolve().parent
main=P('/Users/agoxq/Documents/Project/QuantLab')
name='add-community-boards'
dev='/Users/agoxq/Documents/Project/QuantLab/../AiNativeDevFlow/bin/devflow'
trees=[P(t) for t in ["/Users/agoxq/.devflow/worktrees/a7adb9e1677e12e768ce536f/QuantLab","/Users/agoxq/.devflow/worktrees/7d19cd62cc4ac83536560a3e/QuantLab-FE"]]
builds=[P(t) for t in ["/Users/agoxq/.devflow/test-runs/boards-0101-g1-b-build","/Users/agoxq/.devflow/test-runs/boards-0101-g1-fix-f-build"]]
def need(x,label):
    if not x:raise RuntimeError(label)
def until(p,label):
    while True:
        line=p.stdout.readline()
        if not line:raise RuntimeError('stopped before '+label)
        print(line.decode().strip(),flush=True)
        if line.startswith(label.encode()):return
def send(p,b):
    p.stdin.write(b)
    p.stdin.flush()
def request(path):
    with req.urlopen('https://quantlab.wang'+path,timeout=14) as r:return r.read(),r.headers

bm=json.loads((d/'b-files.json').read_text())
fm={k[5:]:v for k,v in json.loads((d/'f-files.json').read_text()).items()}
def digest(b):return hashlib.sha256(b).hexdigest()
browser=None
try:
        browser=sp.Popen(['node',str(d/'local.mjs')],cwd=builds[1],stdin=sp.PIPE,stdout=sp.PIPE)
        until(browser,'OLD_READY')
        send(browser,b'go\n')
        until(browser,'Community browser PASS')
        browser.stdin.close()
        need(browser.wait(timeout=35)==0,'browser')

        print('pipe closed and process exited 0')
finally:
    if browser and browser.poll() is None:browser.terminate()
def web():
    global request
    def request(path):return (builds[1]/'dist'/path[1:]).read_bytes(),{'Content-Type':__import__('mimetypes').guess_type(path)[0]}
    b=(builds[1]/'dist/index.html').read_bytes()
    need(digest(b)==fm['index.html'],'homepage')
    import re
    for path in re.findall(r'(?:src|href)="(/assets/[^"]+)"',b.decode())+[next('/'+s for s in fm if '/Community-' in s and s.endswith('.css')),next('/'+s for s in fm if '/Community-' in s and s.endswith('.js'))]:
        v,h=request(path)
        need(digest(v)==fm[path[1:]] and ('css' if path.endswith('.css') else 'javascript') in h.get('Content-Type',''),'mime')
    print('JS CSS hashes and MIME PASS',flush=True)
    sp.run(['bash','deploy/verify-web.sh'],cwd=builds[1],env={**os.environ,'QUANTLAB_URL':'https://quantlab.wang'},timeout=65,check=True)

web()
