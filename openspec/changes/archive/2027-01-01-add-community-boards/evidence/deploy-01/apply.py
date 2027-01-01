import socket
ports={'user':[8086,8087],'market':[8082,8083],'formula':[8081,8098,9091],'training':[8104],'community':[8096],'gateway':[8000,18081]}
def check_unit(s,h):
    running({s:h})
    run('systemctl','is-active','quantlab@'+s)
    for port in ports[s]:
        with socket.create_connection(('127.0.0.1',port),2):pass
    if s=='user':grpc()
    if s=='gateway':health()
def checked():
    baseline()
    require(checksum(bk/'verified.json')=='6b25085ad1d133f600eef46a7d8a19f45094aa8baf3416d0df3580dac17bd383','backup')
    for f,h in json.loads((bk/'verified.json').read_text()).items():require(checksum(bk/f)==h,'backup files')
    for p,val in snap.items():require(checksum(p)==checksum(bk/P(p).relative_to('/'))==val[0],'old backup')
    require(files(old)==previous,'old web')
    require(community("select not exists(select from information_schema.columns where table_schema='public' and table_name='community_content' and column_name='extra')")=='t','db drift')
    require(not (bk/'receipt.json').exists(),'already completed')
def prepareweb(w):
    new.mkdir()
    for n,v in w.items():
        path=new/n
        require(new in path.parents and path.resolve()==path,'unsafe')
        path.parent.mkdir(parents=True,exist_ok=True)
        with path.open('xb') as f:f.write(v)
    run('cp','-an',str(old/'assets')+'/.',str(new/'assets')+'/')
    run('chmod','-R','a+rX',str(new))
    actual=files(new)
    require(all(actual.get(k)==v for k,v in fm.items()),'new files')
    require(all(actual.get(k)==v for k,v in previous.items() if k.startswith('assets/')),'prior assets')
    emit('staged assets',len(actual),'new manifest',len(fm))
def smoke():
    health()
    grpc()
    policy()
    require(community(column)=='t','column')
    for s,h in updated.items():check_unit(s,h)
    for key in ('all','stock','research','training','general','formula'):
        j=json.loads(get('http://127.0.0.1:8000/api/v1/community/boards/feed?scope=public&board='+key+'&limit=20'))
        require(j['code']==0 and type(j['data']['items']) is list,'board '+key)
    run('nginx','-t')
def webcheck():
    require(cur.resolve()==new,'web drift')
    for path in ['/','/community','/trainings','/backtests','/strategies']:
        require(sha(get('http://127.0.0.1'+path))==fm['index.html'],'entry '+path)
def change(s,v,digest):
    p=binary(s)
    _,uid,gid,mode=snap[str(p)]
    atomic(p,v,mode,uid,gid)
    run('systemctl','restart','quantlab@'+s,timeout=120)
    retry(lambda:check_unit(s,digest))
    emit('service',s,'PASS',now())
def note(p,value):
    with p.open('x') as f:
        json.dump(value,f,sort_keys=True);f.flush();os.fsync(f.fileno())
def deploy():
    checked()
    emit('LOCKED',now(),shutil.disk_usage(home).free)
    signal.alarm(1100)
    b=archive(sys.stdin.buffer.read(bs),bh,bm)
    w={path[5:]:v for path,v in archive(sys.stdin.buffer.read(fs),fh,{'dist/'+n:h for n,h in fm.items()}).items()}
    signal.alarm(0)
    checked()
    emit('CHECKED',now(),bh,fh)
    expect_line('BEGIN')
    checked()
    note(bk/'started.json',dict(at=now(),backend=bh,web=fh))
    prepareweb(w)
    try:
        community(migration)
        require(community(column)=='t','schema')
        emit('schema PASS',now())
        for s in ports:
            require(checksum(binary(s))==expected[s],'service drift')
            change(s,b['bin/'+s],updated[s])
        retry(smoke)
        emit('BACKEND',now())
        expect_line('WEB')
        original()
        require(files(old)==previous,'web drift')
        link(new)
        webcheck()
        emit('ACTIVE',now())
        expect_line('VERIFIED')
        smoke()
        webcheck()
    except Exception:
        if cur.resolve()==new and files(old)==previous:link(old)
        require(cur.resolve()==old,'external Web change')
        for s in ports:
            if checksum(binary(s))==updated[s]:
                v=(bk/binary(s).relative_to('/')).read_bytes()
                require(sha(v)==expected[s],'rollback')
                change(s,v,expected[s])
        running(expected);retry(health);grpc();policy()
        note(bk/'rollback.json',dict(at=now(),services=expected,web=str(old)))
        emit('ROLLED_BACK',now())
        raise
    note(bk/'receipt.json',dict(at=now(),commit=bc,attempt=bk.name,artifact=bh,services=updated,web=dict(commit=fc,artifact=fh,attempt=new.name,path=str(new)),smoke='pass',backup=str(bk),policyRevision=1))
    emit('SUCCESS',checksum(bk/'receipt.json'),now(),shutil.disk_usage(home).free)
fds=locks()
snap=json.loads((bk/'files.json').read_text())
previous=json.loads((bk/'web.json').read_text())
deploy()
