"""Check the actual production image identity convention using accepted package metadata."""
from pathlib import Path
import sys, runpy, json
h=Path(__file__).resolve().parent
p=Path(sys.argv[2])
meta=json.loads((p/'release/delivery.json').read_text())
assert meta['image']['manifest']==(p/'logs/fix-be-build-runnable.id').read_text().strip()
assert meta['image']['config']!=meta['image']['manifest']
im=meta['image']
tag=im['tag']
obs=dict(Id=im['manifest'],Descriptor=dict(digest=im['manifest'],annotations={'config.digest':im['config']}),
         Os='linux',Architecture='amd64',RootFS=dict(Layers=['sha256:d8727c06f238fead5a8cece73c27b1e47a84376661a57ef28173ce6898088887']),
         Config=dict(Entrypoint=['/sqlconsole'],User='10003:10010'))
m=runpy.run_path(str(h/sys.argv[1]))
if 'validate_image' not in m:
    assert obs['Id']==im['config'], "03 guard: expected config digest instead of Docker image ID"
fn=m['validate_image']
fn.__globals__['info']=meta
assert fn(obs)==im['manifest']
for k,v in [('Id',im['config']),('Architecture','arm64'),('Os','windows'),('Config',dict(Entrypoint=['/sqlconsole'],User='0')),
            ('Descriptor',dict(digest=im['manifest'],annotations={'config.digest':im['manifest']})),
            ('Descriptor',dict(digest=im['config'],annotations={'config.digest':im['config']})),
            ('RootFS',dict(Layers=['unexpected']))]:
    try:fn(dict(obs,**{k:v}))
    except m['B'].Refused:continue
    raise AssertionError('accepted bad '+k)
print('PASS manifest, config, architecture, os, user, entrypoint, layer identity and 7 negative tests')
