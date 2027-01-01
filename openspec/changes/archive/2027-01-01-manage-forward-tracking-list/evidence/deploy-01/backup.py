fds=locks()
baseline()
idle()
require(bk.parent.resolve()==bk.parent,'backup path')
bk.mkdir(mode=0o700)
print(now(),'backup',bk,flush=True)
paths=[ng,worker,P('/etc/systemd/system/quantlab@.service')]
for name in expected:
    paths.extend([binary(name),home/('config/'+name+'.yaml')])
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

with (bk/'backtest.dump').open("xb") as f:
    sp.run([*pg,'pg_dump','-U','quantlab','-Fc','--no-owner','--no-privileges','--lock-wait-timeout=4000','quantlab_backtest'],stdout=f,check=True,timeout=220)
    f.flush()
    os.fsync(f.fileno())
print('dump',checksum(bk/'backtest.dump'),(bk/'backtest.dump').stat().st_size,flush=True)
print('before',metrics(),flush=True)
