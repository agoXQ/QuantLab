from pathlib import Path
import json,sys,statistics as st
src=Path(sys.argv[1])
rs=[json.loads(l) for l in (src/'hist01/raw.jsonl').read_text().splitlines()]
assert len(rs)==66
result={}
for w in ('batch','research','ordinary'):
    sub=[r for r in rs if r['workload']==w and r['version']=='candidate']
    data=[]
    for r in sub:
        def diff(col):
            return int(r['sql_after'].split('|')[col])-int(r['sql_before'].split('|')[col])
        lines=[list(map(int,l.split())) for l in (src/'hist01'/(r['db_tag']+'.tsv')).read_text().splitlines()]
        when=r['stages']['preparation']
        front=min(range(len(lines)),key=lambda i:abs(lines[i][0]-lines[0][0]-when))
        spike=max(range(len(lines)),key=lambda i:lines[i][6])
        cpu=(lines[front][1]-lines[0][1])/1e6
        full=(lines[-1][1]-lines[0][1])/1e6
        assert abs(full-r['db_cpu_ns']/1e9)<1e-6
        other=(lines[-1][1]-lines[front][1])/1e6
        def mx(idx):return max(row[idx] for row in lines)/2**20
        data.append(dict(tag=r['db_tag'],prep_cpu=cpu,other_cpu=other,total_cpu=full,prep_share=100*cpu/full,peak_before_ready=spike<=front,
                         pg_current=mx(6),anon=mx(7),file=mx(8),temp=mx(11),temp_files=diff(1),temp_total=diff(2)/2**20,
                         reads=diff(3),hits=diff(4),elapsed=r['elapsed_ns']/1e9,load=r['stages']['load']/1e9))
    result[w]=dict(rows=data,med={k:st.median(a[k] for a in data) for k in data[0] if k not in ('tag','peak_before_ready')},
                   sum_share=sum(a['prep_cpu'] for a in data)/sum(a['total_cpu'] for a in data),peaks_in_prep=sum(a['peak_before_ready'] for a in data))
    print(w,result[w]['peaks_in_prep'],{k:round(v,3) for k,v in result[w]['med'].items()},round(result[w]['sum_share'],4))
Path('history.json').write_text(json.dumps(result,indent=2)+'\n')
