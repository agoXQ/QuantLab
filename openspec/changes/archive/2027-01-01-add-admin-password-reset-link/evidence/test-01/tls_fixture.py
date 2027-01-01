"""Local fixture only. Run with ROOT pointing at the matching export prefix."""
import os, subprocess as sp, secrets, json, tempfile, pathlib, time, ssl, urllib.request
P=pathlib.Path
R=os.environ["ROOT"]
B=P(R+"-b-test")
A=P(R+"-output")
D="ql-reset-tlsdb-412872"
N="ql-reset-tls-412872"
def run(*a,body=None):
    return sp.check_output(a,input=body,stderr=sp.STDOUT).decode().strip()
def sql(q, *args):
    return run("docker","exec","-i",D,"psql","-XqAt","-v","ON_ERROR_STOP=1","-U","postgres",*args,body=q.encode())
def put(name,body):
    run("docker","exec","-i",N,"sh","-ec","umask 077; cat > /qa/"+name,body=body)
def generate():
    os.environ["POSTGRES_PASSWORD"]=secrets.token_hex(24)
    run("docker","run","--rm","-d","--name",D,"--tmpfs","/var/lib/postgresql/data:rw","-e","POSTGRES_PASSWORD","-p","127.0.0.1::8443","postgres:16")
    for _ in range(40):
        try:
            run("docker","exec",D,"pg_isready","-h","127.0.0.1","-U","postgres")
            break
        except sp.CalledProcessError: time.sleep(.5)
    port=run("docker","port",D,"8443/tcp").split(":")[-1]
    origin="https://127.0.0.1:"+port
    (A/"origin").write_text(origin)
    rt=secrets.token_hex(24)
    jwt=secrets.token_hex(32)
    user=dict(Name="user.rpc",Mode="pro",ListenOn="127.0.0.1:8086",HttpPort=8087,Postgres={"DSN":"postgres://qauser:"+rt+"@127.0.0.1:5432/postgres?sslmode=disable","AutoMigrate":False,"MaxIdleConns":2,"MaxOpenConns":8},Token=dict(ActiveKeyID="k1",Keys=[dict(ID="k1",Secret=jwt)],Issuer="quantlab.user",AccessTTLSeconds=1800,RefreshTTLSeconds=1209600),Password=dict(BcryptCost=10))
    gateway=dict(HttpPort=8000,Token={k:v for k,v in user['Token'].items() if not k.endswith("Seconds")},User=dict(Endpoints=["127.0.0.1:8086"],Timeout=2000))
    pg=B/"app/user/infrastructure/repository/postgres"
    prod=B/"deploy/production"
    sql((pg/"migrations.go").read_text().split(chr(96))[1])
    sql("create role qauser login password '"+rt+"';grant select,insert,update,delete on app_user,user_follow to qauser;grant usage on sequence app_user_id_seq,user_follow_id_seq to qauser;")
    for _ in range(2):sql((pg/"reset.sql").read_text())
    sql((prod/"reset_grants.sql").read_text(),"-v","runtime=qauser")
    with tempfile.TemporaryDirectory() as tmp:
        d=P(tmp)
        (d/"sources").write_text(json.dumps(dict(MCP_QUOTA_ADMIN_ID=1,QUANTLAB_OPS_VIEWER_IDS="1,2",QUANTLAB_GRAFANA_EDITOR_IDS="1",SQL_CONSOLE=False)))
        run("python3","-B",str(prod/"reset_policy.py"),str(d/"sources"),str(d/"manifest"))
        manifest=(d/"manifest").read_text()
        run("docker","run","-d","--rm","--name",N,"--network","container:"+D,"--tmpfs","/qa:exec,mode=0700","-e","QUANTLAB_HTTP_HOST=127.0.0.1","-e","QUANTLAB_RESET_ORIGIN="+origin,"-e","QUANTLAB_RESET_SOCKET=/qa/private.sock","-e","QUANTLAB_RESET_PROOF_KEY_FILE=/qa/key","-e","QUANTLAB_RESET_ENABLED=true","-e","QUANTLAB_RESET_POLICY_FILE=/qa/manifest","-e","MCP_QUOTA_ADMIN_ID=1","-e","QUANTLAB_OPS_VIEWER_IDS=1,2","-e","QUANTLAB_GRAFANA_EDITOR_IDS=1","nginx:1.28-alpine","sleep","3600")
        put("manifest",manifest.encode())
        put("key",secrets.token_bytes(32))
        for svc,conf in [('user',user),('gateway',gateway)]:
            put(svc+".json",json.dumps(conf).encode())
            run("docker","cp",str(A/svc),N+":/tmp/"+svc)
        run("openssl","req","-x509","-newkey","rsa:2048","-nodes","-days","1","-subj","/CN=127.0.0.1","-keyout",str(d/"k"),"-out",str(d/"cert"))
        put("tls.key",(d/"k").read_bytes())
        put("tls.crt",(d/"cert").read_bytes())
    sql((prod/"reset_activate.sql").read_text(),"-v","manifest="+manifest,"-v","expected_revision=0")
    n=(prod/"nginx.conf").read_text().replace("listen 80 default_server;","listen 8443 ssl default_server;\n    ssl_certificate /qa/tls.crt;\n    ssl_certificate_key /qa/tls.key;").replace("listen [::]:80 default_server;","")
    put("site",n.encode())
    run("docker","exec",N,"mkdir","-p","/var/www/quantlab/current")
    run("docker","cp",R+"-f-build/dist/.",N+":/var/www/quantlab/current/")
    run("docker","exec",N,"sh","-ec","cp /qa/site /etc/nginx/conf.d/default.conf; nginx -t; nginx")
    for svc in ["user","gateway"]:
        run("docker","exec","-d",N,"sh","-c",f"exec /tmp/{svc} -f /qa/{svc}.json >/qa/{svc}.log 2>&1")
        time.sleep(1)
    print("isolated PG16 default schema + double migration, restricted grants and revision",sql("select revision from auth_reset_policy"))
    print(origin)
if __name__=="__main__":generate()
