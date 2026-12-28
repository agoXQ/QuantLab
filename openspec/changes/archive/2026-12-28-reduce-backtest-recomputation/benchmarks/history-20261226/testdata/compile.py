from pathlib import Path
import sys,subprocess, json
home=Path(__file__).parent.resolve()
root=Path(sys.argv[1]).resolve()
ver=sys.argv[2]
out=home/sys.argv[3]
out.mkdir(exist_ok=False)
src=home/"original.go.txt"
s=src.read_text()
def replace(a,b):
 global s
 assert s.count(a)==1,a
 s=s.replace(a,b)
replace('type serviceSource struct{ researchSource }','''type serviceSource struct{ researchSource }
func (serviceSource) LatestDataVersion(context.Context) (string,error) { return "tdx-none-64e4a632",nil }''')
replace('app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"','''app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
    cfg "github.com/agoXQ/QuantLab/app/backtest/internal/config"''')
replace('svc.ServiceContext{','svc.ServiceContext{Config:cfg.Config{MarketData:cfg.MarketDataConfig{Adjustment:"none"}},')
s=s.replace('"pre"','"none"')
replace('''codes := make([]string, benchCodes)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d", i+1)
	}''','''pool,err:=os.ReadFile(os.Getenv("PRESS_CODES"))
    check(t,err)
    codes:=strings.Fields(string(pool))
    if len(codes)!=benchCodes {t.Fatal("bad pool size",len(codes))}''')
replace('"options": benchJSON{}','"options": benchJSON{"data_quality_mode":os.Getenv("PRESS_QUALITY")}')
replace('"profile": "diagnostic"','"profile": os.Getenv("PRESS_PROFILE")')
replace('serviceDigests(t, ctx, b.db, ids, row)','''serviceDigests(t, ctx, b.db, ids, row)
    traceHistoryResults(t, ids, row)
    row["db_storage"]=row["storage"]'''.replace('    row["db_storage"]=row["storage"]',''))
replace('job, err := repo.Get(ctx, id)','''job, err := repo.Get(ctx, id)
        if err==nil{
           row["effective_count"]=len(job.Universe)
           row["adjustment"]=job.Config.Adjustment
           row["actual_version"]=job.DataVersion
           row["warmup_start"]=job.Config.WarmupStart
           if job.Config.Sample!=nil{row["excluded_count"]=len(job.Config.Sample.Excluded);row["missing_count"]=job.Config.Sample.Missing}
           fmt.Println("POOL",len(job.Universe),job.DataVersion,job.Config.Adjustment,job.Config.WarmupStart)
        }''')
replace('row["storage"] = benchJSON{"before": before, "completed": completed, "after": after}', '''row["db_storage"] = benchJSON{"before": before, "completed": completed, "after": after}
    row["storage"]=benchJSON{"before":before.total(),"completed":completed.total(),"after":after.total()}''')
replace('row["elapsed_ns"] = time.Since(start).Nanoseconds()','''row["elapsed_ns"] = time.Since(start).Nanoseconds()
    fmt.Println("PRESS readable",row["elapsed_ns"])''')
replace('row["input_digest"], row["output_digest"] = fmt.Sprintf("%x", in.Sum(nil)), fmt.Sprintf("%x", out.Sum(nil))','''row["actual_input_digest"], row["output_digest"] = fmt.Sprintf("%x", in.Sum(nil)), fmt.Sprintf("%x", out.Sum(nil))
    row["input_digest"]=source''')
replace('row["resources"], row["resource_digest"] = limits, fmt.Sprintf("%x", sha256.Sum256([]byte(limits)))','''row["resources"], row["resource_digest"] = limits, fmt.Sprintf("%x", sha256.Sum256([]byte(limits)))
    row["environment_digest"]=os.Getenv("PRESS_ENV")
    if row["environment_digest"]!="" && row["environment_digest"]!=row["resource_digest"]{ t.Fatal("unexpected runtime",limits)}''')
if ver=='base': replace('bt.BacktestService_PreflightBatch_FullMethodName','"/backtest.BacktestService/PreflightBatch"')
target=out/'fixture.go'
target.write_text(s)
subprocess.run(['gofmt','-w',str(target)],check=True)
overlay=out/'worker.json'
overlay.write_text(json.dumps({'Replace':{str(root/'app/backtest/tests/replay_service_bench_test.go'):str(target)}}))
subprocess.run(['python3','-B',str(home/'trace/prepare.py'),str(root),str(out),str(overlay)],check=True)
subprocess.run(["go","test","-c","-overlay",str(out/'trace.json'),"-tags=integration,replaybench","-o",str(out/"worker.test"),"./app/backtest/tests"],cwd=root,check=True)
