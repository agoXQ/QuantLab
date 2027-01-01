"""Local disposable PG16 only. Exact credential publisher, role validator and client probes.
No published ports, cloud endpoints, real role passwords, or application rows.
"""
import contextlib,os,sys,time,subprocess,runpy,tempfile,secrets,re,json,types
from pathlib import Path
here=Path(__file__).resolve().parent
prior=here.parent/'deploy-1230'
def mod(name):
    return types.SimpleNamespace(**runpy.run_path(str(prior/name)))
login=mod(here/"login.py")
v=mod("verify-clients.py")
edge=mod("pg-edge.py")
b=v.B
def run(*cmd,data=None,safe=False):
    p=subprocess.run(cmd,input=data,capture_output=True,timeout=130)
    if p.returncode and not safe:
        raise RuntimeError("command failed "+str(cmd[0])+" "+str(cmd[1])+" rc="+str(p.returncode))
    return p
def docker(*args,data=None):
    return run('docker',*args,data=data).stdout.decode().strip()
def cleanup(kind,name):
    for _ in range(20):
        if run('docker',kind,'rm',name,safe=True).returncode==0:return
        time.sleep(.3)
    raise RuntimeError("inspect disposable "+name)
def simulate(base,stack):
    host=os.getenv("DOCKER_HOST") or docker("context","inspect","--format","{{.Endpoints.docker.Host}}")
    assert host.startswith("unix:///") and docker('image','inspect',b.PG_IMAGE,'-f','{{.Id}}')==b.PG_IMAGE
    net='sql-probe-'+secrets.token_hex(8)
    nid=docker('network','create','--internal','--subnet',edge.SUBNET,'--gateway',edge.GW,net)
    stack.callback(cleanup,'network',nid)
    def vol(kind):
        name=docker('volume','create',net+'-'+kind)
        stack.callback(cleanup,'volume',name)
        return name
    def put(src,dest,uid):
        docker('run','--pull=never','--rm','--network','none','-v',dest+':/out','-v',str(src)+':/in:ro',
               'alpine:3.21','sh','-ec','cp -R /in/. /out/; chown -R '+uid+' /out; chmod 700 /out; chmod 600 /out/*')
    tls,files=vol('tls'),vol('clients')
    cert=base/'cert';cert.mkdir()
    conf=cert/'x.cnf'
    conf.write_text('[req]\ndistinguished_name=dn\nx509_extensions=v3\nprompt=no\n[dn]\nCN='+edge.DNS+'\n[v3]\nsubjectAltName=DNS:'+edge.DNS+'\nbasicConstraints=CA:true\n')
    run('openssl','req','-x509','-newkey','rsa:2048','-nodes','-days','1','-config',conf,'-keyout',cert/'tls.key','-out',cert/'tls.crt')
    dirs=base/'keys';dirs.mkdir(mode=0o700)
    (dirs/'hmac').write_text(secrets.token_hex(48))
    (dirs/'ca.pem').write_bytes((cert/'tls.crt').read_bytes())
    put(cert,tls,'70:70')
    pg=docker('run','--rm','--pull=never','-d','--network',nid,'--network-alias',edge.DNS,'--ip',edge.PGIP,
        '--tmpfs',b.PGDATA+':rw,size=512m','--log-driver=none','-v',tls+':/tls:ro',
        '-e','POSTGRES_PASSWORD='+secrets.token_hex(36),b.PG_IMAGE,'-c','ssl=on','-c','ssl_cert_file=/tls/tls.crt',
        '-c','ssl_key_file=/tls/tls.key','-c','shared_preload_libraries=monitor')
    stack.callback(run,'docker','stop','-t','6',pg,safe=True)
    for _ in range(100):
        if run('docker','exec',pg,'pg_isready','-U','postgres','-h','127.0.0.1',safe=True).returncode==0:break
        time.sleep(.35)
    else: raise RuntimeError('temporary PG unavailable')
    def sql(db,stmt):
        return docker('exec','-i',pg,'psql','-XAtqw','-v','ON_ERROR_STOP=1','-U','postgres','-d',db,data=stmt.encode())
    assert sql('postgres','show server_version_num')=='160016'
    ctl=v.CTL
    databases=list(b.DBS)
    writes=json.loads((here.parent/'deploy-1230/market-coverage.json').read_text())['counts']
    reads={'sql_ctl':ctl,**{'sql_ro_'+d[9:]:d for d in databases}}
    writers={'sql_rw_'+d[9:]:d for d in databases if writes[d]['delete']}
    assert (len(reads),len(writers))==(12,6)
    m={'system':sql('postgres','SELECT system_identifier FROM pg_control_system()'),'roleMarker':'d9-'+secrets.token_hex(32)}
    marker=m['roleMarker']
    sql('postgres',''.join('CREATE DATABASE '+d+' TEMPLATE template0;\n' for d in [ctl,*databases]))
    sql(ctl,"COMMENT ON DATABASE "+ctl+" IS '"+marker+"';CREATE SCHEMA ql_console; CREATE TABLE ql_console.intent(state text);")
    for name in [*reads,*writers,'ql_console_owner']:
        sql(ctl,f"CREATE ROLE {name} NOLOGIN NOINHERIT; COMMENT ON ROLE {name} IS '{marker}';"+
            ''.join(f"ALTER ROLE {name} SET {k}='{value}';" for k,value in v.POLICY.items()))
    rules=edge.delta(b,"sql-0b46dae-da55eb1-04",list(writers.values()))[1]
    docker('exec','-i','-u','postgres',pg,'sh','-ec',
           'cd "$PGDATA"; cat >add.tmp; cat pg_hba.conf >>add.tmp; chmod 600 add.tmp; mv add.tmp pg_hba.conf',data=rules)
    assert sql(ctl,'SELECT pg_reload_conf()')=='t'
    time.sleep(.5)
    assert sql(ctl,'SELECT count(*) FROM pg_hba_file_rules WHERE error IS NOT NULL')=='0'
    for mode,mapping in [('read',reads),('write',{**reads,**writers})]:
        login.phase(mode,m,reads,writers,dirs,(os.getuid(),os.getgid()),lambda stmt:sql(ctl,stmt),lambda:None)
        print('activated synthetic roles',mode,len(mapping),flush=True)
        copy=base/mode;copy.mkdir()
        for name in ['ca.pem',*mapping]:(copy/name).write_bytes((dirs/name).read_bytes())
        put(copy,files,'10003:10010')
        args=v.command(mapping,nid,'ql-client-'+secrets.token_hex(8))
        args=args[args.index('run'):args.index('--mount')]+['-v',files+':/run/secrets:ro']+args[args.index('--entrypoint'):]
        result=run('docker',*args,safe=True)
        if result.returncode:
            failure=re.fullmatch(rb'FAIL (input|login|policy|wrongdb|cleartext) ([0-9]{1,2})\n?',result.stdout)
            raise RuntimeError(failure[0] if failure else 'client bootstrap failed '+str(result.returncode))
        assert result.stdout.strip()==('PASS '+str(len(mapping))).encode()
        print('PASS TLS verify-full, role defaults, cross-database and cleartext rejection',len(mapping),flush=True)
    login.phase("freeze",m,reads,writers,dirs,(os.getuid(),os.getgid()),lambda stmt:sql(ctl,stmt),lambda:None)
    assert sql(ctl,"select count(*) from pg_roles where rolname ~ '^sql_' and rolcanlogin")=='0'
    print('PASS freeze')
if __name__=='__main__':
    os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix='sql-auth-') as temp, contextlib.ExitStack() as stack:
        simulate(Path(temp).resolve(strict=True),stack)
    print('PASS disposable clients cleaned')
