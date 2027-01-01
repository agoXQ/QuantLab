import {createRequire} from 'node:module';
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
const out=fileURLToPath(new URL('.',import.meta.url));
const browser=await chromium.launch();
const baseURL='http://127.0.0.1:5281';
const sid=95;
const code="MA(AMOUNT,20)>30000000 AND REF(CLOSE,60)>0 AND PERCENT_RANK(CLOSE/REF(CLOSE,20))>=0.9 AND MA(CLOSE,5)>MA(CLOSE,10) AND MA(CLOSE,10)>MA(CLOSE,20) AND CLOSE>MA(CLOSE,20) AND HHV(CLOSE/REF(CLOSE,1),20)>=1.07 AND CLOSE>=0.88*HHV(HIGH,20) AND CLOSE<=0.95*HHV(HIGH,20) AND VOL<0.6*MA(VOL,5) AND STD(CLOSE/REF(CLOSE,1)-1,20)>=0.02"
const name='缩量减亏 V04 · 日收益波动至少2%'
const jobs=[269,255,243,231].map((id,i)=>({id,user_id:41,strategy_id:sid,version_id:109,start_date:['2025-12-26','2025-01-01','2023-01-01','2021-01-01'][i],end_date:['2026-12-25','2025-12-31','2024-12-31','2022-12-31'][i],status:i===1?'FAILED':'COMPLETED',finished_at:id+1000}))
const summaries=jobs.map((j,i)=>({...j,job_id:j.id,has_report:i!==1,total_return:[.2788,null,.1352,-.0714][i],max_drawdown:.2885,sharpe_ratio:.93,spark:[1,1.006,1.04,1.07,1.09,1.05,1.06,1.13,1.17,1.23,1.28,1.27,1.31,1.25,1.32,1.35,1.29,1.30,1.33,1.29,1.34,1.32,1.39,1.36,1.32,1.31,1.30,1.25,1.28,1.27,1.2788]}))
const strategy={id:sid,author_id:41,title:name,description:'示意',status:2,visibility:2,current_version_id:109}
const version={strategy_id:sid,id:109,version_no:'v1',formula_text:code,buy_rule:'CROSS(C,MA(C,5))',sell_rule:'C<MA(C,20)',can_view_formula:true,can_execute_strategy:true,created_at:1798329600,formula_profile:'tdx_daily_v1'}
const size=[375,550,618,768,1024,1100,1280,1440,1920]
const root=process.cwd()+'/dist'
console.log(browser.version())
async function sample(count){
 const versions=[version]
 if(count===2)versions.unshift({...version,id:110,version_no:'v2'})
 const user=41
 const p=await browser.newPage({baseURL,viewport:{width:618,height:665}});
 const calls=[],errors=[];
 p.on('pageerror',e=>errors.push(e.message));p.setDefaultTimeout(8000);
 if(user)await p.addInitScript(user=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:user,accessToken:'offline',refreshToken:'offline',isAuthenticated:true},version:0})),user);
 await p.route('**/*',async r=>{
 const req=r.request(),u=new URL(req.url());
 if(u.origin!==baseURL)return r.abort();
 if(!u.pathname.startsWith('/api/'))return r.fulfill({path:root+(u.pathname.startsWith('/assets/')||u.pathname.endsWith('.jpg')||u.pathname.endsWith('.svg')?u.pathname:'/index.html')})
 const path=u.pathname.slice(7);
 calls.push({path,method:req.method(),query:u.search});
 let data={items:[]};
 if(path==='/users/me')data={user:{id:user,username:'fixture'}};
 if(path==='/strategies/95')data={strategy};
 if(path==='/strategies/95/versions'){await new Promise(resolve=>setTimeout(resolve,160));data={items:versions}}
 if(path.startsWith('/strategies/versions/'))data={version:versions.find(v=>v.id===Number(path.split('/').at(-1)))};
 if(path==='/strategies/plan-support')data={version:2};
 if(path==='/formulas/functions')data={functions:[],formula_profile:'tdx_daily_v1'};
 if(path==='/formulas/validate')data={valid:true,formula_profile:'tdx_daily_v1'};
 if(path==='/research/assets')data={items:[{id:sid,name,kind:'strategy',version_id:versions[0].id,version:versions[0].version_no,published:true,summary:summaries[0]}],warnings:[],total:1};
 if(path==='/backtests'){
 const vid=Number(u.searchParams.get('version_id'));
 data={items:jobs.filter(j=>!vid||j.version_id===vid),summaries};
 }
 if(path==='/research/assets')data={...data,items:Array.from({length:20},(_,i)=>({...data.items[0],id:sid+i,summary:undefined})),total:20}
 return r.fulfill({json:{code:0,data}});
 });

 try{
 await p.goto('/strategies')
 const pick=p.locator('.version-picker').first(), btn=pick.getByRole('button')
 await btn.waitFor()
 const box=async()=>pick.evaluate(e=>({height:e.offsetHeight,button:!!e.querySelector('button'),text:e.innerText.replaceAll('\n',' ')}))
 const before=await box()
 await p.locator('.version-picker').nth(19).waitFor({state:'attached'})
 assert.equal(await p.locator('.version-picker').count(),20)
 assert.equal(calls.filter(c=>c.path.endsWith('/versions')).length,0)
 console.log('20 cards, no directory requests')
 await btn.click()
 await p.waitForTimeout(600)
 console.log(count,before,await box(),await p.getByRole('menuitem').count())
 assert.equal(await btn.count(),1)
 assert.equal((await box()).height,before.height)
 assert.equal(calls.filter(c=>c.path.endsWith('/versions')).length,1)
 if(count===2)return
 await p.goto('/strategies/95?version_id=109')
 await p.locator('.source').waitFor()
 await p.getByRole('cell',{name:'#269',exact:true}).waitFor()
 await p.evaluate(()=>document.fonts.ready)
 async function measure(mode){
 for(const width of size){
  await p.setViewportSize({width,height:width===618?665:900})
  await p.waitForTimeout(100)
  const result=await p.evaluate(()=>{
   const b=s=>document.querySelector(s).getBoundingClientRect(),a=b('.strategy-preview'),r=b('.records'),w=b('.workspace'),row=b('.studio .row b'),cell=b('.records th')
   return [w.width, w.height,a.width,r.width,r.y-a.y,r.bottom-a.bottom,row.x-a.x,cell.x-r.x+parseFloat(getComputedStyle(document.querySelector('.records th')).paddingLeft),document.documentElement.scrollWidth-innerWidth].map(Math.round)
  })
  console.log(mode,width,result.join(','))
  assert.equal(result[8],0)
  assert.ok(Math.abs(result[6]-result[7])<=1)
  if(result[0]>=1000)assert.ok(Math.abs(result[4])<=1 && Math.abs(result[5])<=1)
  assert.equal(await p.locator('.strategy-trend svg[role="img"]').isVisible(),result[0]>=1000)
  if(width===1280){
   if(width<1000)await p.evaluate(()=>window.scrollTo(0,document.body.scrollHeight))
   await p.waitForTimeout(200)
   await p.screenshot({path:out+mode+'-'+width+'.png',animations:'disabled',fullPage:false})
   await p.evaluate(()=>window.scrollTo(0,0))
  }
 }
 }
 const initial=calls.filter(c=>c.path.startsWith('/backtests')).length
 assert.equal(initial,2)
 const trend=p.locator('.strategy-trend')
 await trend.getByRole('button').press('Enter')
 await trend.locator('svg.chart').waitFor()
 assert.equal(await p.locator('.trend-source td:first-child').textContent(),'#269')
 assert.equal(calls.filter(c=>c.path.startsWith('/backtests')).length,initial)
 console.log('backtest calls before and after expanding',initial,initial)
 await trend.locator('a').click()
 await p.waitForURL('**/backtests/269')
 console.log('linked to #269')
 await p.goto('/strategies/95?version_id=109')
 await p.locator('.records tbody').waitFor()
 await p.addStyleTag({content:'.strategy-detail .source {font-size: 16px !important}'})
 await measure('large')
 assert.deepEqual(errors,[])
 }finally{await p.close()}
}
try{await sample(2);await sample(1)}finally{await browser.close()}
