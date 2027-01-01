import assert from 'node:assert/strict'
import {chromium} from '/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02/node_modules/playwright/index.mjs'
const browser=await chromium.launch()
try{
for(const width of [1440]){
const p=await browser.newPage({viewport:{width,height:900},hasTouch:width===375})
p.setDefaultTimeout(6500)
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:71,accessToken:'fixture',refreshToken:'fixture',isAuthenticated:true},version:0})))
const jobs=[269,255,243,231,220,211].map((id,i)=>({id,version_id:id===243?12:24,strategy_id:7,user_id:71,status:id===255?'FAILED':'COMPLETED',finished_at:1000-i,initial_capital:id===243?2e6:1e6,benchmark:'000300',start_date:'2020-01-02',end_date:'2020-01-08'}))
let calls=[]
let captured=[]
await p.route('**/api/v1/**',async r=>{
const req=r.request(),path=new URL(req.url()).pathname.slice(7)
if(path.startsWith('/backtests')){
 calls.push(path)
 const res=await r.fetch({url:process.env.TREND_HTTP+req.url().slice(req.url().indexOf('/api/v1'))})
 assert.equal(res.status(),200)
 captured.push((await res.json()).data)
 return r.fulfill({response:res})
}
let data={items:[]}
if(path==='/users/me')data={user:{id:71,username:'fixture'}}
if(path==='/strategies/7')data={strategy:{id:7,title:'区间与基准验证',author_id:71,current_version_id:24,status:2,visibility:2}}
if(path==='/strategies/7/versions')data={items:[2,1].map(v=>({id:12*v,version_no:'v'+v,formula_profile:'tdx_daily_v1',formula_text:'CLOSE>'+v,can_view_formula:true,can_execute_strategy:true,strategy_id:7,created_at:1798300800+v}))}
return r.fulfill({json:{code:0,data}})
})
await p.goto(process.env.QUANTLAB_BROWSER_URL+'/strategies/7')
const trend=p.locator('.strategy-trend'),series=trend.locator('path.benchmark'),plot=trend.locator('svg.trend-plot'),rows=p.locator('.records tbody tr')
await trend.waitFor()

await trend.locator('svg[role=img]').first().waitFor()
assert.match(await rows.first().innerText(),/17.00%/)
assert.equal(captured[0].summaries[0].spark.length,3)
assert.equal(captured[0].items[0].user_id,71)
assert.deepEqual(calls,['/backtests'])
const report=await p.evaluate(async()=>{
  const response=await fetch('/api/v1/backtests/269/report',{headers:{Authorization:'Bearer fixture'}})
  return (await response.json()).data
})
assert.equal(report.has_report,true)
assert.equal(report.report.total_return,.17)
assert.equal(report.report.equity_curve.length,2)
for(const [suffix,user,status] of [['269/report',false,401],['255/report',true,403],['?user_id=72&summary=1',true,403]]){
 let response=await p.request.get(process.env.TREND_HTTP+'/api/v1/backtests'+(suffix.startsWith('?')?'':'/')+suffix,{headers:user?{Authorization:'Bearer fixture'}:{}})
 assert.equal(response.status(),status)
 assert.doesNotMatch(await response.text(),/equity_curve|spark/)
}
assert.deepEqual(calls,['/backtests','/backtests/269/report'])
console.log('PASS old client, summary, spark, report, 401, 403, 403, zero benchmark',calls,JSON.stringify([captured[0],report]))
await p.close()
}
}finally{await browser.close()}
