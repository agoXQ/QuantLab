"""Recalculate both comparisons. Cross-check observed inputs, raw trials and warmups."""
import csv,json,statistics,sys
from pathlib import Path
from seal import sha,js,candidate
import replay_bench as bench,replay_history as history,replay_read_bench as read
def rows(path):
    with Path(path).open() as f:
        for line in f:yield json.loads(line)
def flatten(records):
    for r in records:
        if r.get('warmup'):yield r['warmup']
        yield {k:v for k,v in r.items() if k not in ('warmup','warmup_ns','elapsed_with_warmup_ns')}
def check(mode,ids,procs):
    plan=js(mode+'.json')
    formal=mode=='formal'
    assert ' '.join([mode,sha(mode+'.json'),history._plan_digest(plan)]) in Path('sealed.log').read_text().splitlines()
    assert plan['history_manifest_digest']==sha('data.json')
    assert plan['exports']==dict(test=js('export11.json'),build=js('export12.json'))
    for w in read.SERVICE:
        expected=plan['workloads'][w]
        assert expected['observer_digest']==sha('observer.json')
        for v,file in [('base','start' if formal else 'previous'),('candidate','current')]:
            assert expected[v]['artifact_manifest_digest']==sha(file+'.json')
            assert expected[v]['binary_sha256']==js(file+'.json')['binary']
            assert js(file+'.json')['commit']==plan[v]
    folder='accepted' if formal else mode
    records=list(rows(folder+'/pairs.jsonl'))
    raw={r['db_tag']:r for r in rows(folder+'/raw.jsonl')}
    flat=list(flatten(records))
    assert len(flat)==len(raw)==66 and {r['db_tag']:r for r in flat}==raw
    assert len(set(r['process'] for r in flat))==36
    fixtures=list(rows('v2/formal-v2.jsonl')) if formal else []
    result=history.report_v4(records+fixtures,plan,formal=formal,candidate=candidate)
    assert json.loads(json.dumps(result))==js(folder+'/verdict.json') and len(result["groups"])==(8 if formal else 6)
    ref=js('fingerprints.json')
    for r in flat:
        assert all(r[k]==value for k,value in ref[r['workload']].items())
        assert r['actual_version']=='tdx-none-64e4a632' and r['effective_count']==5166 and not r.get('excluded_count')
        assert r['sampling_complete'] and not r['db_swap_peak'] and not r['oom']
        assert r['worker_version']==('base' if formal and r['version']=='base' else 'candidate')
        assert all(r[f"slot_{i}_table_0"]==r[f"slot_{i}_table_3"]==1212 and r[f"slot_{i}_table_4"]==1 for i in range(r["reports"]))
        assert not ids.intersection(r['operation_ids'])
        ids.update(r['operation_ids'])
    for proc in set(r['process'] for r in flat):
        assert proc not in procs
        procs.add(proc)
    for name in ('base','candidate'):
        assert sum(r['reports'] for r in flat if r['version']==name)==77
    for w in read.SERVICE:
        for state in ('cold','warm'):
            group=[r for r in records if (r['workload'],r['state'])==(w,state)]
            stats={v:read.summarize([r for r in group if r['version']==v]) for v in bench.VERSIONS}
            key=w+'/'+state
            if not formal:assert read._compare(stats,w)==result['groups'][key]
            else:
                for v in bench.VERSIONS:result['groups'][key][v]=stats[v]
    print(mode,result['status'],result['failures'],result.get('uncertain'))
    print('points',sum(r['db_samples'] for r in flat),'max gap',max(r['db_gap_s'] for r in flat),'span error',max(abs(r['db_meter_vs_app']-1) for r in flat))
    fields='workload state pair order version db_tag elapsed_ns rss_bytes allocated_bytes gc_cycles db_anon_shmem_peak db_anon_peak db_shmem_peak db_file_peak db_peak_bytes db_kernel_peak db_cpu_ns db_preparation_cpu_ns db_execution_cpu_ns db_mean_cores db_p95_cores temp_files temp_peak_bytes temp_written_bytes app_anonymous_peak app_anonymous_blocks_peak db_samples db_gap_s db_meter_vs_app'.split()
    with open(folder+'/rounds.csv','w',newline='') as f:
        writer=csv.DictWriter(f,fieldnames=fields+['app_written_bytes','pg_limit','reclaimed','preparation_ns','preload_ns','load_ns','verify_ns','evaluate_ns','observer_ns'],extrasaction='ignore')
        writer.writeheader()
        for r in raw.values():
            writer.writerow(dict(r,app_written_bytes=r['counters']['spool_bytes'],pg_limit=r['db_events']['limit'],reclaimed=r['db_events']['reclaimed'],**{k+'_ns':v for k,v in r['stages'].items()}))
    Path(folder+'/metrics.json').write_text(json.dumps(result['groups'],indent=2,sort_keys=True))
    return result['groups']
def tab(groups,keys):
    names={'ordinary':'普通单项','research':'研究单项','batch':'同池五项','v2':'V2'}
    lines=['|负载|'+'|'.join(k[1] for k in keys)+'|','|---|'+'---:|'*len(keys)]
    for k,g in groups.items():
        w,s=k.split('/')
        if w=='v2' and len(keys)>3:continue
        def pair(field,unit,dec=2):
            return ' → '.join(f"{g[v][field]/unit:,.{dec}f}" for v in bench.VERSIONS)
        lines.append('|'+names[w]+('冷' if s=='cold' else '热')+'|'+'|'.join(pair(f,u,*p) for f,_,u,*p in keys)+'|')
    return '\n'.join(lines)
if __name__=='__main__':
    ids=set()
    processes=set()
    f,d=(check(label,ids,processes) for label in ('formal','increment'))
    assert len(ids)==308
    mib=1048576
    speed=[('elapsed_ns','端到端中位秒',1e9,3),('rss_bytes','应用 RSS 峰值 MiB',mib),('allocated_bytes','分配中位 MiB',mib)]
    pg=[('db_cpu_ns','CPU 核秒',1e9),('db_anon_shmem_peak','匿名与共享峰值 MiB',mib),('temp_peak_bytes','临时峰值 MiB',mib),('temp_written_bytes','临时写出 MiB',mib)]
    capacity=[('db_peak_bytes','含文件页峰值 MiB',mib),('db_mean_cores','平均核数',1),('db_p95_cores','最高轮 P95 核数',1),('app_anonymous_peak','应用暂存峰值 MiB',mib),('app_written_bytes','应用暂存写出 MiB',mib)]
    text=['# 同机分组对照','每格按对照版 → 3172430 排列。耗时计到报告可读，热态首对加预跑。峰值含预跑，核秒与写出为每版每组累计。PG 峰值按同一采样点计算，文件页含共享内存。']
    for title,groups in [('正式对照 62e4835',f),('真实增量 0e16491',d)]:
        text.extend(['## '+title,tab(groups,speed),tab(groups,pg),tab(groups,capacity)])
    Path('tables.md').write_text('\n\n'.join(text)+'\n')
