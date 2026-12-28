"""Freeze the selected source and original D22 input/worker hashes before measuring."""
import json
import os
from pathlib import Path
from paired import here, tmp, sha, p3, v3, js, save

plan=js(here/'final/plan.json')
selection=js(here/'final/report.json')
assert selection['status'] in ('diagnostic','inconclusive','failed')
trial=tmp/plan['builds']['candidate']
base=Path(os.environ['SOURCE'])/'base'
work=Path(os.environ['READ_WORK'])
assert not plan['disabled']['candidate'] and work==tmp/'d22'
assert sha(v3/'plan3.json')=='dfd0736c8b951bc12d64c3b12dbbd3a5c8c8153b2a2f8c3f3570bdba3a182cd1'
assert sha(base/'worker.test')==p3['files']['base']
assert sha(trial/'worker.test')==plan['files']['plain']['candidate']
assert sha(trial/'source.json')==plan['candidate']==(trial/'source.sha').read_text().strip()
assert all(sha(Path(os.environ['ROOT'])/s)==h for s,h in js(trial/'source.json').items())
assert all(sha(here/k)==h for k,h in p3['inputs'].items())
work.mkdir()
(work/'base').symlink_to(base,target_is_directory=True)
(work/'candidate').symlink_to(trial,target_is_directory=True)
p3['candidate']=plan['candidate']
p3['files']['candidate']=sha(trial/'worker.test')
p3['window_v4']={'segments':plan['segments']}
path=here/'plan.json'
save(path,p3)
digest=sha(path)
audit=(v3/'audit.py').read_text().replace('plan3.json','plan.json').replace('source3.json',trial.name+'-source.json')
audit=audit.replace(sha(v3/'plan3.json'),digest)
audit=audit.replace('spool_bytes raw_retained compressions blocks','''spool_bytes raw_retained compressions blocks
        windows decoded used carry_hits window_exact window_shares window_detached decode_materialized_rows
        decode_segment_windows decode_allocations decode_moved_rows decode_buffered_rows decode_reserved_peak''')
with (here/'audit.py').open('x') as dst:dst.write(audit)
print(digest)
