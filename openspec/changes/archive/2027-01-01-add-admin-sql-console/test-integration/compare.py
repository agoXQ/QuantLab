"""Verify an isolated, previously deployed baseline and the SQL changes. Read-only."""
import hashlib
import subprocess
import sys

key, tip = sys.argv[1:]
fe = key == 'web'
assert key in ('base', 'server', 'web')
old, dev, mon, sql = (["0db737b347b1c0406b416780186a6b2e79389b20","0db737b347b1c0406b416780186a6b2e79389b20","ba9bc15c476dbfdb407444ce79a18b2550cd921e","c1922bc8d987130f995939c1caa9bfd0b813d6d3"]
                      if fe else ["62e483567c827f692e1efad228fa04eff9852fad","498467d7edb52282bb6ed084ab928792ad576554","e8a86eac36299a2edfae212b4d3c5996d24bb75a","e0f573f997140cdf8bcd7644b3424e1f97f9d486"])

def git(*args):
    return subprocess.check_output(['git','--no-replace-objects', *args])

def tree(revision):
    result = {}
    for line in git('ls-tree', '-r', '-z', revision).split(b'\0'):
        if line:
            value, name = line.split(b'\t', 1)
            result[name.decode()] = value
    return result

def diff(a,b):
    return {f for f in set(a)|set(b) if a.get(f)!=b.get(f)}

before, latest, db, console, actual = (tree(x) for x in (old,dev,mon,sql,tip))
dm, ds, dd = (diff(before,x) for x in (db,console,latest))
assert not (dd & (dm | ds))
assert len(dm) == (5 if fe else 31) and len(ds)==(18 if fe else 73)
assert dm & ds == ({'scripts/ops.browser.mjs'} if fe else set())
print('expected',key,tip,'dev files changed', len(dd), 'monitor files', len(dm), 'sql files', len(ds))
expected = latest.copy()
for target, paths in [(db,dm)] + ([] if key=='base' else [(console,ds)]):
    for f in paths:
        if f in target:
            expected[f]=target[f]
        else:
            expected.pop(f,None)
if fe:
    path='scripts/ops.browser.mjs'
    original=git('show',old+':'+path)
    edits=[]
    from difflib import SequenceMatcher
    a=original.splitlines(True)
    for rev in (mon,sql):
        b=git('show',rev+':'+path).splitlines(True)
        for op,i,j,k,l in SequenceMatcher(None,a,b,autojunk=False).get_opcodes():
            if op!='equal':
                edits.append((i,j,b[k:l]))
    last=len(a)+1
    for i,j,lines in sorted(edits,reverse=True):
        assert j<last
        a[i:j]=lines
        last=i
    merged=b''.join(a)
    object_id=hashlib.sha1(b'blob '+str(len(merged)).encode()+b'\0'+merged).hexdigest().encode()
    expected[path]=db[path].rsplit(b' ',1)[0]+b' '+object_id
    print('non-overlapping ops test edits',[(i,j) for i,j,_ in edits])
wrong=diff(expected,actual)
print('mismatched objects',len(wrong), 'examples',sorted(wrong)[:6])
assert not wrong, 'the candidate must preserve the entire reviewed tree including object modes'
git('merge-base','--is-ancestor',dev,tip)
print('PASS',len(actual),'paths',git('rev-parse',tip+'^{tree}').decode().strip())

