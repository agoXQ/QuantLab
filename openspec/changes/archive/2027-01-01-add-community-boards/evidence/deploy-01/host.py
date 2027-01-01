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
            if P(p.name).name.startswith('._'):
                require(p.isfile() and f.extractfile(p).read(4)==bytes.fromhex('00051607'),'metadata')
                continue
            if p.isdir():continue
            require(p.isfile() and p.name not in result and p.name in manifest and '..' not in P(p.name).parts and not P(p.name).is_absolute(),'member')
            v=f.extractfile(p).read()
            require(sha(v)==manifest[p.name],'member digest')
            result[p.name]=v
    require(set(result)==set(manifest),'incomplete')
    return result
def atomic(path,content,mode,uid=0,gid=0):
    require(path.parent.resolve()==path.parent and not path.is_symlink(),'unsafe path')
    fd,name=tempfile.mkstemp(dir=path.parent,prefix='.ql-boards-c4e49443-')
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
    tmp=web/'.current-web-boards-7d624ab0-0101-01'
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
def retry(fn):
    for _ in range(30):
        try:fn();return
        except Exception:
            time.sleep(1)
    fn()
