import { createRequire } from 'node:module';
import assert from 'node:assert/strict';
import { test,before,after } from 'node:test';
const { chromium } = createRequire(process.cwd()+'/package.json')('playwright');
const baseURL = process.env.QUANTLAB_BROWSER_URL;
assert.match(baseURL,/^http:\/\/127\.0\.0\.1:\d+$/);
const slow = () => new Promise(ok=>setTimeout(ok,210));
let browser;
before(async()=>{browser=await chromium.launch();});
after(async()=>browser?.close());
for(const width of [360,390,768,851,1366,1440])test('25 / 28 frame sampling '+width,async t=>{
  const p=await browser.newPage({baseURL,viewport:{width,height:800},hasTouch:width<900});
  p.setDefaultTimeout(6500);
  t.after(()=>p.close());
  await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:72,accessToken:'test',isAuthenticated:true},version:0})));
  await p.route('**/api/v1/**',async r=>{
    const data={items:[],total:0,warnings:[],next_cursor:''};
    if(r.request().url().includes('/research/assets?')){
      await slow();
      data.items=[{kind:'strategy',id:12,name:'目标数据',version:'1',version_id:1,updated_at:1760000000}];data.total=1;
    }
    await r.fulfill({json:{code:0,data}});
  });
  await p.route(/\/assets\/StrategyList-[^/]+\.js$/,async r=>{await slow();await r.continue();});
  await p.goto('/community');
  await p.getByText('发布内容',{exact:true}).waitFor();
  await p.evaluate(()=>{
    const start=performance.now();window.states=[];
    function record(){
      if(location.pathname==='/strategies'){
        const el=document.querySelector('.app-content'), text=el?.innerText||'';
        const label=text.includes('发布内容')?'old':text.includes('暂无匹配')?'empty':text.includes('目标数据')?'ready':text.includes('正在加载列表')?'data':text.includes('正在加载策略')?'chunk':'other';
        if(window.states.at(-1)?.[0]!==label) window.states.push([label,Math.round(performance.now()-start)]);
        if(label==='ready') return;
      }
      requestAnimationFrame(record);
    }
    requestAnimationFrame(record);
  });
  if(width<900) await p.locator('.mobile-nav [aria-label="策略中心"]').tap();
  else await p.locator('.desktop-sidebar .ant-menu-item:has-text("策略中心")').press('Enter');
  await p.getByText('目标数据').first().waitFor();
  await p.evaluate(()=>new Promise(ok=>requestAnimationFrame(()=>requestAnimationFrame(()=>ok()))));
  const phases=await p.evaluate(()=>window.states);
  console.log(width,JSON.stringify(phases));
  const states=phases.map(([x])=>x);
  assert.equal(states.at(-1),'ready');assert.ok(states.includes('chunk'));
  assert.ok(states.every(x=>['ready','data','chunk'].includes(x)));
});
test('28 / 31 ETF pending, unavailable, then recovery with date', async t=>{
  const p=await browser.newPage({baseURL,viewport:{width:851,height:800}});
  t.after(()=>p.close());
  p.setDefaultTimeout(9000);
  const release=Promise.withResolvers();
  let ok=false;
  const queries=[];
  await p.route('**/api/v1/**',async r=>{
    const u=new URL(r.request().url());
    if(!u.pathname.endsWith('/markets/etfs'))return r.fulfill({json:{code:0,data:{items:[]}}});
    queries.push(u.search);
    await release.promise;
    if(!ok)return r.fulfill({status:503,json:{message:'unavailable'}});
    return r.fulfill({json:{code:0,data:{date:'2026-12-22',items:[],indices:[]}}});
  });
  await p.goto('/markets/etfs?index=000300.SH');
  const main=p.locator('.public-main');
  const proof=async name=>{
    assert.doesNotMatch(await main.innerText(),/暂无已同步交易日/);
    await p.screenshot({path:process.env.SHOTS+'/etf-'+name+'.png',animations:'disabled'});
  };
  try{
    await p.getByText('正在加载行情数据…').waitFor();
    await proof('waiting');
  }finally{release.resolve();}
  await p.getByText('行情数据加载失败').waitFor();
  await proof('failed');
  ok=true;
  await p.getByRole('button',{name:/重\s*试/}).first().click();
  await p.getByText('2026-12-22 收盘',{exact:true}).waitFor();
  assert.equal(await p.getByLabel('交易日',{exact:true}).inputValue(),'2026-12-22');
  assert.equal(new Set(queries).size,1);assert.ok(queries[0].includes('000300.SH'));
  console.log('same index after retry',queries);
  await proof('recovered');
});
