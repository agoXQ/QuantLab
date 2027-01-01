import assert from 'node:assert/strict'
import {analyze,overlay} from '/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02/src/features/research/trendModel.ts'
const job={id:1,start_date:'2019-01-01',end_date:'2021-01-01',initial_capital:1e6,benchmark:'000300.SH'}
let tested=0
for(let n=0;n<5**6;n++){
 const a=Array.from({length:6},(_,i)=>[0,90,100,108,120][Math.floor(n/5**i)%5])
 const points=a.map((v,i)=>({total_asset:v,trade_date:new Date(Date.UTC(2019,11,26+i*2)).toISOString().slice(0,10)}))
 let up,down
 for(let j=1;j<a.length;j++)for(let i=0;i<j;i++){
 if(!a[i])continue
 const r=(a[j]-a[i])/a[i]
 if(a[i]===Math.min(...a.slice(0,j).filter(x=>x>0))&&r>(up?.r??0))up={i,j,r}
 if(a[i]===Math.max(...a.slice(0,j))&&r<(down?.r??0))down={i,j,r}
 }
 const t=analyze(job,{job_id:1,equity_curve:points,max_drawdown:down?.r??0,total_return:.17})
 assert(!t.mismatch)
 assert.equal(t.high,a.indexOf(Math.max(...a)))
 assert.equal(t.low,a.indexOf(Math.min(...a)))
 const idx=m=>m&&[m.start,m.end,m.rate,m.days]
 const expected=m=>m&&[m.i,m.j,m.r,2*(m.j-m.i)]
 assert.deepEqual(idx(t.rise),expected(up))
 assert.deepEqual(idx(t.fall),expected(down))
 const recover=down?a.findIndex((v,i)=>i>down.j&&v>=a[down.i]):-1
 assert.equal(t.recovered,recover>=0?recover:undefined)
 assert.equal(t.recoveryDays,recover>=0?2*(recover-down.j):undefined)
 assert.equal(t.hasBase,a.slice(0,-1).some(v=>v>0))
 const high=Math.max(...a)
 assert.equal(t.endDrawdown,high?(a.at(-1)-high)/high:undefined)
 if(a.join(',')==='90,100,0,90,100,100'){
   assert.deepEqual(idx(t.fall),[1,2,-1,2])
   assert.equal(t.recovered,4)
   console.log('peak,zero,recovered',a,t.fall,t.recovered)
 }
 const market={status:'ok',initial_capital:1e6,code:'000300.SH',points:points.map((p,i)=>({trade_date:p.trade_date,close:4000+400*i})).filter((_,i)=>i!==n%6)}
 const ref=overlay(job,t,'market',market)
 if(n%6===0)assert.equal(ref.values.length,0)
 else ref.values.forEach((v,i)=>i===n%6?assert.equal(v,null):assert(Math.abs(v-(1e6+i*1e5))<1e-6))
 tested++
}
console.log('PASS exhaustive sequences incl. missing close',tested)


