"""Tabulate every observed service request. Read-only access to completed evidence."""
import collections
import csv
import hashlib
import json
from pathlib import Path
import sys
import replay_read_bench as reader
import replay_bench
from replay_profile import measure

root = Path(__file__).resolve().parent
plan = json.loads((root / 'plan.json').read_text())
assert hashlib.sha256((root/'trial4-source.json').read_bytes()).hexdigest() == plan['candidate']
assert hashlib.sha256((root/'plan.json').read_bytes()).hexdigest() == 'd3d32986a9a1b7fdc5803494919df474b985370487ca301a0f822c99d6a2a1d9'
for path, sha in plan['inputs'].items():
    assert hashlib.sha256((root/path).read_bytes()).hexdigest() == sha

def records(path):
    with (root/path).open() as file:
        yield from map(json.loads, file)

def save(name,rows):
    with (root/name).open('w', newline='') as file:
        writer = csv.DictWriter(file, fieldnames=rows[0].keys())
        writer.writeheader()
        writer.writerows(rows)

def observation(r):
    fields = """layout workload state version pair order elapsed_ns rss_bytes allocated_bytes gc_cycles
        db_cpu_ns db_preparation_cpu_ns db_execution_cpu_ns db_elapsed_ns db_mean_cores db_p95_cores
        db_high_cores db_throttle_ns db_peak_bytes db_anon_peak db_file_peak db_shmem_peak db_anon_shmem_peak
        db_kernel_peak db_swap_peak temp_peak_bytes temp_files temp_written_bytes app_sampled_rss_bytes
        app_anonymous_peak app_anonymous_blocks_peak db_samples db_gap_s db_meter_vs_app sampling_complete""".split()
    item = {k:r.get(k) for k in fields}
    counters = """source_scans source_sql source_rows source_field_bytes source_canonical_bytes
        source_plan_queries source_jit_suspended source_jit_restored source_raw_reserved
        source_raw_released batch_calls ordinary_rows ordinary_capacity ordinary_unused ordinary_window_peak
        ordinary_filled ordinary_projected ordinary_unsorted stage_file_peak_bytes stage_file_live_bytes
        spool_bytes raw_retained compressions blocks
        windows decoded used carry_hits window_exact window_shares window_detached decode_materialized_rows
        decode_segment_windows decode_allocations decode_moved_rows decode_buffered_rows decode_reserved_peak""".split()
    item.update({k:r.get('counters',{}).get(k) for k in counters})
    item.update(r["db_events"])
    return item

def dual(name):
    rows = list(records(name+'/groups.jsonl'))
    assert len(rows)==8
    out=[]
    for g in rows:
        assert g["sampling_complete"] and len(g['workers']) == 2
        assert all(g[k] == v for k,v in measure(g["read_profile"],g).items())
        for r in g['workers']:
            w = r['workload']
            for field in ('ordered_trace_digest','ordered_signal_digest'):
                assert r[field]==plan['workloads'][w][field]
            assert r['input_digest']==plan['workloads'][w]['actual_input_digest']
            assert r['binary_sha256']==plan['files'][g['version']]
            assert r['ok'] and r['submitted']==r['reports']==1 and not r['duplicate_charges']
            if g['version']=='candidate':
                reader.validate_read(r)
        out.append(dict(**observation(g),start_delay_ns=g['start_delay_ns'],
                        first_ns=g['workers'][0]['elapsed_ns'],second_ns=g['workers'][1]['elapsed_ns']))
    save(name+'/rounds.csv',out)

def increment(name):
    prefix = name + '/'
    raw = list(records(prefix+'raw.jsonl'))
    pairs = list(records(prefix+'pairs.jsonl'))
    assert all(s["binary_sha256"]==plan["files"][s["version"]] for s in raw)
    assert all(s["observer_digest"]==plan["inputs"]["run.py"] for s in raw)
    seen={r["db_tag"]:r for r in raw}
    assert len(seen)==len(raw)
    for x in pairs:
        for r in [x]+([x["warmup"]] if "warmup" in x else []):
            original = seen.pop(r["db_tag"])
            assert {k:v for k,v in r.items() if k not in ("warmup","warmup_ns","elapsed_with_warmup_ns")}==original
    assert not seen
    save(prefix+'rounds.csv',[observation(s) for s in raw])
    grouped=collections.defaultdict(list)
    for r in pairs:
        grouped['/'.join(r[k] for k in ('layout','workload','state'))].append(r)
    for key,rows in grouped.items():
        if len(rows)!=10:
            print(key,'in progress',len(rows))
            continue
        cfg=plan['workloads'][rows[0]['workload']]
        refs={}
        for s in rows+[r['warmup'] for r in rows if 'warmup' in r]:
            replay_bench.validate_sample(s)
            reader._evidence(s,cfg,plan,refs)
            if s['version']=='candidate' and s['workload']!='ordinary':
                c=s['counters']
                assert c['source_jit_suspended']==c['source_jit_restored']==1 and c['source_plan_queries']==2
                assert c["source_sql"]==55
        stats={v:reader.summarize([s for s in rows if s['version']==v]) for v in ('base','candidate')}
        result=reader._compare(stats,rows[0]['workload'])
        print(key,*(round(result['ratios'][k],3) for k in ('elapsed_ns','rss_bytes','db_cpu_ns','db_anon_shmem_peak')),result['warnings'],result['violations'])
    if len(pairs)==120:
        assert len(raw)==132
        report=reader.report(pairs,plan)
        assert report==json.loads((root/prefix/'verdict.json').read_text())
        print('diagnostic status', report['status'])
        compact=[]
        for name,g in report["groups"].items():
            for v in ('base','candidate'):
                fields="""elapsed_ns max_elapsed_ns rss_bytes db_anon_shmem_peak db_file_peak db_peak_bytes
                    db_cpu_ns db_preparation_cpu_ns db_execution_cpu_ns db_mean_cores db_p95_cores
                    db_throttle_count temp_peak_bytes temp_written_bytes temp_files
                    app_anonymous_peak app_written_bytes gc_cycles""".split()
                compact.append(dict(group=name,version=v,**{k:g[v][k] for k in fields},
                    **g[v]['db_events'],warnings=' / '.join(g['warnings']),violations=' / '.join(g['violations'])))
        if compact:
            save(prefix+'groups.csv',compact)

if __name__=='__main__':
    increment(sys.argv[1])
    if len(sys.argv)>2:
        dual(sys.argv[2])

