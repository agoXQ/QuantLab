"""Build diagnostic Go overlays against the reviewed export. Standalone test use only."""
from pathlib import Path
import sys,json,subprocess
root = Path(sys.argv[1]).resolve()
mode = sys.argv[2]
out = Path.cwd()
assert mode in ['ref','tail','lean','sql','stream','web','direct']
tail = mode not in ('ref','web','direct')
lean = tail and mode!='tail'
sql = mode in ('sql','stream')
store = root/'app/backtest/infrastructure/frozen/store.go'
runner = root/'app/backtest/application/backtest/runner.go'
bench = root/'app/backtest/tests/replay_service_bench_test.go'
s = store.read_text()
def sub(a,b):
    global s
    assert s.count(a) == 1, a
    s=s.replace(a,b)
sub('var stored []byte','''started:=time.Now()
        var stored []byte''')
sub('replaymetrics.Add(ctx, "block_reads", 1)','''replaymetrics.Add(ctx,"publish_fetch_ns",time.Since(started).Nanoseconds())
        replaymetrics.Add(ctx, "publish_calls", 1)
        replaymetrics.Add(ctx,"publish_bytes",int64(len(stored)))
        replaymetrics.Add(ctx, "block_reads", 1)''')
sub('if digest(stored) != key {','''started=time.Now()
        actual:=digest(stored)
        replaymetrics.Add(ctx,"publish_hash_ns",time.Since(started).Nanoseconds())
        if actual != key {''')
sub('fetch(c context.Context, p part)', 'fetch(c context.Context, p part, label string)')
sub('if _, e := r.fetch(c, p);', 'if _, e := r.fetch(c, p, "verify");')
sub('raw, e := r.fetch(c, p)', 'raw, e := r.fetch(c, p, "load")')
sub('var row *sql.Row','''started:=time.Now()
    var row *sql.Row''')
sub('replaymetrics.Add(c, "block_reads", 1)','''replaymetrics.Add(c,label+"_fetch_ns",time.Since(started).Nanoseconds())
    replaymetrics.Add(c,label+"_bytes",int64(len(raw)))
    replaymetrics.Add(c,label+"_calls",1)
    replaymetrics.Add(c, "block_reads", 1)''')
sub('if actual := digest(raw); actual != p.Digest {','''started=time.Now()
    actual:=digest(raw)
    replaymetrics.Add(c,label+"_hash_ns",time.Since(started).Nanoseconds())
    if actual != p.Digest {''')
sub('if q.DataVersion != r.version {','''loadT:=time.Now()
    defer func(){replaymetrics.Add(c,"provider_ns",time.Since(loadT).Nanoseconds())}()
    replaymetrics.Add(c,"windows",1)
    if q.DataVersion != r.version {''')
sub('z, e := zlib.NewReader(bytes.NewReader(raw))','''inflateT:=time.Now()
        z, e := zlib.NewReader(bytes.NewReader(raw))
        meter:=&inflateMeter{ReadCloser:z,ns:time.Since(inflateT).Nanoseconds()}''')
sub('dec := gob.NewDecoder(z)','''gobT:=time.Now()
        dec := gob.NewDecoder(meter)
        var unpackNS, filterNS, decoded, used int64''')
sub('e = dec.Decode(&bars)','''e = dec.Decode(&bars)
            unpackNS+=time.Since(gobT).Nanoseconds()''')
sub('for _, b := range bars {','''filterT:=time.Now()
            decoded+=int64(len(bars))
            for _, b := range bars {''')
sub('out[b.StockCode] = append(out[b.StockCode], b)','''used++
                    out[b.StockCode] = append(out[b.StockCode], b)''')
sub('''\t\t}
\t\tif e = z.Close();''','''            filterNS+=time.Since(filterT).Nanoseconds()
            gobT=time.Now()
        }
        closeT:=time.Now()
        if e = z.Close();''')
