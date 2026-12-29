#!/usr/bin/env python3
"""Offline static verification. Read archives in memory and never run shipped code."""
import argparse
import collections
import hashlib
import io
import json
import os
from pathlib import Path, PurePosixPath
import posixpath
import re
import stat
import struct
import subprocess
import tarfile
import zipfile
from html.parser import HTMLParser

here = Path(__file__).resolve().parent
arg = argparse.ArgumentParser()
arg.add_argument('--spec', type=Path, default=Path('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/redesign-stock-quote'))
arg.add_argument('--prior', type=Path, default=Path('/Users/agoxq/Documents/Project/QuantLab/openspec/changes/archive/2026-12-29-unify-market-dashboard-dates/release-evidence/training-base/merged.sha256'))
arg.add_argument('--write', action='store_true', help='write evidence only alongside this script')
args = arg.parse_args()
spec = args.spec
isolation = json.loads((spec/'isolation.json').read_text())
reviews = (spec/'review.md').read_text()
expected = {
  'QuantLab': (8,'41287977803a758fad1d9b28837e0d93ef4be2c6','66bc3231418785e43e1495d3adf54478065d40da',
               'dist/quote-services-linux-amd64.tar.gz','32b53c75f6ac8304db896ae10eab1c9e278db82c8f8ab29b40f113087502f874'),
  'QuantLab-FE': (12,'bef2999a20b5646ee35e5cf50785052e6db23e89','7b7834dd858975b0d6253d895f46e0b3a86d1e87',
                  'quote-web.tar.gz','2c322d9e0321da2c683f33098ef7163abe2ecfe836977aadacbdbe1ae7ad90d9')
}
results = {'scope':'offline static generation 4 validation, no live site or deployment', 'packages':{}}

def require(condition, what):
    if not condition:
        raise ValueError(what)

def sha(b):
    return hashlib.sha256(b).hexdigest()

def hash_stream(stream):
    d = hashlib.sha256()
    while True:
        chunk = stream.read(1 << 20)
        if not chunk:
            break
        d.update(chunk)
    return d.hexdigest()

def hash_file(path):
    with path.open('rb') as file:
        return hash_stream(file)

def normal(name):
    path = PurePosixPath(name)
    require(name and not path.is_absolute() and '..' not in path.parts and '\\' not in name and
            not any(ord(c)<32 for c in name), 'invalid package path')
    return str(path)

def manifest(mapping):
    return ''.join(f'{mapping[name]}  {name}\n' for name in sorted(mapping,key=str.encode)).encode()

def read_manifest(path):
    data = path.read_bytes()
    entries = {}
    for line in data.decode().splitlines():
        digest,name = line.split('  ', 1)
        require(re.fullmatch('[0-9a-f]{64}',digest) and name==normal(name) and name not in entries, 'malformed manifest')
        entries[name] = digest
    require(manifest(entries)==data, 'noncanonical manifest')
    return entries

def verify_package(repo):
    run,commit,tree,rel,expected_hash = expected[repo]
    binding = isolation['repos'][repo]
    test,build = binding['exports'][-2:]
    require(binding['history'][-1]['generation']==4, 'wrong workspace generation')
    for item,number in [(test,run-1),(build,run)]:
        require(item['commit']==commit and item['tree']==tree and item['run']==number and item['generation']==4,'unexpected candidate')
        require(f"reviewed {repo} 4 {commit} {item['digest']} " in reviews, 'missing source review')
    require(test['digest']==build['digest'] and test['path']!=build['path'], 'test/build mismatch')
    folder = Path(build['path'])
    archive = folder/rel
    dist = folder/'dist'
    require(not archive.is_symlink() and archive.is_file() and not dist.is_symlink() and dist.is_dir(), 'invalid package location')
    require(hash_file(archive)==expected_hash, 'unexpected artifact digest')
    files = {}
    modes = {}
    seen = set()
    with tarfile.open(archive,'r:gz') as tar:
        for part in tar:
            name = normal(part.name)
            require(name not in seen, 'duplicate member '+name)
            seen.add(name)
            require(not (part.mode & 0o7002),'unsafe file permissions '+name)
            if part.isdir():
                continue
            require(part.type in (tarfile.REGTYPE,tarfile.AREGTYPE) and name!='.' and part.size>0, 'unexpected member type/size '+name)
            require(bool(part.mode & 0o111) == (repo=='QuantLab'), 'unexpected executable mode '+name)
            source = dist/name
            require(source.is_file() and source.stat().st_size==part.size, 'archive/member size mismatch '+name)
            with tar.extractfile(part) as member:
                files[name] = hash_stream(member)
            modes[name] = oct(part.mode)
    exported = {}
    for source in dist.rglob('*'):
        require(not source.is_symlink(), 'symbolic link '+source.name)
        if source == archive or source.is_dir():
            continue
        require(source.is_file(), 'irregular export file')
        name = source.relative_to(dist).as_posix()
        require(oct(stat.S_IMODE(source.stat().st_mode))==modes.get(name), 'unexpected permissions '+name)
        exported[name] = hash_file(source)
    require(exported==files, 'archive not identical to exported files')
    entry = {'commit':commit,'tree':tree,'generation':4,'test_run':test['run'],'build_run':run,
             'path':rel,'bytes':archive.stat().st_size,'sha256':expected_hash,'file_count':len(files),
             'all_files_match_dist':True,'regular_files_only':True,'modes':sorted(set(modes.values()))}
    results['packages'][repo] = entry
    return dist,files

