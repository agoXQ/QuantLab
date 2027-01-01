"""Recover only security codes and names for the eleven missing sessions.
Run in a disposable directory. Do not persist the downloaded workbooks.
"""
import hashlib, io, json, re, subprocess, sys, time, zipfile
import xml.etree.ElementTree as ET
if not __debug__:
    raise RuntimeError('validation must be enabled')

def sz(d, extra=''):
    url = 'https://www.szse.cn/api/report/ShowReport/data?SHOWTYPE=JSON&CATALOGID=1837_xxpl&TABKEY=tab2&txtDate=' + d + extra
    r = subprocess.run(['curl', '-sSL', '--max-time', '16', url], capture_output=True)
    if not r.stdout.startswith(b'['):
        print(r.returncode, r.stdout[:90])
        return []
    return json.loads(r.stdout)

def szfile(d):
    url = 'https://www.szse.cn/api/report/ShowReport?SHOWTYPE=xlsx&CATALOGID=1837_xxpl&TABKEY=tab2&txtDate=' + d
    r = subprocess.run(['curl', '-fsSL', '--max-time', '24', url], capture_output=True)
    print(d, r.returncode, len(r.stdout), r.stdout[:4])
    return r.stdout
out = []
for day in '20200220,20200225,20200316,20200423,20200618,20200708,20200720,20200824,20201120,20210129,20210316'.split(','):
    d = day[:4] + '-' + day[4:6] + '-' + day[6:]
    for attempt in range(3):
        try:
            metadata = sz(d)[0]
            assert metadata['metadata']['subname'] == d and metadata['metadata']['tabkey'] == 'tab2'
            time.sleep(0.55)
            a = szfile(d)
            with zipfile.ZipFile(io.BytesIO(a)) as f:
                root = ET.fromstring(f.read('xl/worksheets/sheet1.xml'))
                rows = [[c.findtext('.//{*}t') for c in row.findall('{*}c')[:2]] for row in root.findall('.//{*}row')]
            assert rows[0] == ['证券代码', '证券简称']
            pairs = rows[1:]
            assert len(pairs) == metadata['metadata']['recordcount'] == len(dict(pairs))
            assert all((re.fullmatch('[0-9]{6}', c) and n for (c, n) in pairs))
            assert pairs[:20] == [[r['zqdm'], r['zqjc'].replace('&nbsp;', ' ')] for r in metadata['data']]
            assert '300750' in dict(pairs)
            out.append(dict(day=d, digest=hashlib.sha256(a).hexdigest(), rows=pairs))
            print(d, len(pairs))
            break
        except Exception as e:
            print(type(e).__name__, str(e)[:32])
            time.sleep(1)
    time.sleep(0.75)
if len(out) != 11:
    raise RuntimeError('incomplete dated reports')
with open(sys.argv[1], 'x') as f:
    json.dump(out, f)
print(len(out))
