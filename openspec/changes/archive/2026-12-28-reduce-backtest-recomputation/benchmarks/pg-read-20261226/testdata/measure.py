import sys,time,threading,statistics,math
from query import *
# COPY frames go to psql over a Unix-domain socket inside the isolated cgroup.
# Only monitor and aggregate data leave the container during timed trials.
def point():
    meter.stdin.write("sample\n")
    meter.stdin.flush()
    v=list(map(int,meter.stdout.readline().split()))
    assert len(v)==11
    return [time.monotonic_ns()]+v
def dbstats():
    return list(map(int,sql("SELECT temp_bytes, temp_files, blks_read, blks_hit FROM pg_stat_database WHERE datname='quotes'").split('|')))
def drain(event,samples):
    while not event.wait(.08):
        samples.append(point())
def measure(name,trial,seq,path):
    print(time.strftime('%T'),'start',name,trial,seq,flush=True)
    qs=list(queries(name))
    statement='BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY; SET LOCAL statement_timeout=90000;\n'+''.join('COPY ('+q+') TO STDOUT;\n' for q in qs)+'COMMIT;\n'
    before=dbstats()
    stop=threading.Event()
    data=[point()]
    thread=threading.Thread(target=drain,args=(stop,data))
    thread.start()
    try:
        p=sp.run(['docker','exec','-i',db,'bash','-c','exec psql -qXAt -U postgres -d quotes -v ON_ERROR_STOP=1 >/dev/null'],input=statement,capture_output=True,text=True)
    finally:
        stop.set()
        thread.join()
        data.append(point())
    if p.returncode:raise ValueError(p.stderr[:280])
    after=dbstats()
    f=path/(str(seq)+'-'+name+'.tsv')
    f.write_text(''.join('\t'.join(map(str,a))+'\n' for a in data))
    sub=lambda i:data[-1][i]-data[0][i]
    peak=lambda i:max(d[i] for d in data)/1048576
    span=sub(0)/1e9
    intervals=[((y[0]-x[0])/1e9,(y[1]-x[1])/1e6)for x,y in zip(data,data[1:])]
    util=sorted(cpu/t for t,cpu in intervals if t>.035)
    assert not sub(10) and len(data)>=3 and max(t for t,cpu in intervals)<1
    r=dict(variant=name,trial=trial,order=seq,queries=len(qs),elapsed=span,cpu=sub(1)/1e6,system=sub(3)/1e6,cores=sub(1)/1e6/span,p95=util[math.ceil(.95*len(util))-1],rss_cgroup=peak(6),anon=peak(7),file=peak(8),shmem=peak(9),starting_anon=data[0][7]/1048576,anon_shmem=max(x[7]+x[9] for x in data)/1048576,temp=peak(11),temp_total=(after[0]-before[0])/1048576,temp_files=after[1]-before[1],read=after[2]-before[2],hits=after[3]-before[3],throttles=sub(4),gap_ms=max(t for t,cpu in intervals)*1000,samples=len(data),oom=sub(10),raw=f.name,sha=hashlib.sha256(statement.encode()).hexdigest())
    with (path/'samples.jsonl').open('a') as out:print(json.dumps(r),file=out)
    print(time.strftime('%T'),'done',name,trial,*[round(r[k],2) for k in ('elapsed','cpu','anon','temp','temp_total','read','hits','p95')],flush=True)
if __name__=='__main__':
    plan=['preA','preL','preS','preB128','preR','D-128','N-128','U-128','NU-128','NU-256','NU-512']
    path=Path(sys.argv[1])
    path.mkdir(exist_ok=False)
    meter=sp.Popen(['docker','exec','-i',db,'bash','-c',Path('meter.sh').read_text()],stdin=sp.PIPE,stdout=sp.PIPE,text=True,bufsize=1)
    seq=0
    try:
        for trial,names in enumerate([plan,plan[::-1],plan[3:]+plan[:3]],1):
            for name in names:
                seq+=1
                measure(name,trial,seq,path)
    finally:
        meter.stdin.write('bye\n')
        meter.stdin.flush()
        meter.wait(timeout=5)
    print("COMPLETE",seq)