back, services = verify_package('QuantLab')
require(set(services)=={'market','gateway'}, 'unexpected backend contents')
results['services'] = {}
for name in sorted(services):
    binary = back/name
    with binary.open('rb') as fh:
        header = fh.read(64)
    require(header[:7]==b'\x7fELF\x02\x01\x01' and struct.unpack_from('<HHI',header,16)==(2,62,1), 'not ELF64 little-endian x86-64 executable')
    description = subprocess.check_output(['file','-b',str(binary)], text=True).strip()
    require('statically linked' in description and 'x86-64' in description,'unexpected ELF linkage')
    info = subprocess.check_output(['go','version','-m',str(binary)], text=True,
        env={**os.environ,'GOTOOLCHAIN':'local','GOPROXY':'off','GOSUMDB':'off','GOWORK':'off'})
    for marker in ('GOOS=linux','GOARCH=amd64','CGO_ENABLED=0','github.com/agoXQ/QuantLab/app/'+name):
        require(marker+'\n' in info,'missing metadata '+marker)
    results['services'][name] = {'sha256':services[name],'file':description,'bytes':binary.stat().st_size,
                                 'go':info.splitlines()[0].split()[-1], 'target':'linux/amd64','cgo':False}
web,files = verify_package('QuantLab-FE')
old = read_manifest(args.prior)
priorDigest = sha(manifest(old))
require(len(old)==1257 and priorDigest=='c655814c37c1289c4b25e4ab65c58fad512741d7ce84e21f4ff9a6f7e7a56a57','unrecognized prior site')
changed = sorted(p for p in old.keys() & files.keys() if old[p]!=files[p])
require(changed==['index.html'], 'same-name conflicts '+str(changed))
merged = dict(files)
for name,digest in old.items():
    if name.startswith('assets/'):
        merged.setdefault(name,digest)
require(all(merged.get(p)==h for p,h in old.items() if p!='index.html'), 'old static resources lost')
results['compatibility'] = {'previous':priorDigest, 'old_files':len(old), 'previous_assets':sum(p.startswith('assets/') for p in old),
                            'retained_assets':len(merged)-len(files),'changed_in_place':changed,'asset_collisions':0,
                            'new_paths':len(files.keys()-old.keys()),'old_index':old['index.html'],'new_index':files['index.html']}

class References(HTMLParser):
    def __init__(self):
        super().__init__()
        self.refs=[]
        self.scripts=[]
    def handle_starttag(self,tag,attrs):
        attrs = dict(attrs)
        for key in ('src','href'):
            if key not in attrs:
                continue
            ref=attrs[key]
            require(ref.startswith('/') and not ref.startswith('//') and ref[1:] in files,'bad HTML reference')
            self.refs.append(ref[1:])
            if tag=='script':
                require(attrs.get('type')=='module','HTML script is not a module')
                self.scripts.append(ref[1:])

html=References()
html.feed((web/'index.html').read_text())
require(len(html.refs)>=5 and html.scripts and any(x.endswith('.css') for x in html.refs), 'missing HTML resources')
require((web/'QuantLab_logo.jpg').read_bytes().startswith(b'\xff\xd8\xff'),'bad logo')
for svg in ('icons.svg','favicon.svg'):
    require('<svg' in (web/svg).read_text(),'invalid SVG')
scripts = sorted(p for p in files if p.startswith('assets/') and p.endswith('.js'))
css = sorted(p for p in files if p.startswith('assets/') and p.endswith('.css'))
require(len(css)+len(scripts)==sum(p.startswith('assets/') for p in files),'unexpected asset type')
# Parse JavaScript as source text modules. No linking, evaluation or network request.
parser = """
const fs = require('node:fs'), vm = require('node:vm');
const sources=JSON.parse(fs.readFileSync(0,'utf8'));
const imports = {};
for(const [id,path] of Object.entries(sources)){
  const m=new vm.SourceTextModule(fs.readFileSync(path,'utf8'),{identifier:id});
  imports[id]=m.moduleRequests?.map(v=>v.specifier) ?? m.dependencySpecifiers;
}
process.stdout.write(JSON.stringify(imports));
"""
module_imports=json.loads(subprocess.check_output(['node','--no-warnings','--experimental-vm-modules','-e',parser],
    input=json.dumps({name:str(web/name) for name in scripts}), text=True, env={**os.environ,'NODE_OPTIONS':''}))
