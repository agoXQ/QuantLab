from tls_api import *
assert sql("select current_database()")=="postgres" and D=="ql-reset-tlsdb-prep7259"
sql("truncate app_user,auth_reset_link,auth_reset_limit,auth_reset_audit restart identity")
pw={n:marker() for n in range(1,10)}
for n in pw:register(n,pw[n])
print("9 isolated accounts registered, bcrypt",sql("select distinct substr(password_hash,5,2) from app_user"))
a,other,guest= (login(n,pw[n]) for n in (1,2,4))
devices=[login(3,pw[3]) for i in range(2)]
for actor,status in [(None,401),(guest,403),(other,403)]:
    for op in ["lookup","issue","revoke"]:
        call(adm+op,dict(email=email(3)),actor,(status,))
for actor,flag in [(a,True),(guest,False),(other,False)]:
    assert call(adm+"access",{},actor)[1]["enabled"]==flag
call(adm+'lookup',dict(email='invalid'),a,(400,))
assert call(adm+'lookup',dict(email=email(100)),a)[1]=={'found':False}
sql('update app_user set status=2 where id=5')
for n in (1,2,5):
    d=lookup(a,n)
    assert not d['eligible'] and 'proof' not in d
sql('update app_user set status=1 where id=5')
body=prepare(a,3,pw[1])
for patch,status in [(dict(verified=False),400),(dict(target_id='4'),409),(dict(reason=''),400),(dict(method=''),400),(dict(admin_password=''),400)]:
    call(adm+'issue',{**body,**patch},a,(status,))
sql("update app_user set email='switched@example.org' where id=3")
call(adm+'issue',body,a,(409,))
sql("update app_user set email='fixture3@example.org',strategy_count=9,backtest_count=4,bio='untouched' where id=3")
assert sql("select count(*) from auth_reset_link")=='0'
print('identity, exact email, roles, target drift, mandatory fields PASS')
tok,issue_id=issue(a,3,pw[1])
assert 'link' not in str(lookup(a,3))
login(3,pw[3])
for session in devices:call('users/3',auth=session)
bad=prepare(a,3,marker())
call(adm+'issue',bad,a,(403,))
call(adm+'issue',{**bad,'admin_password':pw[1]},a,(429,))
for _ in range(2):call(pub+'inspect',dict(token=tok))
call(pub+'inspect',dict(token=tok),guest,(409,))
assert call(pub+'inspect',dict(token=tok[:-2]+'!!'),want=(410,))[1]['reason']=='LINK_INVALID'
print('issuance leaves login unchanged; latest hides secret; reauth rejection preserves link; preview and account mismatch PASS')
complete(tok,pw[3],(422,))
for n in [7,73]:complete(tok,'z'*n,(422,))
winners=[marker(),marker()]
with ThreadPoolExecutor(2) as pool:results=list(pool.map(lambda p:complete(tok,p,(200,410))[0],winners))
assert sorted(results)==[200,410]
winner=winners[results.index(200)]
lost=winners[results.index(410)]
for old in [lost,pw[3]]:
    s,d=call("users/login",dict(email=email(3),password=old),want=(400,401,403,500))
    assert not d.get("access_token")
    print('invalid password HTTP',s)
fresh=login(3,winner)
for session in devices:
    call('users/3',auth=session,want=(401,))
    s,d=call("users/token/refresh",dict(refresh_token=session['refresh_token']),want=(400,401,403,500))
    assert not d.get("access_token")
    print('invalid refresh HTTP',s)
for session in [fresh,guest]:
    call("users/token/refresh",dict(refresh_token=session['refresh_token']))
    call("users/"+str(session['user_id']),auth=session)
assert sql("select session_version,strategy_count,backtest_count,bio from app_user where id=3")=="1|9|4|untouched"
assert call(adm+'revoke',dict(target_id="3",issue_id=issue_id),a,(409,))[1]['reason']=='ALREADY_USED'
print('one winner confirmed by login; old access+refresh denied both devices; bystander, profile, counters PASS')
check_logs()
print('PASS')
