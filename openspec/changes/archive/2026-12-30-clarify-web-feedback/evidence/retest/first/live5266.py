from pathlib import Path
import json,os,subprocess,tempfile,time
root=Path.cwd()
here=root/'openspec/changes/archive/2026-12-15-paginate-stock-sidebar/integration'
tmp=root/'live5266'
tmp.mkdir()
print(tmp,flush=True)
jobs=[]
def start(which,package,key,**extra):
    source=tmp/(which+'.go')
    overlay=tmp/(which+'.json')
    base=(here/(which+'.go.txt')).read_text()
    assert base.count('i < 900;')==1
    source.write_text(base.replace('i < 900;', 'i < 52000;'))
    overlay.write_text(json.dumps({'Replace':{str(root/package/'sidebar_live_test.go'):str(source)}}))
    process=subprocess.Popen(['go','test','-count=1','-timeout','90m','-overlay',str(overlay),'-v','./'+package,'-run','^TestSidebarLive$'],stdout=(tmp/which).open('w'),stderr=subprocess.STDOUT,env=dict(os.environ,LIVE_DIR=str(tmp),**extra))
    jobs.append(process)
    for i in range(600):
        if (tmp/key).exists() and (tmp/key).read_text():return (tmp/key).read_text()
        if process.poll() is not None: break
        time.sleep(.1)
    raise RuntimeError((tmp/which).read_text())
try:
    rpc=start('market','app/market/internal/server','rpc')
    addr=start('gateway','app/gateway/interfaces/handler','http',LIVE_RPC=rpc)
    print('SIDEBAR_LIVE='+addr,flush=True)
    while not (tmp/'stop').exists() and not any(j.poll() is not None for j in jobs): time.sleep(1)
finally:
    (tmp/'stop').touch()
    results=[j.wait(timeout=20) for j in jobs]
    print('results',results)
    assert not any(results)
