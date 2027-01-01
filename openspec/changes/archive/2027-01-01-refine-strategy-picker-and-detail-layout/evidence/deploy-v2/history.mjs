import {createRequire} from 'node:module'
import {fileURLToPath} from 'node:url'
import assert from 'node:assert/strict'
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright')
const out=fileURLToPath(new URL('.',import.meta.url))
const baseURL='https://quantlab.wang'
const browser=await chromium.launch()
const p=await browser.newPage({baseURL,viewport:{width:618,height:665}})
p.setDefaultTimeout(16000)
const title='缩量减亏 V04 · 日收益波动至少2%'
const strategy={id:95,title,author_id:41,status:2,visibility:2,current_version_id:109}
const versions=[109,74,35].map((id,i)=>({
 id, strategy_id:95,version_no:['v9','v6','v1'][i],created_at:1798329600-i*86400,formula_profile:'tdx_daily_v1',
 formula_text:'MA(AMOUNT,20)>30000000 AND REF(CLOSE,60)>0 AND PERCENT_RANK(CLOSE/REF(CLOSE,20))>=0.9 AND MA(CLOSE,'+(i?5:10)+')>MA(CLOSE,20) AND CLOSE>MA(CLOSE,20) AND HHV(CLOSE/REF(CLOSE,1),20)>=1.07 AND CLOSE>=0.88*HHV(HIGH,20) AND CLOSE<=0.95*HHV(HIGH,20) AND VOL<0.6*MA(VOL,5) AND STD(CLOSE/REF(CLOSE,1)-1,20)>=0.02',
 ranking_rule:i?'':'CLOSE / REF(CLOSE,60)',buy_rule:'',sell_rule:'',position_rule:'',rebalance_rule:'',risk_rule:i===1?'CLOSE < 0.91*REF(CLOSE,1)':'',
 trading_plan:{version:2,entry_mode:'direct',exit_mode:'external',buy_steps:[{ratio:1}],position_mode:'equal',max_positions:i?8:5},
 can_view_formula:true,can_execute_strategy:true,
}))
const jobs=[269,255,243,231].map((id,i)=>({id,user_id:41,strategy_id:95,version_id:109,status:i===1?'FAILED':'COMPLETED',finished_at:1798329600-i*86400,start_date:(2025-i)+'-01-01',end_date:(2025-i)+'-12-31'}))
const summaries=jobs.map((job,i)=>({...job,job_id:job.id,has_report:i!==1,total_return:[0.2788,null,0,-0.1054][i],max_drawdown:0.2885,sharpe_ratio:0.93,spark:[1,1.02,1.13,1.08,1.21,1.26,1.22,1.2788]}))
const assets=[95,96,97].map((id,i)=>({id,kind:'strategy',name:[title,'缩量减亏 V01 · 相对ATR阈值至少3%','低波动策略'][i],version_id:i?id+100:109,version:i?'v1':'v9',published:true,...(i?{}:{summary:summaries[0]})}))
const errors=[],calls=[]
p.on('pageerror',e=>errors.push(e.message))
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:41,accessToken:'mock',refreshToken:'mock',isAuthenticated:true},version:0})))
await p.route('**/*',async r=>{
 const u=new URL(r.request().url())
 if(u.origin!==baseURL)return r.abort()
 if(!u.pathname.startsWith('/api/'))return r.request().method()==='GET'?r.continue():r.abort()
 const path=u.pathname.slice(7)
 calls.push([path,r.request().method()])
 let data={items:[]}
 if(path==='/research/assets')data={items:assets,total:3,warnings:[]}
 if(path==='/users/me')data={user:{id:41,username:'sample'}}
 if(path==='/strategies/96/versions'){
  await new Promise(res=>setTimeout(res,350))
  data={items:[{...versions[2],id:196,strategy_id:96}]}
 }
 if(path==='/strategies/95')data={strategy}
 if(path==='/strategies/95/versions')data={items:versions}
 if(path==='/strategies/plan-support')data={version:2}
 if(path.startsWith('/strategies/versions/'))data={version:versions.find(v=>v.id===+path.split('/').at(-1))}
 if(path==='/backtests'){
 const id=u.searchParams.get('version_id')
 if(id==='35') data={items:[],summaries:[]}
 else if(id==='74'){
  const j={...jobs[0],id:107,version_id:74}
  data={items:[j],summaries:[{...summaries[0],...j,job_id:107,total_return:-0.03,max_drawdown:0.0505,sharpe_ratio:-0.2,spark:[1,0.96,0.97]}]}
 }else data={items:jobs,summaries}
}
 await r.fulfill({json:{code:0,data}})
})
const snap=async name=>p.screenshot({path:out+name+'.png',animations:'disabled'})
const btn=name=>p.getByRole('button',{name,exact:true})
const frames=()=>p.evaluate(()=>new Promise(ok=>requestAnimationFrame(()=>requestAnimationFrame(()=>ok(true)))))
try{
 await p.goto('/strategies')
 assert.equal(await p.locator('script[type=module]').first().getAttribute('src'),'/assets/index-BoNxwGPV.js')
 const cards=p.locator('.single-strategy'), a=cards.first(), b=cards.nth(1)
 await a.locator('polyline').waitFor()
 const cardText=await b.innerText(), spark=await a.locator('polyline').getAttribute('points')
 async function choose(n){
  await a.locator('.version-picker button').click()
  await p.getByRole('menuitem',{name:new RegExp('^v'+n+' ')}).click()
 }
 console.log('before',calls);const start=calls.length;await choose(6)
 await a.getByText('-3.00%').waitFor()
 const metrics=await a.locator('.summary strong').allTextContents()
 console.log('v6',metrics)
 assert.deepEqual(metrics,['-3.00%','-5.05%','-0.20'])
 assert.notEqual(spark,await a.locator('polyline').getAttribute('points'))
 assert.match(await a.innerText(),/当前为 v9/)
 await choose(1)
 await a.getByText('该版本未回测').waitFor()
 assert.equal(await a.locator('.summary,polyline').count(),0)
 await choose(9)
 await a.getByText('27.88%').waitFor()
 assert.equal(await b.innerText(),cardText)
 assert.equal(spark,await a.locator('polyline').getAttribute('points'))
 console.log('v6 → v1 → v9, other card unchanged, no stray spark')
 versions.splice(1);versions[0].version_no='v1'
 console.log('after cards',calls);assert(calls.slice(start).every(([_,method])=>method==='GET'));await p.goto('/strategies/95?version_id=109')
 await p.getByText('暂无其他可比较版本',{exact:false}).first().waitFor()
 assert.equal(await btn('公式对比').count(),0)
 for(const width of [375,550,618,768]){
  await p.setViewportSize({width,height:665})
  await frames()
  await p.evaluate(()=>window.scrollTo(0,document.body.scrollHeight))
  await p.locator('main').evaluate(m=>m.scrollTop=m.scrollHeight)
  await p.waitForTimeout(180)
  const last=p.locator('.records tbody tr').last().getByRole('link')
  const pos=await last.evaluate(a=>{
   const r=a.getBoundingClientRect(),nav=document.querySelector('.mobile-nav')?.getBoundingClientRect()
   return [r.bottom,nav?.height?nav.top:innerHeight,a.getAttribute('href'),a.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2))]
  })
  console.log('v1 final row and bottom nav',width,pos)
  assert(pos[0]<=pos[1] && pos[3])
  assert.equal(pos[2],'/backtests/231')
  if(width===618)await snap('v1-final-618')
 }
 assert.deepEqual(errors,[])
 console.log('requests',calls)
 assert.deepEqual(calls.filter(([_,m])=>m!=='GET'),[['/admin/sql/access','POST'],['/admin/sql/access','POST']])
 console.log('PASS')
}finally{await browser.close()}
