import {createRequire} from 'node:module';
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
const out=fileURLToPath(new URL('.',import.meta.url));
const browser=await chromium.launch();
const baseURL='https://quantlab.wang';
const sid=95;
const code='CLOSE > MA(CLOSE,20) AND VOL > MA(VOL,5)';
const long=Array(20).fill('CLOSE>REF(CLOSE,1)').join(' AND ');
const name='缩量减亏 V04 · 日收益波动至少2%';
const versions=[{id:134,formula_text:code,ranking_rule:'CLOSE/REF(CLOSE,10)',buy_rule:'CROSS(MA(C,5),MA(C,10))',sell_rule:'C<MA(C,10)',position_rule:'0.25',rebalance_rule:'MONTH<>REF(MONTH,1)',risk_rule:'C<REF(C,1)*0.92'},
{id:86,formula_text:long},{id:53,formula_text:'SECRET_TEST',buy_rule:'HIDDEN_PLAN',can_view_formula:false,can_execute_strategy:false}].map((item,i)=>({strategy_id:sid,version_no:'v'+(3-i),created_at:1798329600-86400*i,formula_profile:'tdx_daily_v1',can_view_formula:true,can_execute_strategy:true,...item}));
const jobs=[{id:410,version_id:134,status:'COMPLETED'},{id:400,version_id:86,status:'SUCCESS'},{id:399,version_id:86,status:'RUNNING'}].map(j=>({...j,user_id:41,strategy_id:sid,start_date:'2025-01-02',end_date:'2026-12-20',finished_at:1000+j.id}));
const summaries=jobs.slice(0,2).map((j,i)=>({...j,job_id:j.id,has_report:true,total_return:i?-.0723:.2788,max_drawdown:i?.095:.2885,sharpe_ratio:i?-.43:.93,spark:i?[4,1,3,2,1]:[1,4,2,3,5]}));
const strategy={id:sid,author_id:41,title:name,description:'趋势测试',status:2,visibility:2,current_version_id:134};
let bad=0;
console.log('Chromium',browser.version());
async function scenario(label,f,user=41){
 const p=await browser.newPage({baseURL,viewport:{width:1280,height:760}});
 const calls=[],errors=[];
 p.on('pageerror',e=>errors.push(e.message));p.setDefaultTimeout(25000);
 if(user)await p.addInitScript(user=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:user,accessToken:'offline',refreshToken:'offline',isAuthenticated:true},version:0})),user);
 await p.route('**/*',async r=>{
 const req=r.request(),u=new URL(req.url());
 if(u.origin!==baseURL)return r.abort();
 if(!u.pathname.startsWith('/api/'))return req.method()==='GET'?r.continue():r.abort();
 const path=u.pathname.slice(7);
 calls.push({path,method:req.method(),query:u.search});
 let data={items:[]};
 if(path==='/users/me')data={user:{id:user,username:'fixture'}};
 if(path==='/strategies/95')data={strategy};
 if(path==='/strategies/95/versions')data={items:versions};
 if(path.startsWith('/strategies/versions/'))data={version:versions.find(v=>v.id===Number(path.split('/').at(-1)))};
 if(path==='/strategies/plan-support')data={version:2};
 if(path==='/formulas/functions')data={functions:[],formula_profile:'tdx_daily_v1'};
 if(path==='/formulas/validate')data={valid:true,formula_profile:'tdx_daily_v1'};
 if(path==='/research/assets')data={items:[{id:sid,name,kind:'strategy',version_id:134,version:'v3',published:true,summary:summaries[0]}],warnings:[],total:1};
 if(path==='/backtests'){
 const vid=Number(u.searchParams.get('version_id'));
 data={items:jobs.filter(j=>!vid||j.version_id===vid),summaries};
 }
 return r.fulfill({json:{code:0,data}});
 });
 const btn=name=>p.getByRole('button',{name,exact:true});
 try{
 await f(p,btn,calls);
 assert(!calls.some(c=>c.path.includes('signals')||c.path.includes('/trainings/records')));
 assert.deepEqual(calls.filter(c=>c.method!=='GET'&&!['/admin/sql/access','/formulas/validate'].includes(c.path)),[]);
 assert.deepEqual(errors,[]);
 console.log('PASS',label, JSON.stringify(calls.filter(c=>c.path==='/backtests').map(x=>x.query)));
 }catch(e){bad++;console.error('FAIL',label,e.message,(await p.locator('body').innerText()).slice(0,420));}
 finally{await p.close()}
}
try{
await scenario('AC01-03 history edit stays on latest',async(p,b)=>{
 await p.goto('/strategies');
 const card=p.locator('.single-strategy');
 await card.getByText('27.88%').waitFor();
 const curve=card.locator('polyline');
 const before=await curve.getAttribute('points');
 await b('切换版本').click();await p.getByRole('menuitem',{name:/^v2/}).click();
 await card.getByText('-7.23%').waitFor();
 assert.notEqual(await curve.getAttribute('points'),before);
 assert.match(await card.innerText(),/当前为 v3/);assert.match(await card.innerText(),/-9.50%/);assert.match(await card.innerText(),/-0.43/);
 for(const width of [375,618,1280]){
 await p.setViewportSize({width,height:665});
 const rects=await card.locator('.flow button').evaluateAll(bs=>bs.map(b=>[b.clientWidth>=b.scrollWidth,b.offsetHeight,getComputedStyle(b).borderColor]));
 assert.equal(rects.length,5);
 assert(rects.every(([fits,h])=>fits&&h>=44),JSON.stringify(rects));
 assert.equal(rects[0][2],rects[2][2]);assert.equal(rects[0][2],rects[3][2]);
 }
 await card.getByText('编辑最新版').click();await p.waitForURL('**/strategies/95/edit');
 await p.waitForFunction(code=>[...document.querySelectorAll('.cm-content')].some(e=>e.textContent===code),code);
});
await scenario('AC03,05,06,07 links, rule order and old URL',async(p,b,calls)=>{
 await p.goto('/strategies/95?signal_batch=8#signal-tracking');
 const preview=p.locator('.strategy-preview');
 await preview.getByText('试算选股').waitFor();await p.locator('.records tbody tr').last().waitFor();
 assert.equal(await p.locator('.records tbody tr').count(),3);
 const tabs=preview.locator('nav button');
 const fields=['formula_text','ranking_rule','buy_rule','sell_rule','position_rule','rebalance_rule','risk_rule'];
 assert.equal(await tabs.count(),7);
 for(let i=0;i<7;i++){
 await tabs.nth(i).click();
 assert.equal(await preview.locator('.studio').count(),1);
 assert.equal(await preview.locator('.source code').textContent(),versions[0][fields[i]]);
 }
 await p.setViewportSize({width:375,height:720});
 await b('切换到 v2').click();await p.locator('.records .context').getByText('v2').waitFor();
 await p.locator('.records').getByText('#400').waitFor();
 assert.equal(await p.locator('.records tbody tr').count(),2);
 assert.equal(await tabs.first().getAttribute('aria-pressed'),'true');
 assert.equal(await preview.locator('code').textContent(),long);
 assert(await preview.locator('.source').evaluate(e=>e.scrollWidth<=e.clientWidth));
 assert.equal(await preview.getByRole('link').getAttribute('href'),'/formulas/sandbox?version_id=86');
 assert(!calls.some(c=>c.path.includes('/forward')));
 await p.screenshot({path:out+'author-history.png',animations:'disabled'});
 await b('开启模拟盘').click();await p.waitForURL('**/forward/new?strategy=95&version=86');
});
await scenario('AC03,05 denied execution and no disclosure',async(p,b)=>{
 await p.goto('/strategies/95?version_id=53');
 await p.getByText(/暂无权限查看/).waitFor();
 assert.doesNotMatch(await p.locator('body').innerText(),/SECRET_TEST|HIDDEN_PLAN|试算选股/);
 for(const name of ['选股','选股训练','开启模拟盘'])assert(await b(name).isDisabled());
 assert(await p.locator('.actions .primary').isDisabled());
 await b('v1 操作').click();
 for(const name of ['选股','训练','回测'])assert(await p.getByRole('menuitem',{name,exact:true}).isDisabled());
});
await scenario('AC01,04 non-owner',async(p,b)=>{
 await p.goto('/strategies/95?version_id=86');
 await b('复制到我的策略').first().waitFor();
 for(const label of ['编辑最新版','编辑','分享','开启模拟盘'])assert.equal(await b(label).count(),0);
 await p.locator('.records').getByText('暂无关联回测').waitFor();
 assert.equal(await p.locator('.comparison').getByText('27.88%').count(),0);
},42);
await scenario('AC01 guest square',async(p,b)=>{
 await p.goto('/strategies?tab=square');
 await p.locator('article.entry').first().waitFor();
 assert.equal(await p.locator('article.entry').getByRole('button',{name:/分享|切换版本|编辑/}).count(),0)
},0);
await scenario('AC03,07 open the selected backtest',async(p,b)=>{
 await p.goto('/strategies/95?version_id=86');
 const row=p.locator('.records tr').filter({hasText:'#400'});
 await row.getByRole('link',{name:'详情'}).click();
 await p.waitForURL('**/backtests/400');
});
}finally{await browser.close()}
if(bad)process.exitCode=1;

