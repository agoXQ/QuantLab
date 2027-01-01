fds=locks()
baseline()
require(not (bk/'verified.json').exists(),'already verified')
require(checksum(bk/'community.dump')=='f88774e172a4dfdf8cee259a014adc47489ccbdac29886ecd1191def8e2d5a02','dump')
snap=json.loads((bk/'files.json').read_text())
for f,val in snap.items(): require(checksum(f)==checksum(bk/P(f).relative_to('/'))==val[0],'rollback')
require(files(old)==json.loads((bk/'web.json').read_text()),'web')
image=run('docker','inspect','-f','{{.Image}}',db).decode().strip()
require(image=='sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5','db image')
tmp=run('docker','run','--rm','--network','none','--memory','384m','--tmpfs','/var/lib/postgresql/data:rw,size=180m','-d','--name','ql-boards-restore-c4e49443-01','-e','POSTGRES_USER=quantlab','-e','POSTGRES_DB=quantlab_community','-e','POSTGRES_HOST_AUTH_METHOD=trust',image,'-c','listen_addresses=','-c','shared_preload_libraries=monitor').decode().strip()
require(tmp and tmp!=db,'restore container')
try:
    for i in range(50):
        try:
            if community('select 1',tmp)=='1' and b'postgres' in run('docker','exec',tmp,'cat','/proc/1/comm'):break
        except sp.CalledProcessError:pass
        time.sleep(.5)
    else:raise RuntimeError('isolated startup')
    community('create role ql_console_owner;create role ql_monitor;create role sql_ro_community;create role sql_rw_community;',tmp)
    run('docker','exec','-i',tmp,'pg_restore','--exit-on-error','-U','quantlab','-d','quantlab_community',data=(bk/'community.dump').read_bytes())
    for _ in range(2):community(migration,tmp)
    require(community(column,tmp)=='t','column default')
    require(community("begin; update public.community_content set extra='{}' where id=(select min(id) from public.community_content);select count(*)=0 from public.community_content where extra is null; rollback;",tmp)=='t','read-write')
    print('isolated community restore, twice migrated, defaults + read-write PASS',flush=True)
except sp.CalledProcessError as e:
    import re
    print([line[:140] for line in e.stderr.decode(errors='replace').splitlines() if 'ERROR:' in line and not re.search('password|secret|token|@|credential',line,re.I)][:2])
    raise
finally:
    run('docker','stop','-t','3',tmp)
meta={p.name:checksum(p) for p in bk.iterdir() if p.is_file()}
(bk/'verified.json').write_text(json.dumps(meta,sort_keys=True))
print(now(),'verified',checksum(bk/'verified.json'),'files',len(snap),'web',len(json.loads((bk/'web.json').read_text())))
