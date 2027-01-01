"""Independent HTTPS supplement, mixed real logins, resets and read queries."""
from tls_api import *
import math
assert sql('select count(*) from app_user')=='0'
pw={n:marker() for n in range(1,27)}
for n,password in pw.items():register(n,password)
a=login(1,pw[1])
bystander=login(2,pw[2])
assert sql('select count(*) from app_user where substr(password_hash,5,2)=\'10\'')=='26'
def observe(n):
    old=login(n,pw[n])
    p=prepare(a,n,pw[1])
    start=time.perf_counter()
    _,issued=call(adm+"issue",p,a)
    middle=time.perf_counter()
    tok=issued["link"].split("=")[1]
    secrets_used.append(tok)
    new=marker()
    complete(tok,new)
    end=time.perf_counter()
    call('users/'+str(n),auth=old,want=(401,))
    call('users/token/refresh',dict(refresh_token=old['refresh_token']),want=(401,))
    login(n,new)
    return round((middle-start)*1000,2),round((end-middle)*1000,2)
def control():
    call('users/2',auth=bystander)
    call('users/2')
    call('users/token/refresh',dict(refresh_token=bystander['refresh_token']))
def percentiles(v):
    return [sorted(v)[math.ceil(len(v)*n)-1] for n in [.5,.95]]
measurements=[]
with ThreadPoolExecutor(4) as pool:
    for i in range(8):
        start=time.monotonic()
        workers=[pool.submit(observe,n) for n in range(3+3*i,6+3*i)]
        control()
        samples=[w.result() for w in workers]
        measurements.extend(samples)
        print(time.strftime("%H:%M:%S"), "batch",i+1, "issue_complete_ms",samples,flush=True)
        if i<7:time.sleep(max(0,41+start-time.monotonic()))
print("24 resets at bcrypt=10, 8 batches of 3. Old access and refresh admitted 0, new login OK, 24 control requests OK")
print("issue p50/p95 ms",percentiles([v[0] for v in measurements]))
print("complete p50/p95 ms",percentiles([v[1] for v in measurements]))
check_logs()
print("PASS")
