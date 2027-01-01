import {createRequire} from 'node:module';
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
const out=fileURLToPath(new URL('.',import.meta.url));
const browser=await chromium.launch();
const baseURL='http://127.0.0.1:5281';
const sid=95;
const name='缩量减亏 V04 · 日收益波动至少2%'
const jobs=[269,255,243,231].map((id,i)=>({id,user_id:41,strategy_id:sid,version_id:109,start_date:['2025-12-26','2025-01-01','2023-01-01','2021-01-01'][i],end_date:['2026-12-25','2025-12-31','2024-12-31','2022-12-31'][i],status:i===1?'FAILED':'COMPLETED',finished_at:id+1000}))
const summaries=jobs.map((j,i)=>({...j,job_id:j.id,has_report:i!==1,total_return:[.2788,null,.1352,-.0714][i],max_drawdown:.2885,sharpe_ratio:.93,spark:[1,1.006,1.04,1.07,1.09,1.05,1.06,1.13,1.17,1.23,1.28,1.27,1.31,1.25,1.32,1.35,1.29,1.30,1.33,1.29,1.34,1.32,1.39,1.36,1.32,1.31,1.30,1.25,1.28,1.27,1.2788]}))
const strategy={id:sid,author_id:41,title:name,description:'示意',status:2,visibility:2,current_version_id:109}
const version={strategy_id:sid,id:109,version_no:'v1',formula_text:'',buy_rule:'CROSS(C,MA(C,5))',sell_rule:'C<MA(C,20)',can_view_formula:true,can_execute_strategy:true,created_at:1798329600,formula_profile:'tdx_daily_v1'}
const size=[375,550,618,768,1024,1100,1280,1440,1920]
const root=process.cwd()+'/dist'
console.log(browser.version())
async function sample(stress){
 const versions=[3,2,1].map(n=>({...version,version_no:'v'+n,id:106+n,created_at:version.created_at-(3-n)*604800,
  formula_text:stress?Array(1000).fill(n===3?'CLOSE < MA(CLOSE,10)':'OPEN > REF(OPEN,5)').join(' AND '):
  'MA(AMOUNT,20) > 30000000 AND CLOSE > MA(CLOSE,'+(n===3?10:5)+') AND STD(CLOSE/REF(CLOSE,1)-1,20) >= 0.02',
  ranking_rule:n===3?'CLOSE / REF(CLOSE,20)':'',risk_rule:n===2?'CLOSE < REF(CLOSE,1) * 0.93':'',position_rule:'',rebalance_rule:'',
  trading_plan:{version:2,entry_mode:'signal',exit_mode:'clear',buy_steps:[{ratio:1}],position_mode:'equal',max_positions:n===2?8:5,rebalance:'rotate',period:'weekly'}
 }))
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
 return r.fulfill({json:{code:0,data}});
 });

 try{

 await p.goto('/strategies/95?version_id=109')
 await p.getByRole('cell',{name:'#269',exact:true}).waitFor()
 await p.evaluate(()=>document.fonts.ready)
 const open=p.getByRole('button',{name:'公式对比',exact:true})
 const panel=p.locator('.formula-diff')
 await open.waitFor()
 assert.equal(await panel.count(),0)
 const n=calls.length
 const time=async el=>el.evaluate(async e=>{
 const t=performance.now()
 e.click()
 await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)))
 return Math.round(performance.now()-t)
 })
 await p.evaluate(()=>{window.durations=[]; new PerformanceObserver(e=>window.durations.push(...e.getEntries().map(x=>x.duration))).observe({type:'longtask'})})
 const start=await time(open)
 await panel.waitFor()
 assert.match(await panel.innerText(),/共 4 项变化/)
 if(stress)await panel.getByText('长公式按段显示').waitFor()
 const swaps=[]
 for(let i=0;i<4;i++)swaps.push(await time(p.getByRole('button',{name:'交换版本'})))
 await time(open)
 const reopen=await time(open)
 console.log({stress,openMs:start,swapMs:swaps,reopenMs:reopen,nodes:await panel.locator('*').count(),requests:calls.length-n,longTasks:await p.evaluate(()=>window.durations)})
 assert.equal(calls.length,n)
 if(!stress)for(const width of size){
 await p.setViewportSize({width,height:width===618?665:960})
 await p.waitForTimeout(120)
 const result=await p.evaluate(()=>[document.documentElement.scrollWidth-innerWidth,document.querySelector('.formula-diff').clientWidth,getComputedStyle(document.querySelector('.diff-columns')).gridTemplateColumns])
 console.log('width, horizontal overflow, panel, columns',width,...result)
 assert.equal(result[0],0)
 if([375,618,1280,1440].includes(width)){
   // Fit the complete region between the site's fixed top and bottom navigation for the cropped review image.
   await p.setViewportSize({width,height:1800})
   await p.evaluate(()=>scrollTo(0,0))
   await p.locator('.comparison').screenshot({path:out+'comparison-'+width+'.png',animations:'disabled'})
 }
 }
 assert.deepEqual(errors,[])
 }finally{await p.close()}
}
try{await sample(false);await sample(true)}finally{await browser.close()}

