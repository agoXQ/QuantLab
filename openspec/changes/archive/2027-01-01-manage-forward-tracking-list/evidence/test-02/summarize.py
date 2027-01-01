import pathlib, re
p=pathlib.Path(__file__).resolve().parent
for f in ['http','load']:
    log=(p/(f+'.log')).read_text()
    assert 'PASS\n' in log and 'FAIL' not in log
    print('## '+('HTTP 往返含响应读取' if f=='http' else '服务入口至 JSON 编码')+'\n')
    print('| 并发 | 数据 | 操作 | 每轮样本 | 第一轮 p50 / p95 | 第二轮 p50 / p95 | 第三轮 p50 / p95 |\n|---|---|---|---:|---:|---:|---:|')
    d={}
    for r,kind,uid,old,n,p50,p95 in re.findall(r'^r(\d) (single|multi|schedule)/(\d+)/(?:legacy|baseline)=(true|false) n=(\d+) p50us=(\d+) p95us=(\d+)', log, re.M):
        assert int(n)==(180 if kind=='schedule' else 60)
        d.setdefault((kind,uid,old,n),{})[int(r)]=f'{int(p50)/1000:.2f} / {int(p95)/1000:.2f}'
    assert len(d)==(16 if f=='http' else 17)
    for (kind,uid,old,n),v in sorted(d.items(),reverse=True):
        case={'41':'空组','42':'10 户','43':'11 户','44':'万条历史','0':'三实例'}[uid]
        name={'single':'单用户','multi':'四用户','schedule':'并发排期'}[kind]
        op='旧接口' if old=='true' and f=='http' else '原 SQL' if old=='true' else '排期调用' if kind=='schedule' else '分组分页'
        print('| '+' | '.join([name,case,op,n]+[v[i] for i in range(1,4)])+' |')
    print()
