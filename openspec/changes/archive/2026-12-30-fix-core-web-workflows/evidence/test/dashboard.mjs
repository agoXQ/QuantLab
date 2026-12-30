import { createRequire } from 'node:module';
import { performance } from 'node:perf_hooks';
import assert from 'node:assert/strict';
import { test, before, after } from 'node:test';
const { chromium } = createRequire(process.cwd()+'/package.json')('playwright');
const baseURL=process.env.QUANTLAB_BROWSER_URL;
assert.match(baseURL,/^http:\/\/127\.0\.0\.1:\d+$/);
let browser;
before(async()=>{browser=await chromium.launch();});
after(async()=>browser?.close());
const frame = p => p.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(()=>r()))));
const round = n=>Math.round(n*10)/10;
test('24 guest cold /welcome',async t=>{
  const p = await browser.newPage({baseURL,viewport:{width:1366,height:768}});
  t.after(()=>p.close());
  const script=/\/assets\/index-[^/]+\.js$/;
  let count=0, requested, fetched, api=0;
  const held=Promise.withResolvers(), release=Promise.withResolvers();
  p.setDefaultTimeout(9000);
  await p.route('**/api/v1/**',r=>{api++;return r.fulfill({json:{code:0,data:{items:[]}}});});
  await p.route(script,async r=>{
    count++; requested=performance.now();held.resolve();await release.promise;await r.continue();
  });
  p.on('requestfinished',q=>{if(script.test(q.url()))fetched=performance.now();});
  const start=performance.now();
  try{
    await p.goto('/welcome',{waitUntil:'commit'});
    await held.promise;
    await p.locator('#root [role=status]').waitFor();
    assert.match(await p.locator('#root').innerText(),/QuantLab.*正在加载/);
    await new Promise(ok=>setTimeout(ok,210));
  }finally{release.resolve();}
  await p.getByRole('heading',{name:'练交易，验证策略'}).waitFor();
  await frame(p);
  const end=performance.now();
  assert.equal(count,1);
  assert.doesNotMatch(await p.locator('body').innerText(),/正在加载页面/);
  console.log(JSON.stringify({entryRequests:count,api,entryMs:round(fetched-requested),afterEntryMs:round(end-fetched),totalMs:round(end-start)}));
});
for(const [path,endpoint] of [['','overview'],['/funds','funds'],['/sectors','sectors'],['/etfs','etfs'],['?ranking=turnover','turnover'],['/stocks','securities']]){
  test('28 / 31 delayed dashboard '+endpoint,async t=>{
    const p=await browser.newPage({baseURL,viewport:{width:1366,height:768}});
    t.after(()=>p.close());
    p.setDefaultTimeout(8000);
    const arrived=Promise.withResolvers(), release=Promise.withResolvers();
    let queries=0;
    const issues=[];
    p.on('pageerror',e=>issues.push(e.message));
    await p.route('**/api/v1/**',async r=>{
      const u=new URL(r.request().url());
      const data={items:[],total:0,indices:[],groups:[],trend:[],breadth:null,active:[],page:1,page_size:20};
      if(u.pathname.endsWith('/'+endpoint)){
        queries++;arrived.resolve();
        await release.promise;
      }
      await r.fulfill({json:{code:0,data}});
    });
    const app=p.locator('.app-content');
    const wait=endpoint==='securities'?app.locator('.stock-sidebar .ant-skeleton').first():app.locator('.ant-skeleton').first();
    try{
      await p.goto('/markets'+path);
      await wait.waitFor();
      assert.ok(queries>0,endpoint+' not requested');
      await frame(p);
      const text=await app.innerText();
      assert.doesNotMatch(text,/暂无已同步交易日|暂无可用交易日|暂无符合|暂无市场快照|该交易日暂无|无匹配|暂无数据/);
      const day=p.getByLabel('交易日',{exact:true});
      if(await day.count()===1)assert.equal(await day.inputValue(),'');
    }finally{ release.resolve(); }
    await wait.waitFor({state:'hidden'});
    await frame(p);
    assert.deepEqual(issues,[]);
    assert.doesNotMatch(await app.innerText(),/页面资源加载失败|页面发生错误/);
    console.log(endpoint,'api',queries,'after', (await app.innerText()).trim().replace(/\s+/g,' ').slice(-98));
  });
}
