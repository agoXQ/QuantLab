fds=locks()
baseline()
dump=(bk/'user.dump').read_bytes()
require(sha(dump)=='3c1a3b2879460b3ccc37d561238b55b297970c080891c80e660df14c592a7831','dump')
snap=json.loads((bk/'files.json').read_text())
for p,val in snap.items():require(checksum(p)==checksum(bk/P(p).relative_to('/'))==val[0],'backup')
require(not (bk/'verified.json').exists(),'verified already')
image=run('docker','inspect','-f','{{.Image}}',db).decode().strip()
require(image=='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5','db image')
tmp=run('docker','run','--rm','--network','none','--memory','384m','--tmpfs','/var/lib/postgresql/data:rw,size=180m','-d','--name','ql-reset-restore-d31ecca2-01','-e','POSTGRES_USER=quantlab','-e','POSTGRES_DB=quantlab_user','-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'-c','listen_addresses=','-c','shared_preload_libraries=ql_monitor').decode().strip()
require(tmp and tmp!=db,'restore container')
try:
    for i in range(50):
        try:
            if sql('select 1',tmp)=='1' and b'postgres' in run('docker','exec',tmp,'cat','/proc/1/comm'):break
        except sp.CalledProcessError:pass
        time.sleep(.5)
    else:raise RuntimeError('isolated startup')
    sql('create role ql_console_owner;create role ql_monitor;create role sql_ro_user;create role sql_rw_user;',tmp)
    run('docker','exec','-i',tmp,'pg_restore','--exit-on-error','-U','quantlab','-d','quantlab_user',data=(bk/'user.dump').read_bytes())
    require(sql("select to_regclass('public.app_user') is not null and to_regclass('public.user_follow') is not null",tmp)=='t','restore')
    require(sql("begin; create temporary table ql_restore_check(i int); insert into ql_restore_check values(1);select i from ql_restore_check; rollback;",tmp)=='1','read-write')
    print('isolated PG restore + schema and read-write PASS',flush=True)
    migrate(ddl,grants,secrets.token_hex(32),tmp)
    print('isolated migration + least privilege + disabled PASS',flush=True)
except sp.CalledProcessError as e:
    import re
    err=e.stderr.decode(errors='replace')
    print('diagnostic',e.cmd[4], [x[:170] for x in err.splitlines() if 'ERROR:' in x and not re.search('password|secret|token|@|credential',x,re.I)][:2])
    raise
finally:
    run('docker','stop','-t','3',tmp)
meta={p.name:checksum(p) for p in bk.iterdir() if p.is_file()}
(bk/'verified.json').write_text(json.dumps(meta,sort_keys=True))
print(now(),'verified',checksum(bk/'verified.json'),'files',len(snap),'web',len(json.loads((bk/'web.json').read_text())))

