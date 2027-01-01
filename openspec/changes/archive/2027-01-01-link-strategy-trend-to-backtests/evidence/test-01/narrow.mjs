import assert from 'node:assert/strict'
import {chromium} from '/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02/node_modules/playwright/index.mjs'
const browser=await chromium.launch()
try{
for(const width of [320,375]){
const p=await browser.newPage({viewport:{width,height:665},hasTouch:width===375})
p.setDefaultTimeout(6500)
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:71,accessToken:'fixture',refreshToken:'fixture',isAuthenticated:true},version:0})))
const jobs=[269,255,243,231,220,211].map((id,i)=>({id,version_id:id===243?12:24,strategy_id:7,user_id:71,status:id===255?'FAILED':'COMPLETED',finished_at:1000-i,initial_capital:id===243?2e6:1e6,benchmark:'000300',start_date:'2020-01-02',end_date:'2020-01-08'}))
jobs[0].status='RUNNING'
let calls=[],listReads=0

await p.route('**/api/v1/**',async r=>{
const req=r.request(),path=new URL(req.url()).pathname.slice(7)

if(/^\/backtests\/\d+\/(report|benchmark)$/.test(path)){
 calls.push(path)
 if(calls.length===1)return r.fulfill({status:503,json:{code:50006,message:"fixture unavailable"}})
 if(path.endsWith('/benchmark'))return r.fulfill({status:500,json:{code:50000,message:"unimplemented"}})
 if(path.includes('231'))return r.fulfill({json:{code:0,data:{has_report:false,report:null}}})
 const job_id=Number(path.split('/')[2])
 const report={job_id,annual_return:0,total_return:0,sharpe_ratio:0,win_rate:0,volatility:0,max_drawdown:0,equity_curve:[2,5,6,8].map((i)=>({trade_date:'2020-01-0'+i,total_asset:1000000}))}
 return r.fulfill({json:{code:0,data:{has_report:true,report}}})
}
if(path==='/backtests')listReads++
let data={items:[]}
if(path==='/users/me')data={user:{id:71,username:'fixture'}}
if(path==='/strategies/7')data={strategy:{id:7,title:'区间与基准验证',author_id:71,current_version_id:24,status:2,visibility:2}}
if(path==='/strategies/7/versions')data={items:[2,1].map(v=>({id:12*v,version_no:'v'+v,formula_profile:'tdx_daily_v1',formula_text:'CLOSE>'+v,can_view_formula:true,can_execute_strategy:true,strategy_id:7,created_at:1798300800+v}))}
if(path==='/backtests')data={items:jobs,summaries:jobs.map(j=>({...j,job_id:j.id,has_report:j.status==='COMPLETED',total_return:j.id===243?.2:.17}))}
return r.fulfill({json:{code:0,data}})
})
await p.goto(process.env.QUANTLAB_BROWSER_URL+'/strategies/7')
const trend=p.locator('.strategy-trend'),series=trend.locator('path.benchmark'),plot=trend.locator('svg.trend-plot'),rows=p.locator('.records tbody tr')
await rows.first().waitFor()
assert.equal(await rows.first().locator('button').count(),0)
jobs[0].status='COMPLETED'
await p.evaluate(()=>window.dispatchEvent(new Event('offline')))
await p.evaluate(()=>window.dispatchEvent(new Event('online')))
await rows.first().locator('button').waitFor()
await trend.waitFor()
if(width!==1440){
assert.deepEqual(calls,[])
await trend.getByRole('button',{name:/资产走势/}).click()
}


await trend.getByText('重试报告').click({trial:true})
assert.equal(await plot.count(),0)
assert.equal(await trend.locator('svg[role=img]').count(),0)
assert.deepEqual(calls,['/backtests/269/report'])
await trend.getByText('重试报告').click()
await plot.waitFor()
await trend.getByText('重试指数').waitFor()
assert.deepEqual(calls,['/backtests/269/report','/backtests/269/report','/backtests/269/benchmark'])
await trend.locator('summary').scrollIntoViewIfNeeded()
await p.mouse.move(2,2)
await p.mouse.wheel(0,3000)
await p.waitForTimeout(450)
const bounds=await trend.locator('summary').evaluate(el=>{
const box=el.getBoundingClientRect()
return {reachable:el.contains(document.elementFromPoint(box.x+10,box.y+box.height/2)),x:box.x,bottom:box.bottom,scroll:document.documentElement.scrollWidth,width:innerWidth}
})
assert(bounds.reachable && bounds.scroll<=bounds.width)
console.log("PASS",width,"RUNNING to completed, outage without spark, retry, footer reachable",bounds)
await p.close()
}
}finally{await browser.close()}
