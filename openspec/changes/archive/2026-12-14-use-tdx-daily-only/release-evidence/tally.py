import sys,subprocess,json,collections
data=sys.stdin.buffer.read()
def run(exe):
 return [json.loads(line) for line in subprocess.check_output(['setpriv','--reuid=nobody','--regid=nogroup','--clear-groups','--no-new-privs','./'+exe],input=data,timeout=45,stderr=subprocess.DEVNULL).splitlines()]
a,b=run('old'),run('new')
rows=data.splitlines()
assert len(rows)==len(a)==len(b)
c=collections.Counter()
for raw,o,n in zip(rows,a,b):
 k=json.loads(raw)[0]
 assert k in ('version','job','formula')
 c[k,'total']+=1
 c[k,'different']+=int(o!=n)
 for i,(x,y) in enumerate(zip(o,n)):
  if x or y:c[k,i,int(x),int(y)]+=1
print(c)