sub('''\t}
\treturn out, nil
}''','''        replaymetrics.Add(c,"inflate_ns",meter.ns+time.Since(closeT).Nanoseconds())
        replaymetrics.Add(c,"inflate_bytes",meter.n)
        replaymetrics.Add(c,"gob_ns",unpackNS-meter.readNS)
        replaymetrics.Add(c,"filter_ns",filterNS)
        replaymetrics.Add(c,"decoded",decoded)
        replaymetrics.Add(c,"used",used)
        replaymetrics.Add(c,"decodes",1)
        replaymetrics.Add(c,"decode_bytes",int64(len(raw)))
    }
    return out, nil
}

type inflateMeter struct{
    io.ReadCloser
    ns, n, readNS int64
}
func (m *inflateMeter) Read(b []byte) (int,error){
    t:=time.Now()
    n,e:=m.ReadCloser.Read(b)
    ns:=time.Since(t).Nanoseconds()
    m.ns+=ns
    m.readNS+=ns
    m.n+=int64(n)
    return n,e
}''')
if tail:
    sub('pinned  string','''pinned string
    carryKey string
    carry [][]m.Bar''')
    sub('raw, e := r.fetch(c, p, "load")','''hit:=r.carryKey==p.Digest && r.carryKey!=""
        old:=r.carry
        r.carry=nil
        r.carryKey=""
        save:=p.End.After(q.Range.End)
        var next [][]m.Bar
        raw, e := r.fetch(c, p, "load")''')
    sub('inflateT:=time.Now()', '''if hit {
            hitT:=time.Now()
            var hitRows int64
            for _,batch:=range old {
                for _,b:=range batch {
                    if _,ok:=out[b.StockCode]; ok && !b.TradeDate.Before(q.Range.Start) && !b.TradeDate.After(q.Range.End) {
                        hitRows++
                        out[b.StockCode] = append(out[b.StockCode], b)
                    }
                }
            }
            if save {r.carry,r.carryKey=old,p.Digest}
            replaymetrics.Add(c,"carry_ns",time.Since(hitT).Nanoseconds())
            replaymetrics.Add(c,"carry_hits",1)
            replaymetrics.Add(c,"used",hitRows)
            continue
        }
        inflateT:=time.Now()''')
    sub('decoded+=int64(len(bars))','''if save {next=append(next,bars)}
            decoded+=int64(len(bars))''')
    sub('replaymetrics.Add(c,"inflate_ns",','''if save {r.carry,r.carryKey=next,p.Digest}
        replaymetrics.Add(c,"inflate_ns",''')
if lean:
    sub('var bars []m.Bar','''if !save {clear(bars)} else {bars=nil}''')
    sub('var unpackNS, filterNS, decoded, used int64','''var bars []m.Bar
        var unpackNS, filterNS, decoded, used int64''')
    sub('out := make(map[string][]m.Bar, len(q.StockCodes))','''hint:=min(120, max(0, int(q.Range.End.Sub(q.Range.Start)/(24*time.Hour))+1))
    hint=min(hint, 1200000/max(1,len(q.StockCodes)))
    out := make(map[string][]m.Bar, len(q.StockCodes))''')
    assert s.count('out[b.StockCode] = append(out[b.StockCode], b)') == 2
    s=s.replace('out[b.StockCode] = append(out[b.StockCode], b)','''v:=out[b.StockCode]
                    if v==nil {v=make([]m.Bar,0,hint)}
                    out[b.StockCode]=append(v,b)''')
if sql:
    sub("SELECT payload FROM replay_block WHERE digest=$1 FOR KEY SHARE","SELECT sha256(payload) FROM replay_block WHERE digest=$1 FOR KEY SHARE")
    sub("actual:=digest(stored)",'actual:=fmt.Sprintf("sha256:%x",stored)')
    sub('raw, e := r.fetch(c, p, "load")','''label:="load"
        if hit {label="hit"}
        raw, e := r.fetch(c, p,label)''')
    sub('if r.pinned != "" {','''server:=r.pinned=="" && label!="load"
    if server {
        row = r.source.QueryRowContext(c,"SELECT sha256(payload) FROM replay_block WHERE digest=$1", p.Digest)
    } else if r.pinned != "" {''')
    sub('actual:=digest(raw)','''var actual string
    if server {actual=fmt.Sprintf("sha256:%x",raw)} else {actual=digest(raw)}''')
storeOut = out/(mode+"_store.go")
storeOut.write_text(s)
s = runner.read_text()
sub('"github.com/agoXQ/QuantLab/pkg/replaydata"','"github.com/agoXQ/QuantLab/pkg/replaydata"\n"github.com/agoXQ/QuantLab/pkg/replaymetrics"')
sub('calendar = completeCalendarFromBars(calendar, bars, job.Range)','''calT:=time.Now()
            calendar = completeCalendarFromBars(calendar, bars, job.Range)
            replaymetrics.Add(ctx,"cal_ns",time.Since(calT).Nanoseconds())''')
sub('for code, previous := range history {','''mergeT:=time.Now()
            var grows,old int64
            for code, previous := range history {
                old+=int64(len(previous))
                if len(previous)+len(bars[code])>cap(previous){grows++}''')
sub('delete(history, code)\n\t\t\t}', '''delete(history, code)
            }
            replaymetrics.Add(ctx,"merge_ns",time.Since(mergeT).Nanoseconds())
            replaymetrics.Add(ctx,"merge_grows",grows)
            replaymetrics.Add(ctx,"history_rows",old)''')
sub('barIndex := indexBars(bars)','''indexT:=time.Now()
        barIndex := indexBars(bars)
        replaymetrics.Add(ctx,"index_ns",time.Since(indexT).Nanoseconds())
        replaymetrics.Add(ctx,"index_rows",int64(countBars(bars)))''')
sub('history = retainReplayHistory(bars, job.Config.LookbackBars)','''retainT:=time.Now()
            history = retainReplayHistory(bars, job.Config.LookbackBars)
            replaymetrics.Add(ctx,"retain_ns",time.Since(retainT).Nanoseconds())''')
