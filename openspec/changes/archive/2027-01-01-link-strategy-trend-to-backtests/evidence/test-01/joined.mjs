import assert from 'node:assert/strict'
import {chromium} from '/Users/agoxq/.devflow/worktrees/ql-trend-0101/test-01/f-7269807a-test-02/node_modules/playwright/index.mjs'
const browser=await chromium.launch()
try{
for(const width of [375,1095,1440]){
const p=await browser.newPage({viewport:{width,height:900},hasTouch:width===375})
p.setDefaultTimeout(6500)
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:71,accessToken:'fixture',refreshToken:'fixture',isAuthenticated:true},version:0})))
const jobs=[269,255,243,231,220,211].map((id,i)=>({id,version_id:id===243?12:24,strategy_id:7,user_id:71,status:id===255?'FAILED':'COMPLETED',finished_at:1000-i,initial_capital:id===243?2e6:1e6,benchmark:'000300',start_date:'2020-01-02',end_date:'2020-01-08'}))
let calls=[]
let captured=[]
await p.route('**/api/v1/**',async r=>{
const req=r.request(),path=new URL(req.url()).pathname.slice(7)
if(/^\/backtests\/\d+\/(report|benchmark)$/.test(path)){
calls.push(path)
const res=await r.fetch({url:process.env.TREND_HTTP+'/api/v1'+path})
captured.push((await res.json()).data)
return r.fulfill({response:res})
}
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
await series.waitFor()
assert.deepEqual(calls,['/backtests/269/report','/backtests/269/benchmark'])
assert.deepEqual(captured[1].points.map(v=>v.trade_date),['2020-01-02','2020-01-06','2020-01-08'])
assert.equal((await series.getAttribute('d')).match(/M/g).length,2)
assert.match(await trend.innerText(),/超额\s*\+7.00 个百分点/)
assert.match(await trend.textContent(),/最大涨幅 \+30.00%/)
await plot.focus()
await plot.press('ArrowLeft')
await plot.press('ArrowLeft')
const tip=p.getByRole('tooltip')
assert.match(await tip.innerText(),/2020-01-05/)
assert.match(await tip.innerText(),/沪深300 —/)
await plot.press('Escape')
await rows.nth(1).locator('td').first().click()
assert.equal(calls.length,2)
await rows.nth(2).locator('button').press('Enter')
await trend.locator('a[href="/backtests/243"]').waitFor()
await series.waitFor()
assert.match(await trend.textContent(),/3 天收复前高/)
assert.match(await trend.textContent(),/期末 240.00 万/)
assert.match(await trend.innerText(),/超额\s*\+10.00 个百分点/)
assert.equal(new URL(p.url()).search,'')
assert.match(await p.locator('.strategy-preview .context').innerText(),/v2/)
await trend.getByLabel('叠加基线').selectOption('cash')
assert.match(await trend.innerText(),/盈亏 \+40.00 万/)
await trend.getByLabel('叠加基线').selectOption('off')
assert.equal(await series.count(),0)
assert.equal(calls.length,4)
await trend.getByText('回到最新').click()
await trend.locator('a[href="/backtests/269"]').waitFor()
await plot.waitFor()
assert.equal(calls.length,5)
assert.equal(await trend.getByLabel('叠加基线').inputValue(),'off')
await rows.nth(2).locator('a').click()
await p.waitForURL('**/backtests/243')
assert(!calls.slice(5).includes('/backtests/243/benchmark'))
console.log(width,'OK',calls.slice(0,5),p.url())
await p.close()
}
}finally{await browser.close()}

