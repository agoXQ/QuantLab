from tls_api import *
assert D=='ql-reset-tlsdb-prep7259'
sql("truncate app_user,auth_reset_link,auth_reset_limit,auth_reset_audit restart identity")
pw={n:marker() for n in range(1,13)}
for n,p in pw.items(): register(n,p)
a=login(1,pw[1])
def age(n,secs):
    sql(f"update auth_reset_link set issued_at=statement_timestamp()-interval '{secs} seconds',expires_at=statement_timestamp()+interval '{900-secs} seconds' where target_id={n}")
for n,ageSec in [(3,899),(4,900),(5,901)]:
    tok,_=issue(a,n,pw[1])
    call(pub+'inspect',dict(token=tok))
    age(n,ageSec)
    val=marker()[:8]
    start=time.monotonic()
    status,d=complete(tok,val,(200,) if n==3 else (410,))
    print('age',ageSec,'HTTP',status,'latency_ms',round((time.monotonic()-start)*1000))
    login(n,val if n==3 else pw[n])
tok,_=issue(a,6,pw[1])
new=marker()*3
assert len(new)==72
complete(tok,new)
login(6,new)
print('valid ASCII 8 and 72 PASS')
tok,_=issue(a,7,pw[1])
session=login(7,pw[7])
new=marker()
sql('revoke insert on auth_reset_audit from qauser')
for op,body,auth in [(adm+"lookup",dict(email=email(7)),a),(pub+"complete",dict(token=tok,password=new,confirmation=new),None)]:
    call(op,body,auth,(503,))
sql('grant insert on auth_reset_audit to qauser')
sql("alter table auth_reset_audit add constraint qa_no_write check(action!='complete' or result!='OK' or target_id!=7)")
complete(tok,new,(503,))
login(7,pw[7])
call('users/7',auth=session)
assert sql("select session_version,state from app_user join auth_reset_link on target_id=id where id=7")=="0|PENDING"
sql("alter table auth_reset_audit drop constraint qa_no_write")
complete(tok,new)
login(7,new)
call('users/7',auth=session,want=(401,))
print("audit outage and final audit failure roll back both credential and session; same link later succeeds PASS")
tok,prior=issue(a,8,pw[1])
age(8,59)
body=prepare(a,8,pw[1])
s,d=call(adm+"issue",body,a,(429,))
assert d['retry_after']==1
age(8,60)
s,d=call(adm+"issue",body,a)
tok2=d["link"].split('=')[-1]
secrets_used.append(tok2)
call(adm+"revoke",dict(target_id='8',issue_id=prior),a,(409,))
call(pub+'inspect',dict(token=tok),want=(410,))
call(pub+'inspect',dict(token=tok2))
call(adm+"revoke",dict(target_id='8',issue_id=d['latest']['issue_id']),a)
call(pub+'inspect',dict(token=tok2),want=(410,))
print("59s retry_after=1, 60s replacement, old ID isolation, immediate revoke PASS")
tok,_=issue(a,9,pw[1])
nine=login(9,pw[9])
changed=marker()
call('users/9/password',dict(current_password=pw[9],new_password=changed),nine,(204,))
complete(tok,marker(),(410,))
login(9,changed)
for n,mutation in [(10,"update app_user set status=3 where id=10;update app_user set status=1 where id=10"),(11,"update auth_reset_policy set protected_ids='{1,2,11}';update auth_reset_policy set protected_ids='{1,2}'"),(12,"update app_user set status=2 where id=1;update app_user set status=1 where id=1")]:
    tok,_=issue(a,n,pw[1])
    sql(mutation)
    complete(tok,marker(),(410,))
    login(n,pw[n])
print('ordinary password change, status cycle, restored admin grant and issuer authority PASS')
print("credential events",sql("select action,count(*) from auth_reset_audit where result='OK' group by action order by action"))
assert sql("select count(*) from auth_reset_audit where action='issue' and result='OK' and (method is null or reason is null or actor_id is distinct from 1 or issuer_id is distinct from 1 or target_id is null or issue_id is null)")=='0'
assert sql("select count(*) from auth_reset_audit where action='complete' and result='OK' and (actor_type!='LINK_HOLDER' or actor_id is not null or issuer_id is distinct from 1 or issue_id is null)")=='0'
check_logs()
print("PASS")
