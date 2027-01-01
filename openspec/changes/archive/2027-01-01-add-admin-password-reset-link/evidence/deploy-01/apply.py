def logevent(event):
    with (bk/'events.log').open('a') as f:
        print(now(),event,file=f,flush=True)
        os.fsync(f.fileno())
    emit(now(),event)
def prepareweb(data):
    new.mkdir(mode=0o755)
    for name,v in data.items():
        p=new/name
        require(new in p.parents and p.resolve()==p,'path')
        p.parent.mkdir(parents=True,exist_ok=True)
        with p.open('xb') as f:f.write(v)
    run('cp','-an',str(old/'assets')+'/.',str(new/'assets')+'/')
    run('chmod','-R','a+rX',str(new))
    previous=json.loads((bk/'web.json').read_text())
    actual=files(new)
    require(all(actual.get(k)==v for k,v in fm.items()),'new web')
    require(all(actual.get(k)==v for k,v in previous.items() if k.startswith('assets/')),'old web')
    logevent('staged web files '+str(len(actual))+' original 128 and all old assets PASS')
def reset_files():
    values=json.loads((bk/'files.json').read_text())
    for p in [cfg,ng,binary('user'),binary('gateway')]:
        h,uid,gid,mode=values[str(p)]
        if checksum(p)!=h:
            src=bk/p.relative_to('/')
            require(checksum(src)==h,'rollback material')
            atomic(p,src.read_bytes(),mode,uid,gid)
    run('nginx','-t')
    run('systemctl','reload','nginx')
    for s in ['user','gateway']:run('systemctl','restart','quantlab@'+s,timeout=120)
    retry(health)
    running(expected)
def backend(b):
    pw=secrets.token_hex(32)
    conf=config(pw)
    site=planned_site(b['deploy/production/nginx.conf'].decode())
    require(sha(site)=='bdf2c07d3f6e0d4402acbde30e0a3e2e5604664f210c33d2b10bc6d338ef31d6','site drift')
    migrate(b['app/user/infrastructure/repository/postgres/reset.sql'],b['deploy/production/reset_grants.sql'],pw,db)
    logevent('schema migrated, permissions verified, policy disabled')
    # Confirm runtime login through the real TCP path before restarting User.
    import urllib.parse as u
    cmd=['docker','exec','-i',db,'psql','-XqAt','-v','ON_ERROR_STOP=1','-U','quantlab','-d','quantlab_user']
    out=run(*cmd,data=("\\connect postgresql://ql_user_reset_runtime:"+pw+"@127.0.0.1:5432/quantlab_user?sslmode=disable\nselect current_user,not enabled from auth_reset_policy;\n").encode())
    require(b'ql_user_reset_runtime|t' in out,'runtime auth')
    logevent('runtime role login + permission PASS')
    atomic(ng,site,0o644)
    run('nginx','-t')
    run('systemctl','reload','nginx')
    st=cfg.stat()
    atomic(cfg,conf,0o600,st.st_uid,st.st_gid)
    for svc in ('user','gateway'):
        atomic(binary(svc),b['release/'+svc],0o755)
        run('systemctl','restart','quantlab@'+svc,timeout=120)
        if svc=='user':retry(grpc)
        else:retry(health)
        logevent(svc+' restarted and checked')
    running(updated)
    require(sql("select exists(select from pg_stat_activity where usename='ql_user_reset_runtime' and datname='quantlab_user')")=='t','runtime db role')
    grpc()
    health()
    retry(disabled)
    logevent('CheckSession invalid identity denied, role, dashboard, health and disabled HTTPS PASS')
def webcheck():
    require(cur.resolve()==new,'missing current')
    for path in ['/','/trainings','/strategies','/backtests','/reset-password']:
        if path=='/reset-password':
            r=run('curl','--resolve','quantlab.wang:443:127.0.0.1','--max-time','8','-fsS','https://quantlab.wang'+path)
        else:r=get('http://127.0.0.1'+path)
        require(sha(r)==fm['index.html'],'index '+path)
    health()
    disabled()
def main():
    fds=locks()
    check_old()
    emit('LOCKED',now(),shutil.disk_usage(home).free)
    signal.alarm(600)
    b=archive(sys.stdin.buffer.read(bs),bh,bm)
    w=archive(sys.stdin.buffer.read(fs),fh,fm)
    signal.alarm(0)
    check_old()
    emit('CHECKED',now(),bh,fh)
    expect_line('BEGIN')
    check_old()
    with (bk/'started.json').open('x') as f:json.dump({'backend':bh,'web':fh,'at':now()},f)
    logevent('authorized and locked')
    prepareweb(w)
    try:
        backend(b)
    except Exception:
        logevent('backend check failed, stop before web')
        if any(checksum(p)!=v[0] for p,v in json.loads((bk/'files.json').read_text()).items()):
            require(sql("select not enabled and revision=0 and not exists(select from auth_reset_link) from auth_reset_policy")=='t','unsafe rollback')
            reset_files()
            logevent('preactivation service files restored and verified, additive schema retained')
        raise
    emit('BACKEND',now())
    expect_line('WEB')
    original()
    require(files(old)==json.loads((bk/'web.json').read_text()),'old assets changed')
    link(new)
    try:
        webcheck()
        emit('ACTIVE',now())
        expect_line('VERIFIED')
        running(updated)
        grpc()
        webcheck()
    except Exception:
        if cur.resolve()==new and files(old)==json.loads((bk/'web.json').read_text()):
            link(old)
            health()
            logevent('web switched back to prior version, backend remains disabled')
        raise
    receipt={'at':now(),'commit':bc,'artifact':bh,'attempt':'reset-d31ecca2-0101-01','services':updated,'web':{'commit':fc,'artifact':fh,'attempt':new.name,'path':str(new)},'policy':'disabled','smoke':'pass','backup':str(bk)}
    with (bk/'receipt.json').open('x') as f:
        json.dump(receipt,f,sort_keys=True)
        f.flush()
        os.fsync(f.fileno())
    logevent('SUCCESS '+checksum(bk/'receipt.json')+' available '+str(shutil.disk_usage(home).free))
main()

