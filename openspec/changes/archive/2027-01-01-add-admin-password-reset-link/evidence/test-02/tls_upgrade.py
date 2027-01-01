"""Run in the private QA stack after tls_fixture.py; no external data or production traffic."""
from tls_api import *
from tls_fixture import B, put
import subprocess as sp, base64, pathlib
assert D=="ql-reset-tlsdb-abfdaf" and N=="ql-reset-tls-abfdaf"
assert sql("select current_database()")=="postgres"
# Keep the HTTPS reverse proxy. Use a separate PG database and the same isolated service identity.
def local(cmd):
    return run('docker','exec',N,'sh','-ec',cmd)
def qa(q,*args):
    return sql(q,'-d','qa_upgrade',*args)
def stop(svc):
    # Only the named fixture's own service started for this test may be signaled.
    for pid in local('pidof '+svc).split():
        assert pid.isdecimal()
        args=local('cat /proc/'+pid+'/cmdline').strip(chr(0)).split(chr(0))
        if args[0]=='/run/rosetta/rosetta':
            assert args[1]==args[2]
            args=args[2:]
        assert args[0] in ['/tmp/'+svc,'/tmp/old/'+svc] and args[1:]==['-f','/qa/'+svc+'.json']
        local('kill -TERM '+pid)
    for _ in range(40):
        if not local('pidof '+svc+' || true'):return
        time.sleep(.25)
    raise RuntimeError('service shutdown not confirmed')
def start(svc,old=False):
    prefix='previous-' if old else ''
    binary='/tmp/old/'+svc if old else '/tmp/'+svc
    log='/qa/'+prefix+svc+'.log'
    run('docker','exec','-d',N,'sh','-c',f'exec {binary} -f /qa/{svc}.json >{log} 2>&1')
    time.sleep(1.5)
    assert local("pidof "+svc)
def startold():
    stop("gateway")
    stop("user")
    local("mkdir /tmp/old; if test -S /qa/private.sock; then mv /qa/private.sock /qa/previous.sock;fi")
    sql('create database qa_upgrade')
    pg=A/'legacy/app/user/infrastructure/repository/postgres/migrations.go'
    qa(pg.read_text().split(chr(96))[1])
    qa("grant select,insert,update,delete on app_user,user_follow to qauser;grant usage on sequence app_user_id_seq,user_follow_id_seq to qauser;")
    local("sed -i 's,/postgres?sslmode,/qa_upgrade?sslmode,g' /qa/user.json")
    for svc in ['user','gateway']:
        run("docker","cp",str(A/("previous-"+svc)),N+":/tmp/old/"+svc)
        start(svc,True)
startold()
pw={n:marker() for n in range(1,5)}
for n,p in pw.items():register(n,p)
assert qa("select count(*) from app_user")=="4"
devices=[login(3,pw[3]),login(3,pw[3])]
other=login(4,pw[4])
admin=login(1,pw[1])
for token in devices+[other,admin]:
    for key in ['access_token','refresh_token']:
        segment=token[key].split('.')[1]
        assert 'sv' not in json.loads(base64.urlsafe_b64decode(segment+'=='))
assert qa("select count(*) from information_schema.columns where table_name='app_user' and column_name like '%version'")=='0'
print('old schema, 4 users and 4 logins via old Linux User & Gateway, no sv in 8 JWTs PASS')
qa("update app_user set membership_tier='PRO',bio='preserved',strategy_count=8,backtest_count=5 where id=3;insert into user_follow(follower_id,followee_id)values(3,4);")
def preserved():
    return qa("select username,email,membership_tier,bio,strategy_count,backtest_count,creator_status,verified_status,(select count(*) from user_follow where follower_id=3) from app_user where id=3")
before=preserved()
run('docker','exec',D,'sh','-ec','createdb -U postgres qa_recovery; pg_dump -U postgres -Fc qa_upgrade | pg_restore --exit-on-error -U postgres -d qa_recovery')
assert sql("select count(*) from app_user",'-d','qa_recovery')=='4'
assert sql("select count(*) from user_follow",'-d','qa_recovery')=='1'
prod=B/'deploy/production'
migration=(B/'app/user/infrastructure/repository/postgres/reset.sql').read_text()
locker=sp.Popen(['docker','exec',D,'psql','-XqAt','-U','postgres','-d','qa_upgrade','-c',"begin; lock table app_user in access share mode;select pg_sleep(3);commit"],stdout=sp.DEVNULL)
try:
    for _ in range(20):
        if qa("select count(*) from pg_locks where relation='app_user'::regclass and mode='AccessShareLock' and granted")!='0':break
        time.sleep(.1)
    try:qa("begin; set local lock_timeout='100ms';"+migration+"commit;")
    except sp.CalledProcessError as e:assert b'lock timeout' in e.output
    else:raise AssertionError("expected lock timeout")
finally:assert locker.wait()==0
assert qa("select count(*) from information_schema.columns where table_name='app_user' and column_name like '%version'")=='0'
for _ in range(2):qa("begin;set local lock_timeout='3s';"+migration+"commit;")
qa((prod/'reset_grants.sql').read_text(),'-v','runtime=qauser')
assert qa("select count(*) from app_user where session_version=0 and eligibility_version=0")=='4'
assert qa("select enabled from auth_reset_policy")=='f'
print('backup read back, lock timeout leaves no column, double migration, version defaults and disabled state PASS')
# Mixed binaries deliberately tested only in QA, while the policy stays disabled.
stop("gateway")
start("gateway")
call('users/3',auth=devices[0],want=(503,))
call(adm+'access',{},admin,(503,))
print('new Gateway + legacy User missing CheckSession denies authenticated traffic and issuance PASS')
stop("gateway")
start("gateway",True)
stop("user")
start("user")
call('users/3',auth=devices[0])
assert qa("select enabled from auth_reset_policy")=='f'
stop("gateway")
start("gateway")
call(adm+'access',{},admin,(503,))
call('users/3',auth=devices[1])
minted=call('users/token/refresh',dict(refresh_token=devices[0]['refresh_token']))[1]
assert minted['access_token']
print('new User + old Gateway compatible while disabled, old JWT and refresh valid pre-reset PASS')
manifest=local("cat /qa/manifest")+'\n'
qa((prod/'reset_activate.sql').read_text(),'-v','manifest='+manifest,'-v','expected_revision=0')
oldlink,_=issue(admin,4,pw[1])
tok,_=issue(admin,3,pw[1])
new=marker()
complete(tok,new)
qa("update auth_reset_policy set enabled=false where revision=1")
assert qa("select enabled,revision from auth_reset_policy")=="f|2"
assert qa("select count(*) from auth_reset_link where token_digest is not null")=='0'
call(pub+'inspect',dict(token=oldlink),want=(503,))
for v in devices+[minted]:
    call('users/3',auth=v,want=(401,))
    call('users/token/refresh',dict(refresh_token=v['refresh_token']),want=(401,))
call("users/login",dict(email=email(3),password=pw[3]),want=(401,))
login(3,new)
call('users/4',auth=other)
call('users/token/refresh',dict(refresh_token=other['refresh_token']))
assert preserved()==before
qa((prod/'reset_activate.sql').read_text(),'-v','manifest='+manifest,'-v','expected_revision=2')
call(pub+'inspect',dict(token=oldlink),want=(410,))
print("rollback switch: 3 old pairs rejected, bystander and profile, membership, follow and counts preserved, old link never revived PASS")
print("PASS")
