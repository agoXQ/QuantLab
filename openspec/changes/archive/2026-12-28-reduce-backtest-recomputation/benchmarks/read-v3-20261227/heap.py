"""Separate gctrace diagnostic. Do not include this sample in paired resource results."""
from pathlib import Path
import re,json,sys
from audit import records,plan,root

rows=list(records(sys.argv[1]+'/raw.jsonl'))
assert len(rows)==2
results={}
for r in rows:
    v = r['version']
    assert r['binary_sha256']==plan['files'][v]
    assert r['ordered_trace_digest']==plan['workloads']['research']['ordered_trace_digest']
    assert r['ordered_signal_digest']==plan['workloads']['research']['ordered_signal_digest']
    points={'prepare':[], 'execute':[]}
    phase=None
    filename=r['db_tag'].rsplit('_',1)[0]
    for line in (root/sys.argv[1]/(filename+'.log')).read_text().splitlines():
        if line.startswith("PRESS begin"):
            phase='prepare'
        elif line.startswith("PRESS ready"):
            phase='execute'
        elif line.startswith("PRESS readable"):
            phase=None
        else:
            m=re.search(r'gc (\d+) @([\d.]+)s .*? (\d+)->(\d+)->(\d+) MB, (\d+) MB goal',line)
            if m and phase:
                points[phase].append(tuple(map(int,m.groups()[2:])))
    results[v] = dict(rss=r['rss_bytes'],stages=r['stages'],gc_cycles=r['gc_cycles'])
    for phase,points in points.items():
        assert points
        results[v][phase]=dict(traces=len(points),live_max=max(a[2] for a in points),
                live_last=points[-1][2],heap_end_max=max(a[1] for a in points),goal_max=max(a[3] for a in points))
    print(v,results[v]['prepare'],results[v]['execute'])
(root/sys.argv[1]/'heap.json').write_text(json.dumps(results,indent=2))
