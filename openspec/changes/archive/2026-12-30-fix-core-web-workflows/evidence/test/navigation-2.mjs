// Run in the frontend test export against the build preview. Only local mock accounts and APIs.
import { createRequire } from 'node:module';
const { chromium } = createRequire(process.cwd()+'/package.json')('playwright');
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { performance } from 'node:perf_hooks';
const origin = process.env.QUANTLAB_BROWSER_URL;
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
let browser;
before(async () => { browser = await chromium.launch(); console.log('Chromium', browser.version()); });
after(async () => browser?.close());
const empty = {items: [], total: 0, warnings: [], next_cursor: ''};
const rows = name => ({ ...empty, items: [{id: 3, name, kind:'strategy', version:'1',version_id:5, updated_at:1760000000}], total: 1 });
const frame = p => p.evaluate(() => new Promise(ok => requestAnimationFrame(() => requestAnimationFrame(() => ok()))));
const round = n => Math.round(n * 10)/10;
async function fixture(t,width,height) {
  const p = await browser.newPage({baseURL:origin,viewport:{width,height},hasTouch:width<900, locale:'zh-CN'});
  p.setDefaultTimeout(10000);
  const errors = [], writes = [];
  p.on('pageerror', e => errors.push(e.message));
  await p.addInitScript(() => localStorage.setItem('quantlab-auth', JSON.stringify({
    state:{userId:72, accessToken:'fixture',isAuthenticated:true},version:0
  })));
  await p.route('**/api/v1/**',r=>{
    if (!['GET','HEAD'].includes(r.request().method())) writes.push(new URL(r.request().url()).pathname);
    return r.fulfill({json:{code:0,data:empty}});
  });
  t.after(async()=>{await p.close();assert.deepEqual(errors,[]);assert.deepEqual(writes,[]);});
  return p;
}
const main=p=>p.locator('.app-content');
const reply = (r,data) => r.fulfill({json:{code:0,data}});
const pause = () => new Promise(resolve=>setTimeout(resolve,210));
for(const [width,height] of [[360,800],[390,844],[768,1024],[851,800],[1366,768],[1440,900]]) {
  test('25 / 28 switch to strategy list '+width, async t=>{
    const p = await fixture(t,width,height);
    const phases = {};
    // Hold the response through the first observed data state, even between Playwright polls.
    const feedback = Promise.withResolvers();
    t.after(()=>feedback.resolve());
    let assets=0,chunks=0;
    const resource = /\/assets\/StrategyList-[^/]+\.js$/;
    const data = '**/api/v1/research/assets?*';
    await p.goto('/community');
    const publish = p.getByText('发布内容',{exact:true});
    await publish.waitFor();
    await p.route(resource,async r=>{
      chunks++;
      phases.chunkRequest=performance.now();
      await pause();
      await r.continue();
    });
    await p.route(data,async r=>{
      assets++;
      phases.apiRequest=performance.now();
      await Promise.all([pause(),feedback.promise]);
      await reply(r,rows('目标数据'));
    });
    p.on('requestfinished',q=>{
      if(resource.test(q.url())) phases.chunkReady=performance.now();
      if(q.url().includes('/research/assets?')) phases.apiReady=performance.now();
    });
    const nav=p.locator('.mobile-nav:visible [aria-label="策略中心"], .desktop-sidebar:visible .ant-menu-item:has-text("策略中心")').first();
    await nav.waitFor();
    if(width>=900) await nav.focus();
    const start=performance.now();
    if(width<900) await nav.tap(); else await nav.press('Enter');
    await p.waitForURL('**/strategies');
    await main(p).getByText(/正在加载.*策略/).first().waitFor();
    phases.fallback=performance.now();
    assert.ok(!await publish.isVisible());
    assert.ok(await p.locator('.mobile-nav:visible [aria-current="page"][aria-label="策略中心"], .desktop-sidebar:visible .ant-menu-item-selected:has-text("策略中心")').count());
    await main(p).getByText('正在加载列表…').first().waitFor();
    assert.ok(assets>0);
    console.log('loading observed before releasing API',width,await main(p).getByText('正在加载列表…').first().innerText());
    phases.skeleton=performance.now();
    feedback.resolve();
    assert.doesNotMatch(await main(p).innerText(), /暂无匹配|未找到|加载失败/);
    await p.getByText('目标数据').first().waitFor();
    await frame(p);
    phases.rendered=performance.now();
    assert.equal(chunks,1);assert.equal(assets,1);
    assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth>innerWidth+1),false);
    assert.equal(await publish.isVisible(),false);
    assert.doesNotMatch(await main(p).innerText(),/正在加载/);
    console.log(JSON.stringify({width,height,chunks,assets,chunkMs:round(phases.chunkReady-phases.chunkRequest),apiMs:round(phases.apiReady-phases.apiRequest),renderObservedMs:round(phases.rendered-phases.apiReady),totalMs:round(phases.rendered-start),method:width<900?'tap':'Enter'}));
  });
}
for (const kind of ['empty','cached']) test('29 / 30 return timing '+kind,async t=>{
  const p=await fixture(t,1366,768);
  let requests=0, started,finished;
  p.on('requestfinished',q=>{ if(q.url().includes('/research/assets?')) finished=performance.now(); });
  await p.route('**/api/v1/research/assets?*',async r=>{
    started=performance.now();
    requests++;
    if(requests===1) return reply(r,kind==='empty'?empty:rows('上次的A'));
    await pause();
    return reply(r,rows('本次的B'));
  });
  await p.goto('/strategies?tab=mine');
  await p.getByText(kind==='empty'?'暂无匹配的策略':'上次的A').first().waitFor();
  await p.locator('.desktop-sidebar').getByText('社区',{exact:true}).click();
  await p.getByText('发布内容',{exact:true}).waitFor();
  const start=performance.now();
  await p.goBack();
  await main(p).getByText(kind==='empty'?/正在加载列表/:/正在更新.*上次/).first().waitFor();
  const body=await main(p).innerText();
  assert.doesNotMatch(body,/暂无匹配/);
  if(kind==='cached') assert.match(body,/上次的A/);
  await p.getByText('本次的B').first().waitFor();
  await frame(p);
  const end=performance.now();
  assert.doesNotMatch(await main(p).innerText(),/上次的A|正在更新|正在加载列表/);
  assert.equal(requests,2);
  console.log(JSON.stringify({kind,requests,apiMs:round(finished-started),renderObservedMs:round(end-finished),totalMs:round(end-start)}));
});
test('32 original mine fails after switching to square',async t=>{
  const p=await fixture(t,851,800);
  const waiting=Promise.withResolvers(), stop=Promise.withResolvers();
  await p.route('**/api/v1/research/assets?*',async r=>{
    if(new URL(r.request().url()).searchParams.get('scope')==='mine'){
      waiting.resolve();
      await stop.promise;
      return r.fulfill({status:503,json:{message:'expired'}});
    }
    return reply(r,rows('广场数据B'));
  });
  await p.goto('/strategies?tab=mine');
  await waiting.promise;
  const done=p.waitForResponse(q=>q.url().includes('scope=mine'));
  try{
    await p.getByRole('tab',{name:'策略广场'}).click();
    await p.getByText('广场数据B').first().waitFor();
  }finally{stop.resolve();}
  assert.equal((await done).status(),503);
  await frame(p);
  assert.equal(await p.getByRole('tab',{selected:true}).innerText(),'策略广场');
  assert.match(await main(p).innerText(),/广场数据B/);
  assert.doesNotMatch(await p.locator('body').innerText(),/加载失败|更新失败|expired/);
});
