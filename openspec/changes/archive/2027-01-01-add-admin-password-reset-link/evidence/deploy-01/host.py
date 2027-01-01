import tempfile,signal,struct
def expect_line(label):
    signal.alarm(300)
    b=sys.stdin.buffer.readline(256)
    signal.alarm(0)
    require(b==label.encode()+b'\n','no '+label)
def emit(*a):print(*a,flush=True)
def archive(payload,digest,manifest):
    require(sha(payload)==digest,'archive digest')
    result={}
    with tarfile.open(fileobj=io.BytesIO(payload),mode='r:gz') as f:
        for p in f:
            require(p.isfile() and p.name not in result and p.name in manifest and '..' not in P(p.name).parts and not P(p.name).is_absolute(),'member')
            v=f.extractfile(p).read()
            require(sha(v)==manifest[p.name],'member digest')
            result[p.name]=v
    require(set(result)==set(manifest),'incomplete')
    return result
def atomic(path,content,mode,uid=0,gid=0):
    require(path.parent.resolve()==path.parent and not path.is_symlink(),'unsafe path')
    fd,name=tempfile.mkstemp(dir=path.parent,prefix='.ql-reset-d31ecca2-')
    with os.fdopen(fd,'wb') as f:
        st=os.fstat(fd)
        emit('atomic',name,st.st_dev,st.st_ino,'to',path)
        f.write(content)
        f.flush()
        os.fsync(fd)
        os.fchown(fd,uid,gid)
        os.fchmod(fd,mode)
    require(os.lstat(name).st_ino==st.st_ino,'temp identity')
    os.replace(name,path)
    require(not os.path.lexists(name),'atomic rename')
def link(to):
    tmp=web/'.current-web-reset-7259c8c1-0101-01'
    os.symlink(to,tmp)
    st=tmp.lstat()
    emit('link',tmp,st.st_dev,st.st_ino,'to',to)
    require(tmp.is_symlink() and tmp.resolve()==to,'wrong target')
    os.replace(tmp,cur)
    require(cur.resolve()==to and not os.path.lexists(tmp),'current')
def get(url):
    return run('curl','--noproxy','*','-fsS','--max-time','8',url)
def health():
    for base in ['http://127.0.0.1:8000','http://127.0.0.1']:
        require(json.loads(get(base+'/healthz'))['status']=='ok','health')
    obj=json.loads(get('http://127.0.0.1/api/v1/dashboard/metrics'))
    require(obj['code']==0 and 'today_backtests' in obj['data'],'dashboard')
def grpc():
    # Reserved synthetic high ID, no credentials or profile data.
    payload=b'\x08'+b'\xff'*8+b'\x7f\x10\x00'
    r=run('curl','--noproxy','*','-fsS','--http2-prior-knowledge','--max-time','5','-H','content-type: application/grpc','-H','te: trailers','--data-binary','@-','http://127.0.0.1:8086/user.UserService/CheckSession',data=b'\0'+struct.pack('>I',len(payload))+payload)
    require(r in (bytes.fromhex('00000000020800'),bytes(5)),'CheckSession response')
def disabled():
    require(sql("select not enabled and revision=0 from auth_reset_policy")=='t','policy')
    for route in ['admin/password-reset/access','password-reset/inspect']:
        r=run('curl','--noproxy','*','--resolve','quantlab.wang:443:127.0.0.1','--max-time','7','-sS','-w','\n%{http_code}','-H','Content-Type: application/json','-d','{}','https://quantlab.wang/api/v1/'+route)
        body,status=r.rsplit(b'\n',1)
        require(status==b'503' and json.loads(body)['reason']=='UNAVAILABLE','disabled')
def retry(fn):
    for _ in range(30):
        try:fn();return
        except Exception:
            time.sleep(1)
    fn()
def config(pw):
    c=yaml.safe_load(cfg.read_text())
    p=c['Postgres']
    u=urllib.parse.urlsplit(p['DSN'])
    require(u.path=='/quantlab_user' and u.hostname=='127.0.0.1' and u.username=='quantlab' and u.port==5432,'connection target')
    p['DSN']=urllib.parse.urlunsplit(u._replace(netloc='ql_user_reset_runtime:'+pw+'@127.0.0.1:5432'))
    p['AutoMigrate']=False
    raw=json.dumps(c,ensure_ascii=False,indent=2).encode()
    require(yaml.safe_load(raw)==c,'roundtrip')
    return raw
def check_old():
    baseline()
    health()
    require(not os.path.lexists(new) and not os.path.lexists(web/'.current-web-reset-7259c8c1-0101-01'),'release collision')
    require(not (bk/'receipt.json').exists() and not (bk/'started.json').exists(),'duplicate')
    require(checksum(bk/'verified.json')=='12aab7232f2c5c0035520b7b88eec860d4e908870a5688f49be6e2c285f2cf85','backup manifest')
    for n,v in json.loads((bk/'verified.json').read_text()).items():require(checksum(bk/n)==v,'backup changed')
    for path,v in json.loads((bk/'files.json').read_text()).items():
        require(checksum(path)==v[0]==checksum(bk/P(path).relative_to('/')),'conf drift')
    require(files(old)==json.loads((bk/'web.json').read_text()),'old assets')
    for s in expected:
        env=P('/proc/'+str(mainpid(s))+'/environ').read_bytes().split(b'\0')
        require(not any(k.startswith(b'QUANTLAB_RESET_') for k in env),'unexpected reset flags')
    require(new.parent.resolve()==new.parent and ng.read_text().count('    location /api/ {')==1,'layout')
    config('0'*64)
def planned_site(template):
    part=template[template.index('    location = /reset-password {'):template.index('    location /api/ {')]
    require(part.count('    location ')==2 and 'proxy_next_upstream off;' in part,'nginx snippet')
    base=ng.read_text()
    require('/reset-password' not in base and 'password-reset/' not in base,'route collision')
    return base.replace('    location /api/ {',part+'    location /api/ {').encode()

