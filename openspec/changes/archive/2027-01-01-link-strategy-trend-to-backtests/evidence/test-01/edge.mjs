import assert from 'node:assert/strict'
import {chromium} from '/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02/node_modules/playwright/index.mjs'
const browser=await chromium.launch()
try{
for(const width of [618]){
const p=await browser.newPage({viewport:{width,height:900},hasTouch:width===375})
p.setDefaultTimeout(6500)
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:71,accessToken:'fixture',refreshToken:'fixture',isAuthenticated:true},version:0})))
const jobs=[269,255,243,231,220,211].map((id,i)=>({id,version_id:id===243?12:24,strategy_id:7,user_id:71,status:id===255?'FAILED':'COMPLETED',finished_at:1000-i,initial_capital:id===243?2e6:1e6,benchmark:'000300',start_date:'2020-01-02',end_date:'2020-01-08'}))
let calls=[],listReads=0

await p.route('**/api/v1/**',async r=>{
const req=r.request(),path=new URL(req.url()).pathname.slice(7)

if(/^\/backtests\/\d+\/(report|benchmark)$/.test(path)){
 calls.push(path)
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
await trend.waitFor()
if(width!==1440){
assert.deepEqual(calls,[])
await trend.getByRole('button',{name:/资产走势/}).click()
}

await plot.waitFor()
await p.getByText('重试指数').waitFor()
assert.deepEqual(calls,['/backtests/269/report','/backtests/269/benchmark'])
await plot.focus()
await plot.press("ArrowLeft")
assert.match(await p.getByRole('tooltip').innerText(),/累计收益 —/)
assert.match(await p.getByRole('tooltip').innerText(),/当时回撤 —/)
await plot.press('Escape')
await rows.nth(3).locator('button').click()
await p.getByText(/报告数据不足/).waitFor()
assert.equal(await plot.count(),0)
assert.deepEqual(calls.slice(-1),['/backtests/231/report'])
await p.locator('.records .ant-pagination-next').click()
await rows.first().locator('button').click()
await trend.locator('a[href="/backtests/211"]').waitFor()
await plot.waitFor()
jobs.pop()
await p.evaluate(()=>window.dispatchEvent(new Event('offline')))
await p.evaluate(()=>window.dispatchEvent(new Event('online')))
await p.getByText('当前记录已不在可用范围内',{exact:false}).first().waitFor()
assert(listReads>=2)
assert.equal(await plot.count(),0)
assert.equal(new URL(p.url()).search,'')
await p.getByText('回到最新').click()
await trend.locator('a[href="/backtests/269"]').waitFor()
await plot.waitFor()
assert.equal(await rows.count(),5)
assert.equal(new URL(p.url()).search,'')
console.log('PASS missing point readouts, old RPC, no report, removed record, page clamp, restore',listReads,calls)
await p.close()
}
}finally{await browser.close()}