dependency_graph={}
refs=set(html.refs)
for name in scripts+css:
    text=(web/name).read_text()
    targets = set(module_imports.get(name,[]))
    targets.update(re.findall(r"""["']((?:\./|/?assets/)[\w.-]+\.(?:js|css))["']""",text))
    if name.endswith('.css'):
        targets.update(ref for ref in re.findall(r"""url\(["']?([^"'()]+)["']?\)""",text) if not ref.startswith('data:'))
    dependency_graph[name]=set()
    for ref in targets:
        target=ref.lstrip('/') if ref.startswith(('/','assets/')) else posixpath.normpath(posixpath.join(posixpath.dirname(name),ref))
        require(target in files,'unresolved import '+name+' -> '+target)
        refs.add(target)
        dependency_graph[name].add(target)
    require(not re.search(r'https?://(?:localhost|127\.0\.0\.1)(?::\d+)?/api|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|AKIA[A-Z0-9]{16}',text),'development API or private-key marker')
reachable = set(html.refs)
queue = list(html.refs)
while queue:
    for dep in dependency_graph.get(queue.pop(), ()):
        if dep not in reachable:
            reachable.add(dep)
            queue.append(dep)
missing=sorted(set(scripts+css)-reachable)
require(not missing,'unreferenced chunks '+str(missing))
def chunk(prefix):
    paths=[p for p in scripts if p.startswith('assets/'+prefix+'-')]
    require(len(paths)==1,'expected single module '+prefix)
    return paths[0], (web/paths[0]).read_text()
center,center_text=chunk('MarketCenter')
breadth,breadth_text=chunk('BreadthTrend')
board,board_text=chunk('StockBoard')
dashboard,dashboard_text=chunk('marketDashboard')
require(breadth in dependency_graph[center] and '市场宽度' in center_text and 'MA' in breadth_text,'market breadth module missing')
require('资金排行' in center_text and 'funds/rankings' in dashboard_text,'fund ranking entry missing')
require(all(k in board_text for k in ('五日分时','主图参数','anchor_code')),'stock workspace entry missing')
require(all(k in dashboard_text for k in ('/markets/','/series','/intraday','/intraday-sessions')),'market routes missing')
require(any('baseURL:"/api/v1"' in (web/p).read_text() for p in scripts),'same-origin API path missing')
results['web']={'html_resources':html.refs,'javascript_modules_parsed':len(scripts),'stylesheets':len(css),
                'resolved_edges':sum(len(v) for v in dependency_graph.values()),'unreferenced_chunks':missing,
                'market_center':center,'breadth':breadth,'quote_board':board,'dashboard_api':dashboard,
                'same_origin_base':'/api/v1','dev_api_and_private_key_marker_matches':0}
releases=json.loads((web/'skills/releases.json').read_text())
require(releases['current'] in releases['versions'],'missing current bundled release')
zips=0
for version in releases['versions']:
    folder=web/'skills'/normal(version)
    listing=read_manifest(folder/'SHA256SUMS')
    for path,digest in listing.items():
        require(files[(folder/path).relative_to(web).as_posix()]==digest,'bundled asset digest mismatch')
        if path.endswith('.zip'):
            with zipfile.ZipFile(folder/path) as z:
                require(z.testzip() is None,'bad ZIP')
                for i in z.infolist():
                    normal(i.filename)
                    require(not stat.S_ISLNK(i.external_attr>>16),'ZIP symlink')
            zips+=1
    for item in json.loads((folder/'manifest.json').read_text())['packages']:
        require(listing[item['file']]==item['sha256'],'bundled release manifest mismatch')
require(zips==sum(p.endswith('.zip') for p in files),'ZIP count mismatch')
results['web']['bundled_zip_files_verified']=zips
results['web']['types']=dict(collections.Counter(Path(p).suffix or 'SHA256SUMS' for p in files))
results['manifests']={}
outputs={}
for label,entries in [('services',services),('web',files),('merged',merged)]:
    payload=manifest(entries)
    results['manifests'][label]={'files':len(entries),'sha256':sha(payload)}
    outputs[label+'.sha256']=payload
results['status']='pass'
outputs['results.json']=(json.dumps(results,indent=2,sort_keys=True,ensure_ascii=False)+'\n').encode()
for name,payload in outputs.items():
    if args.write:
        (here/name).write_bytes(payload)
    else:
        require((here/name).read_bytes()==payload,'evidence mismatch '+name)
print(outputs['results.json'].decode(),end='')
