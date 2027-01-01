fds=locks()
baseline()
require(not (bk/'verified.json').exists(),'already verified')
snap=json.loads((bk/'files.json').read_text())
for f,val in snap.items():require(checksum(f)==checksum(bk/P(f).relative_to('/'))==val[0],'backup mismatch')
require(files(old)==json.loads((bk/'web.json').read_text()),'old web')
image=run('docker','inspect','-f','{{.Image}}',db).decode().strip()
require(image=='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5','db image')
tmp=run('docker','run','--rm','--network','none','--memory','512m','--cpus','1','-d','--name','ql-restore-tracking-e22d0059-01','-e','POSTGRES_USER=quantlab','-e','POSTGRES_DB=quantlab_backtest','-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'-c','listen_addresses=','-c','shared_preload_libraries=monitor').decode().strip()
require(len(tmp)==64 and tmp!=db,'temp container')
try:
    for i in range(70):
        try:
            if sql("select 1",tmp)=='1' and b'postgres' in run('docker','exec',tmp,'cat','/proc/1/comm'):break
        except sp.CalledProcessError:pass
        time.sleep(.5)
    else:raise RuntimeError("isolation")
    with (bk/'backtest.dump').open('rb') as f:
        r=sp.run(['docker','exec','-i',tmp,'pg_restore','--exit-on-error','--no-owner','--no-acl','-U','quantlab','-d','quantlab_backtest'],stdin=f,stderr=sp.PIPE,timeout=210)
        if r.returncode:
            print([l[:125] for l in r.stderr.decode().splitlines() if 'ERROR:' in l][:1])
        require(not r.returncode,'restore')
    print('restored',metrics(tmp))
    require(metrics(tmp)==metrics(),'metrics drift')
    for i in range(2):
        t=time.monotonic()
        sql(ddl,tmp)
        print("migration",i+1,time.monotonic()-t)
    require(sql("begin;insert into forward_owner_locks values (1);select count(*) from forward_owner_locks;rollback;",tmp)=='1','RW')
    require(sql("select (select count(*) from forward_schedule_state)=1 and not exists(select from forward_accounts where removed_at is not null) and not exists(select from forward_contest_admins)",tmp)=='t','defaults')
    require(metrics(tmp)==metrics(),'preserve')
finally:
    run('docker','stop','-t','5',tmp)
meta={p.name:checksum(p) for p in bk.iterdir() if p.is_file()}
(bk/'verified.json').write_text(json.dumps(meta,sort_keys=True))
print(now(),'verified',checksum(bk/'verified.json'),'files',len(snap),'web',len(json.loads((bk/'web.json').read_text())))
