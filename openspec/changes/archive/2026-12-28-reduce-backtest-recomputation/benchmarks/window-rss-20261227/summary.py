"""Offline checks for the application-only diagnostic, never an acceptance verdict."""
from pathlib import Path
import csv,json,re,statistics
from marks import load as points,M
root=Path(__file__).resolve().parent
old=root.parent/'read-v3-20261227'
prior=next(r for r in map(json.loads,open(old/'groups1/pairs.jsonl')) if r['db_tag']=='rv3_groups1_39_2')
plan=json.loads((old/'plan3.json').read_text())
def write(name,rows):
    with (root/name).open('w') as f:
        writer=csv.DictWriter(f,fieldnames=rows[0].keys())
        writer.writeheader()
        writer.writerows(rows)
def summarize(d):
    row=json.loads((d/'record.json').read_text())
    c=row['counters']
    assert row['tag']==d.name and row['reports']==1 and row['submitted']==1 and row['ok'] and not row['duplicate_charges']
    for k in ('output_digest','ordered_signal_digest','ordered_trace_digest','resource_digest'):
        assert row[k]==prior[k],k
    assert row['input_digest']==prior['actual_input_digest']
    for k in ('windows','index_rows','history_rows','decoded','used','decodes','source_rows','blocks','cache_live_bytes','raw_retained','compressions','carry_hits'):
        assert c[k]==prior['counters'][k],k
    if row['mode']!='base':
        assert c['source_sql']==55 and c['source_completed']==1 and c['stage_file_live_bytes']==0
    if row['mode'] in ('base','candidate'):
        assert row['binary_sha256']==plan['files'][row['mode']]
    if 'index' in row['mode']:assert c['rss_index_shares']==22*4999
    with (d/'rss.csv').open() as f:
        timeline=[(int(r['ns']),int(r['rss'])) for r in csv.DictReader(f)]
    ev=row['events']
    submit_ns=int(re.search(r'^PRESS submitted 1 (\d+)$',(d/'worker.log').read_text(),re.M)[1])
    assert row['stages']['preparation']<=submit_ns<=row['elapsed_ns']
    assert len(row['trace_slots'])==1
    slot=row['trace_slots'][0]
    for key in ('signal_digest','trace_digest','days','evaluations','raw_signals','decision_signals','orders','trades'):
        assert slot[key]==prior['trace_slots'][0][key],(d,key)
    samples=[(t,n) for t,n in timeline if ev['begin']<=t<=ev['readable']]
    assert len(samples)>100
    gap=max(y[0]-x[0] for x,y in zip(samples,samples[1:]))
    rec=dict(tag=d.name,build=row['mode'],app_max_mib=row['rss_bytes']/M,
            app_sampled_mib=max(x[1] for x in samples)/M,prep_max_mib=max(n for t,n in samples if t<=ev['ready'])/M,
            n_samples=len(samples),max_gap_ms=gap/1e6,allocated_mib=row['allocated_bytes']/M,cycles=row['gc_cycles'],
            total_s=row['elapsed_ns']/1e9,prep_s=row['stages']['preparation']/1e9,after_submit_s=(row['elapsed_ns']-submit_ns)/1e9,
            load_s=row['stages']['load']/1e9,evaluation_s=row['stages']['evaluate']/1e9,
            shares=c.get('rss_index_shares',0),peak_live=None,peak_goal=None,peak_heap_end=None,max_gc_pause_ms=None)
    if d.name.startswith('trace'):
        matches=re.findall(r'gc \d+ @[^ ]+ \d+%: ([0-9.]+)\+[0-9.]+\+([0-9.]+) ms clock, .*? (\d+)->(\d+)->(\d+) MB, (\d+) MB goal',(d/'gc.log').read_text())
        assert len(matches)>=row['gc_cycles'],d.name
        rec.update(peak_live=max(int(m[4]) for m in matches),peak_goal=max(int(m[5]) for m in matches),
                peak_heap_end=max(int(m[3]) for m in matches),max_gc_pause_ms=max(float(m[0])+float(m[1]) for m in matches))
    return rec
def main():
    records={d.name:summarize(d) for d in sorted(root.iterdir()) if (d/'record.json').is_file()}
    assert len(records)==25,len(records)
    write('measurements.csv',list(records.values()))
    data=[records[f'tracep{i}{v}'] for i in range(1,6) for v in 'ab']
    for r in data:
        print(r['tag'],*(round(r[k],2) for k in ['app_max_mib','allocated_mib','cycles','peak_live','peak_goal','peak_heap_end','after_submit_s','total_s']))
    # Preserve AB/BA full runs and check sequence by wall timestamps.
    for i in range(1,6):
        a,b=[json.load(open(root/f'tracep{i}{v}'/'record.json'))['events'] for v in ('ab' if i%2 else 'ba')]
        assert a['readable']<b['begin']
    rows=[]
    for field in ['app_max_mib','allocated_mib','cycles','peak_live','peak_goal','peak_heap_end','max_gc_pause_ms','load_s','evaluation_s','after_submit_s','total_s']:
        for function in (statistics.median,max):
            a,b=[function(r[field] for r in data if r['tag'].endswith(v)) for v in 'ab']
            rows.append(dict(field=field,measure=function.__name__,current=a,experiment=b,ratio=b/a))
            print(field,function.__name__,round(a,3),round(b,3),round(b/a,4))
    write('comparison.csv',rows)
    rows=[]
    for folder in ['m1','m2','m3','live1','live2','live3']:
        events=points(str(root/folder))
        markers=[r for r in events if r['event']=='mark']
        assert len(markers)==219 and markers[-1]['window']==22
        assert bool(events[-1]['forcedCycles'])==folder.startswith('live')
        selected=[r for r in events if r['event']=='forced']
        if selected:assert len(selected)==21
        for r in selected:
            rows.append(dict(folder=folder,window=r['window'],phase=r['phase'],live_mib=r['live']/M,heap_goal_mib=r['goal']/M,scan_mib=r['scan']/M))
    write('live.csv',rows)
if __name__=='__main__':main()
