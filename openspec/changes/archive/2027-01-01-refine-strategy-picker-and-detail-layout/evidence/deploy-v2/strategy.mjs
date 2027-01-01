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
 if(path==='/backtests')data={items:jobs,summaries}
 await r.fulfill({json:{code:0,data}})
})
const snap=async name=>p.screenshot({path:out+name+'.png',animations:'disabled'})
const btn=name=>p.getByRole('button',{name,exact:true})
const frames=()=>p.evaluate(()=>new Promise(ok=>requestAnimationFrame(()=>requestAnimationFrame(()=>ok(true)))))
try {
 console.log('Chromium',browser.version())
 await p.goto('/strategies')
 assert.equal(await p.locator('script[type=module]').first().getAttribute('src'),'/assets/index-BoNxwGPV.js')
 const c=p.locator('.single-strategy'), pick=c.nth(1).locator('.version-picker button')
 await pick.waitFor()
 await p.evaluate(()=>document.fonts.ready)
 await pick.evaluate(b=>b.scrollIntoView({block:'center'}))
 const sizes=()=>c.evaluateAll(cards=>[cards[1].offsetHeight,cards[2].offsetTop,cards[1].querySelector('.version-picker').offsetHeight])
 const before=await sizes()
 assert.equal(calls.filter(([x])=>x.endsWith('/versions')).length,0)
 await pick.click()
 await p.getByText('加载版本中').waitFor()
 assert.deepEqual(await sizes(),before)
 await p.getByText('暂无历史版本').waitFor()
 assert.deepEqual(await sizes(),before)
 await p.waitForTimeout(240)
 await snap('picker-618')
 await p.keyboard.press('Escape')
 await p.getByText('暂无历史版本').waitFor({state:'hidden'})
 assert(await pick.evaluate(b=>b===document.activeElement))
 await pick.press('Enter')
 await p.getByText('暂无历史版本').waitFor()
 assert.deepEqual(await sizes(),before)
 await p.mouse.click(6,110)
 await p.getByText('暂无历史版本').waitFor({state:'hidden'})
 assert(await pick.isVisible())
 console.log('AC-02',before,await sizes(),calls.filter(([x])=>x.endsWith('/versions')))
 await p.goto('/strategies/95?version_id=109')
 const table=p.locator('.records')
 await table.getByText('27.88%').waitFor()
 const rows=await table.locator('tbody tr').allInnerTexts()
 for(const [i,val] of ['27.88%','—','0.00%','-10.54%'].entries()) assert(rows[i].includes(val),rows[i])
 console.log('AC-09',rows)
 assert.equal(await p.getByText('信号跟踪').count(),0)
 assert.equal(await p.getByText('关联训练').count(),0)
 assert.match(await p.locator('.actions').innerText(),/选股训练/)
 for(const width of [375,550,618,768,977,1280,1440,1920]){
  await p.setViewportSize({width,height:width<=977?665:960})
  await frames()
  const stats=await p.evaluate(()=>{
    const b=s=>document.querySelector(s).getBoundingClientRect()
    const a=b('.strategy-preview'), t=b('.records'), root=document.querySelector('main')
    const side=Math.abs(t.y-a.y)<1
    return {side,overflow:Math.max(document.documentElement.scrollWidth-innerWidth,root.scrollWidth-root.clientWidth),errors:[b('.studio .row b').left-a.left-(b('.records th').left-t.left+parseFloat(getComputedStyle(document.querySelector('.records th')).paddingLeft)),...(side?[a.bottom-t.bottom,a.y-t.y,b('.wb-categories').bottom-b('.records thead').bottom]:[a.left-t.left,a.right-t.right])]}
  })
  console.log('AC-08',width,stats)
  assert.equal(stats.overflow,0)
  assert(stats.errors.every(d=>Math.abs(d)<=1))
  if(width<=768||width>=1280)assert.equal(stats.side,width>=1280)
  if([375,618,1280].includes(width)){
    if(width<1000)await table.evaluate(t=>t.scrollIntoView({block:'end'}))
    else await p.evaluate(()=>scrollTo(0,0))
    await frames()
    await snap('detail-'+width)
  }
 }

 await p.setViewportSize({width:1280,height:960})
 const open=btn('公式对比'),panel=p.locator('.formula-diff')
 assert.equal(await open.getAttribute('aria-expanded'),'false')
 const prev=p.url(), num=calls.length
 await open.press('Enter')
 await panel.getByText(/共 4 项变化/).waitFor()
 const from=p.getByRole('combobox',{name:'基准版'}),to=p.getByRole('combobox',{name:'对比版'})
 const ids=()=>Promise.all([from.inputValue(),to.inputValue()])
 assert.deepEqual(await ids(),['74','109'])
 const body=await panel.innerText()
 for(const text of ['修改 2','新增 1','移除 1','未变化 4','排序','选股','风险','仓位'])assert(body.includes(text),text)
 console.log('AC-10 default',await ids(),body.slice(0,105))
 for(const width of [1280,618,375]){
   await p.setViewportSize({width,height:width<700?665:960})
   await frames()
   const boxes=await panel.locator('.diff-group').first().locator('.diff-side').evaluateAll(els=>els.map(e=>[e.offsetLeft,e.offsetTop,e.offsetWidth]))
   console.log('AC-10 sides',width,boxes)
   assert.equal(boxes.length,2)
   if(width<700)assert(boxes[1][1]>boxes[0][1] && boxes[0][0]===boxes[1][0])
   else assert(boxes[1][0]>boxes[0][0])
   assert.equal(await p.evaluate(()=>Math.max(document.documentElement.scrollWidth-innerWidth,document.querySelector('main').scrollWidth-document.querySelector('main').clientWidth)),0)
   await p.setViewportSize({width,height:2300})
   await p.evaluate(()=>scrollTo(0,0))
   await p.locator('.comparison').screenshot({path:out+'version-'+width+'.png',animations:'disabled'})
 }
 await btn('交换版本').click()
 assert.deepEqual(await ids(),['109','74'])
 assert.match(await panel.locator('.diff-group').filter({hasText:'风险'}).innerText(),/新增/)
 await from.selectOption('35')
 await p.getByLabel('只看差异').uncheck()
 assert.equal(await panel.locator('.diff-group').count(),8)
 await open.click()
 await open.press('Enter')
 assert.deepEqual(await ids(),['35','74'])
 assert.equal(p.url(),prev)
 assert.equal(await p.locator('.strategy-preview .context').innerText(),'v9')
 await p.setViewportSize({width:1280,height:960})
 await p.locator('.strategy-trend a[href="/backtests/269"]').waitFor()
 console.log('AC-10 end',await ids(),p.url(),'new API',calls.slice(num),'errors',errors)
 assert.deepEqual(calls.slice(num),[])
 assert.deepEqual(errors,[])
 console.log('PASS')
} finally {await browser.close()}
