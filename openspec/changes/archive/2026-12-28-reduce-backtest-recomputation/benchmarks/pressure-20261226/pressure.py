from pathlib import Path
import json,sys,subprocess
root=Path.cwd()
for ver,source in [('base',sys.argv[1]),('candidate',sys.argv[2])]:
    src=Path(source)/'app/backtest/tests/replay_service_bench_test.go'
    s=src.read_text().replace('benchOwner = 919','benchOwner = int64(919)')
    s=s.replace('const (\n\tbenchStart','var (\n\tbenchStart').replace('= "2024-04-01"','= os.Getenv("PRESS_FROM")').replace('= "2024-04-12"','= os.Getenv("PRESS_TO")').replace('benchCodes = 16','benchCodes = func() int { var n int; fmt.Sscan(os.Getenv("PRESS_SIZE"), &n); return n }()')
    s=s.replace('fmt.Sprintf("MA(CLOSE,5)>%d", sid+7)','fmt.Sprintf("MA(CLOSE,5)>20.%02d", sid+6)')
    s=s[:s.index('check(t, market.EnsureSchema')] + '''quotes,err := sql.Open("postgres", os.Getenv("PRESS_QUOTES"))
    check(t,err)
    t.Cleanup(func(){ quotes.Close() })
    var readonly string
    check(t,quotes.QueryRow("show transaction_read_only").Scan(&readonly))
    if readonly!="on" || len(os.Getenv("PRESS_SHA"))!=64 {t.Fatal("unverified source")}
    ''' + s[s.index('codes := make([]string, benchCodes)'):]
    s=s.replace('CalendarRepository(db)','CalendarRepository(quotes)').replace('MarketBarRepository(db)','MarketBarRepository(quotes)').replace('svc.VerifyCoverage(db,','svc.VerifyCoverage(quotes,').replace('MarketDataDB: db,','MarketDataDB: quotes,')
    s=s.replace('3*time.Minute','40*time.Minute')
    s=s.replace('start := time.Now()','start := time.Now()\n fmt.Println("PRESS begin",row["pair"],row["workload"])')
    s=s.replace('ops, ids = b.submit(t, ctx, ready)','''fmt.Println("PRESS ready",n,stages["preparation"],b.current())
    if os.Getenv("PRESS_PREVIEW_ONLY") == "1" {
      row["preparation_ns"]=stages["preparation"]; row["ready"]=len(ready);row["counters"]=b.counters()
      row["storage"]=b.storage(t,ctx)
      var u syscall.Rusage
      check(t,syscall.Getrusage(syscall.RUSAGE_SELF,&u))
      row["rss_bytes"]=u.Maxrss
      return
    }
    ops, ids = b.submit(t, ctx, ready)
    fmt.Println("PRESS submitted",len(ids),time.Since(start).Nanoseconds())''')
    s=s.replace('reports++','reports++\n fmt.Println("PRESS report",reports,time.Since(start).Nanoseconds())')
    s=s.replace('func (b *serviceBench) counters() map[string]int64 {','''func (b *serviceBench) current() map[string]int64 {
       b.mu.Lock()
       defer b.mu.Unlock()
       c := map[string]int64{}
       for _,counter:=range b.observed {for k,v:=range counter.Snapshot(){c[k]+=v}}
       return c
    }
    func (b *serviceBench) counters() map[string]int64 {''')
    s=s[:s.index('var source, pgLimits string')]+'''var pgLimits string
    check(t, db.QueryRowContext(ctx, `SELECT concat_ws('/',version(),current_setting('work_mem'),current_setting('shared_buffers'))`).Scan(&pgLimits))
    source:=os.Getenv("PRESS_SHA")
    '''+s[s.index('fmt.Fprintln(in, source)'):]
    s=s.replace('var input, output string','var input string')
    s=s[:s.index('check(t, db.QueryRowContext(ctx, `WITH orders')]+'''fmt.Fprintln(in, i, input)
        for k,query:=range []string{
          `SELECT (to_jsonb(e)-'job_id')::text FROM backtest_explain_log e WHERE job_id=$1 ORDER BY trade_date`,
          `SELECT (to_jsonb(o)-'job_id'-'id')::text FROM backtest_order o WHERE job_id=$1 ORDER BY id`,
          `WITH orders AS (SELECT id,row_number() OVER(ORDER BY id) AS pos FROM backtest_order WHERE job_id=$1)
           SELECT ((to_jsonb(t)-'job_id'-'id'-'order_id')||jsonb_build_object('parent',o.pos))::text FROM backtest_trade t LEFT JOIN orders o ON o.id=t.order_id WHERE t.job_id=$1 ORDER BY t.id`,
          `SELECT (to_jsonb(p)-'job_id')::text FROM backtest_portfolio_snapshot p WHERE job_id=$1 ORDER BY trade_date`,
          `SELECT (to_jsonb(r)-'job_id'-'generated_at')::text FROM backtest_report r WHERE job_id=$1`,
        } {
            rr, err := db.QueryContext(ctx,query,id); check(t,err)
            var qty int
            for rr.Next(){var result string; check(t,rr.Scan(&result));fmt.Fprintln(out,i,k,qty,result);qty++}
            check(t,rr.Err());check(t,rr.Close())
            row[fmt.Sprintf("slot_%d_table_%d",i,k)]=qty
        }
    }
    '''+s[s.index('limits := fmt.Sprint(runtime.Version()'):]
    dest=root/(ver+'.go')
    dest.write_text(s)
    subprocess.run(['gofmt','-w',str(dest)],check=True)
    overlay=root/(ver+'.json')
    overlay.write_text(json.dumps({'Replace':{str(src):str(dest)}}))
    subprocess.run(['go','test','-c','-overlay',str(overlay),'-tags','integration,replaybench','-o',str(root/(ver+'.test')),'./app/backtest/tests'],cwd=source,check=True)

