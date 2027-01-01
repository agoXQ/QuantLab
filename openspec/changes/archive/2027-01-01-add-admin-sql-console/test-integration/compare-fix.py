"""In the dedicated backend tree, compare the final tree to the verified integration."""
import hashlib,subprocess
prev='15dff84b72618de8f84f25f7399dbd1510164832'
last='4dda0fbfeddbdec5a9649ad304122d48c5b3387a'
def git(*args):
    return subprocess.check_output(['git','--no-replace-objects',*args])
def tree(commit):
    return {r.split(b'\t',1)[1].decode():r.split(b'\t',1)[0] for r in git("ls-tree","-rz",commit).split(b'\0') if r}
old,new=tree(prev),tree(last)
assert git("rev-parse", last+"^").decode().strip()==prev
assert git("rev-parse", last+"^{tree}").decode().strip()=='2ce04abc7484c2e14cb6ec999176fba15107f411'
d={p for p in old.keys()|new.keys() if old.get(p)!=new.get(p)}
assert d=={'app/sqlconsole/internal/console/'+p+'.go' for p in ('pressure_test','rollback_test','target')}
assert len(new)==len(old)+1 and len(old)==5339
for name in sorted(d):
    assert new[name].startswith(b'100644 blob ')
    print(name, hashlib.sha256(git('show',last+':'+name)).hexdigest())
print('PASS',len(new)-len(d),'unchanged,',len(d),'reviewed,',len(new),'total')