if mode=="stream":
    sub("bars := preloadedBars","bars := preloadedBars\n        var oldLengths map[string]int")
    sub("var grows,old int64","var grows,old int64\n            oldLengths=make(map[string]int,len(history))")
    sub("old+=int64(len(previous))","old+=int64(len(previous))\n                oldLengths[code]=len(previous)")
    sub("barIndex := indexBars(bars)",'''barIndex := make(map[string]map[time.Time]int, len(bars))
        indexRows:=0
        for code, seq := range bars {
            first:=oldLengths[code]
            offsets:=make(map[time.Time]int,len(seq)-first)
            for k:=first;k<len(seq);k++ {offsets[normalizeDate(seq[k].TradeDate)]=k}
            indexRows+=len(seq)-first
            barIndex[code]=offsets
        }''')
    sub('replaymetrics.Add(ctx,"index_rows",int64(countBars(bars)))','replaymetrics.Add(ctx,"index_rows",int64(indexRows))')
    sub('seen := make(map[time.Time]struct{})','''seen := make(map[time.Time]struct{})
    first,last:=normalizeDate(rng.Start),normalizeDate(rng.End)''')
    sub('if !rng.Start.IsZero() && d.Before(normalizeDate(rng.Start)) {','if !rng.Start.IsZero() && d.Before(first) {')
    sub('if !rng.End.IsZero() && d.After(normalizeDate(rng.End)) {','if !rng.End.IsZero() && d.After(last) {')
runnerOut=out/(mode+'_runner.go')
runnerOut.write_text(s)
subprocess.run(['gofmt','-w',storeOut,runnerOut],check=True)
overlay={str(store):str(storeOut),str(runner):str(runnerOut),str(bench):str(out/'candidate.go')}
if mode in ('web','direct'):
    adapter=root/'app/backtest/infrastructure/marketdata/market_service.go'
    s=adapter.read_text()
    sub('"time"', '"time"\n    "github.com/agoXQ/QuantLab/pkg/replaymetrics"')
    sub('raw, err := a.bars.RangeBatch(','''queryT:=time.Now()
        raw, err := a.bars.RangeBatch(''')
    sub('''Limit:       10000,
		})''','''Limit:       10000,
        })
        replaymetrics.Add(ctx,"batch_calls",1)
        replaymetrics.Add(ctx,"range_ns",time.Since(queryT).Nanoseconds())
        cvT:=time.Now()
        var n int64''')
    sub('out[code] = convertBars(raw[code])','out[code] = convertBars(raw[code])\n            n+=int64(len(out[code]))')
    sub('if end == len(req.StockCodes) {','''replaymetrics.Add(ctx,"convert_ns",time.Since(cvT).Nanoseconds())
        replaymetrics.Add(ctx,"ordinary_rows",n)
        if end == len(req.StockCodes) {''')
    ao=out/(mode+'_market.go')
    ao.write_text(s)
    overlay[str(adapter)]=str(ao)
    repo=root/'app/market/infrastructure/postgres/marketbar_repository.go'
    s=repo.read_text()
    sub('"time"', '"time"\n    "github.com/agoXQ/QuantLab/pkg/replaymetrics"')
    before=s.index('query := fmt.Sprintf(',s.index('func (r *MarketBarRepository) RangeBatch('))
    query=s.index('rows, err := r.db.QueryContext',before)
    if mode=='direct':
        sql=s[before:query].split("FROM (")[0]+'''FROM market_bar WHERE %s ORDER BY stock_code,trade_date'''+chr(96)+''', strings.Join(conditions, " AND "))
    args=args[:len(args)-1]
    replaymetrics.Add(ctx,"direct_queries",1)
    '''
        s=s[:query]+'''if period!=valueobject.PeriodDay || q.DataVersion!="price-test" || q.Range.Start.IsZero() || q.Range.End.IsZero() || limit!=10000 || q.Range.Start.AddDate(0,0,limit-1).Before(q.Range.End) {return nil,fmt.Errorf("outside fixture")}
    '''+sql.replace("query :=","query =")+s[query:]
    pos=s.index('func (r *MarketBarRepository) RangeBatch(')
    z=s[:pos]
    s=s[pos:]
    s=s.replace('rows, err := r.db.QueryContext', 'dbT:=time.Now()\n    rows, err := r.db.QueryContext',1).replace('defer rows.Close()', '''defer rows.Close()
    replaymetrics.Add(ctx,"query_open_ns",time.Since(dbT).Nanoseconds())
    scanT:=time.Now()''',1).replace('return out, rows.Err()', '''replaymetrics.Add(ctx,"scan_ns",time.Since(scanT).Nanoseconds())
    return out, rows.Err()''',1)
    ro=out/(mode+'_repo.go')
    ro.write_text(z+s)
    subprocess.run(['gofmt','-w',ao,ro],check=True)
    overlay[str(repo)]=str(ro)
(out/(mode+'.json')).write_text(json.dumps({'Replace':overlay}))
if len(sys.argv)==3: subprocess.run(['go','test','-c','-overlay',out/(mode+'.json'),'-tags=integration,replaybench','-o',out/(mode+'.test'),'./app/backtest/tests'],cwd=root,check=True)

