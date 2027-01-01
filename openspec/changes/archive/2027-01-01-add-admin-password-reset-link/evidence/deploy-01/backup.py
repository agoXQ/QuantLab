fds=locks()
baseline()
require(bk.parent.resolve()==bk.parent,'backup path')
bk.mkdir(mode=0o700)
print(now(),'backup',bk,flush=True)
paths=[binary('user'),binary('gateway'),cfg,home/'config/gateway.yaml',ng,P('/etc/systemd/system/quantlab@.service')]
for s in expected:
    paths.extend(sorted(P('/etc/systemd/system/quantlab@'+s+'.service.d').glob('*.conf')))
snap={}
for p in paths:
    require(p.is_file() and p.resolve()==p,'check source path')
    dst=bk/p.relative_to('/')
    dst.parent.mkdir(parents=True,exist_ok=True)
    shutil.copy2(p,dst)
    require(checksum(dst)==checksum(p),'copy')
    st=p.stat()
    snap[str(p)]=[checksum(p),st.st_uid,st.st_gid,stat.S_IMODE(st.st_mode)]
(bk/'files.json').write_text(json.dumps(snap))
(bk/'web.json').write_text(json.dumps(files(old)))
(bk/'timers.txt').write_bytes(run('systemctl','list-timers','quantlab-*','--all','--no-pager'))
(bk/'units.txt').write_bytes(run('systemctl','list-units','quantlab@*','--no-pager'))
dump=run(*pg,'pg_dump','-U','quantlab','-Fc','--lock-wait-timeout=4000','quantlab_user')
require(dump.startswith(b'PGDMP'),'dump')
(bk/'user.dump').write_bytes(dump)
# Retain role definitions without credential verifiers. Existing roles are not replaced.
(bk/'roles.sql').write_bytes(run(*pg,'pg_dumpall','-U','quantlab','--roles-only','--no-role-passwords'))
require(checksum(bk/'user.dump')==sha(dump),'backup readback')
print('archive bytes',len(dump),'sha256',sha(dump),flush=True)
image=run('docker','inspect','-f','{{.Image}}',db).decode().strip()
require(image=='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5','db image')
tmp=run('docker','run','--rm','--network','none','--memory','384m','--tmpfs','/var/lib/postgresql/data:rw,size=180m','-d','--name','ql-reset-restore-d31ecca2-01','-e','POSTGRES_USER=quantlab','-e','POSTGRES_DB=quantlab_user','-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'-c','listen_addresses=').decode().strip()
require(tmp and tmp!=db,'restore container')
try:
    for i in range(50):
        try:
            if sql('select 1',tmp)=='1' and b'postgres' in run('docker','exec',tmp,'cat','/proc/1/comm'):break
        except sp.CalledProcessError:pass
        time.sleep(.5)
    else:raise RuntimeError('isolated startup')
    sql('create role sql_ro_user;create role sql_rw_user;',tmp)
    run('docker','exec','-i',tmp,'pg_restore','--exit-on-error','-U','quantlab','-d','quantlab_user',data=(bk/'user.dump').read_bytes())
    require(sql("select to_regclass('public.app_user') is not null and to_regclass('public.user_follow') is not null",tmp)=='t','restore')
    require(sql("begin; create temporary table ql_restore_check(i int); insert into ql_restore_check values(1);select i from ql_restore_check; rollback;",tmp)=='1','read-write')
    print('isolated PG restore + schema and read-write PASS',flush=True)
finally:
    run('docker','stop','-t','3',tmp)
meta={p.name:checksum(p) for p in bk.iterdir() if p.is_file()}
(bk/'verified.json').write_text(json.dumps(meta,sort_keys=True))
print(now(),'verified',checksum(bk/'verified.json'),'files',len(snap),'web',len(json.loads((bk/'web.json').read_text())))

