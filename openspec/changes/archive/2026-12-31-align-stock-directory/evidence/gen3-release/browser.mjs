// Read-only browser gate for stock-directory-c436ac7a-6be5dbe3-01. Private, fresh guest contexts.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {createInterface} from 'node:readline';
import {chromium} from '/private/tmp/ql-asd3-QuantLab-FE-align-stock-directory-6be5dbe3-test-10/node_modules/playwright/index.mjs';
const origin=process.env.BASE;
assert.ok(origin==='https://quantlab.wang' || /^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
const folder='/Users/agoxq/Documents/Project/QuantLab/openspec/changes/align-stock-directory/evidence/gen3-release/';
const digest = bytes => createHash('sha256').update(bytes).digest('hex');
function manifest(file, sha){
 const bytes=readFileSync(folder+file+'.sha256');
 assert.equal(digest(bytes),sha);
 return new Map(bytes.toString().trimEnd().split('\n').map(line=>['/'+line.slice(66),line.slice(0,64)]));
}
const previous=manifest('current','32610d430ced8df21ced87d7e1d24e0259b79b70fe41d10b6f97b70ed9041291');
const current=manifest('web','f10ff2843c3a9a8d73ad85950d58ef8073c955418829b95ad800d2f4d5770678');
const api = {
  strategies: '/api/v1/research/assets',
  community: '/api/v1/community/feed',
  etfs: '/api/v1/markets/etfs',
};
const mime = response => (response.headers()['content-type'] || '').split(';')[0].trim().toLowerCase();
const browser = await chromium.launch({ headless: true });
const errors = [];

async function tab(files, viewport={width:1366,height:768}) {
  const context = await browser.newContext({ baseURL: origin, viewport, serviceWorkers: 'block' });
  // Routing also disables the HTTP cache, so old lazy chunks must really be served after the switch.
  await context.route('**/*', route => {
    const request = route.request();
    const url = new URL(request.url());
    const publicRead = !url.pathname.startsWith('/api/') ||
      /^\/api\/v1\/markets\/(securities(\/\d{6})?|quotes\/\d{6}(\/history)?|bars)$/.test(url.pathname) || (Object.values(api).includes(url.pathname) &&
        (url.pathname !== api.strategies || url.searchParams.get('scope') === 'square'));
    if (url.origin === origin && request.method() === 'GET' && publicRead) return route.continue();
    errors.push('blocked ' + request.method() + ' ' + url.pathname);
    return route.abort();
  });
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  const logo='/QuantLab_logo.jpg';
  let recheck=0;
  async function verifyImage() {
    const imageReply=await page.request.get(logo,{maxRedirects:0,timeout:15000});
    assert.equal(imageReply.status(),200);
    assert.equal(mime(imageReply),'image/jpeg');
    const bytes=await imageReply.body();
    assert.equal(digest(bytes),files.get(logo));
    const dim=await page.evaluate(async src=>{
      const image=new Image();
      image.src=src;
      image.style.cssText='position:fixed;bottom:0;right:0;width:32px;height:32px;pointer-events:none';
      document.body.append(image);
      try {
        await image.decode();
        await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
        return [image.naturalWidth,image.naturalHeight,image.getBoundingClientRect().width];
      } finally {image.remove()}
    },logo);
    assert.ok(dim.every(v=>v>0));
    console.log('logo GET + MIME + SHA + rendered',bytes.length,dim.join('x'));
  }
  async function settleImages() {
    await page.waitForLoadState('networkidle');
    const visible=await page.locator('img[src="/QuantLab_logo.jpg"]:visible').evaluateAll(nodes=>Promise.all(nodes.map(async img=>{
      await img.decode();
      return img.naturalWidth>0 && img.naturalHeight>0 && img.complete && img.getBoundingClientRect().width>0;
    })));
    assert.ok(visible.every(Boolean),'visible brand image failed');
    const n=recheck;
    recheck=0;
    for(let i=0;i<n;i++)await verifyImage();
    assert.equal(recheck,0,'logo recheck cancelled');
  }
  const assets = new Map();
  const pending = [];
  let documents = 0;
  page.on('pageerror', e => errors.push('page error ' + e.name));
  page.on('console', msg => {
    if (msg.type() === 'error') errors.push('console error at ' + new URL(page.url()).pathname);
  });
  page.on('requestfailed', req => {
    const path=new URL(req.url()).pathname;
    if (req.failure()?.errorText==='net::ERR_ABORTED' && path.startsWith('/api/v1/markets/')) return;
    const reason=req.failure()?.errorText||'unknown';
    console.log('request failure',path,reason,'at',new URL(page.url()).pathname);
    if(path===logo && reason==='net::ERR_ABORTED' && req.method()==='GET') {recheck++;return}
    errors.push('request failed '+path+' '+reason);
  });
  page.on('response', response => {
    const path = new URL(response.url()).pathname;
    if (response.request().resourceType() === 'document') documents++;
    if (response.status() !== 200) errors.push(response.status() + ' ' + path);
    if(path===logo && mime(response)!=='image/jpeg') errors.push('unexpected logo MIME');
    if (!/\.(js|css)$/.test(path)) return;
    pending.push((async () => {
      const type = mime(response);
      assert.match(type, path.endsWith('.css') ? /^text\/css$/ : /^(application|text)\/(java|ecma)script$/, path);
      assert.equal(digest(await response.body()), files.get(path), path);
      assets.set(path, type);
    })().catch(e => errors.push(path + ' ' + e.message)));
  });
  async function verify(label) {
    await page.waitForLoadState('networkidle');
    await settleImages();
    if(label.startsWith('before')||label.startsWith('guest redirect')||label.startsWith('618')||label.startsWith('scoped'))await verifyImage();
    await Promise.all(pending);
    assert.deepEqual(errors, []);
    const entries = await page.locator('script[type=module][src],link[rel=stylesheet],link[rel=modulepreload]')
      .evaluateAll(nodes => nodes.map(n => new URL(n.src || n.href).pathname));
    const js = entries.find(path => /^\/assets\/index-.*\.js$/.test(path));
    const css = entries.find(path => /^\/assets\/index-.*\.css$/.test(path));
    assert.ok(js && css, 'missing entry JS or CSS');
    for (const path of entries) assert.ok(assets.has(path), 'unverified resource ' + path);
    console.log(label, js, assets.get(js), css, assets.get(css), 'verified assets', assets.size);
  }
  async function open(path, reload = false) {
    if(page.url().startsWith(origin)) await settleImages();
    const response = reload ? await page.reload() : await page.goto(path);
    assert.equal(response.status(), 200, path);
    assert.equal(mime(response), 'text/html', path);
    assert.equal(digest(await response.body()), files.get('/index.html'), path + ' index.html');
  }
  return { page, assets, open, verify, settleImages, documents: () => documents };
}

async function publicPage(t, path, endpoint, heading, navigate) {
  const [response] = await Promise.all([
    t.page.waitForResponse(r => new URL(r.url()).pathname === endpoint), navigate(),
  ]);
  assert.equal(response.status(), 200, endpoint);
  const result = await response.json();
  assert.equal(result.code, 0, endpoint);
  assert.ok(result.data, endpoint);
  await t.page.getByRole('heading', { name: heading, exact: true }).first().waitFor();
  assert.equal(new URL(t.page.url()).pathname, path.split('?')[0]);
  if (endpoint === api.strategies) {
    const requestedKind = new URL(path, origin).searchParams.get('kind') || 'all';
    assert.equal(new URL(response.url()).searchParams.get('kind'), requestedKind);
    assert.deepEqual(result.data.warnings || [], []);
    await t.page.locator('article.entry, .hub .ant-empty').first().waitFor();
  } else if (endpoint === api.community) {
    await t.page.getByRole('button', { name: '登录后发布' }).waitFor();
    await t.page.locator('.ant-list-item, .ant-empty').first().waitFor();
  } else {
    await t.page.getByRole('heading', { name: 'ETF 产品对比' }).waitFor();
    await t.page.locator('.ant-table-row, .ant-table-placeholder').first().waitFor();
  }
}

async function run() {

  const old = await tab(previous);
  await old.open('/welcome');
  await old.page.getByRole('heading', { name: '练交易，验证策略' }).waitFor();
  await old.verify('before /welcome');
  const seen = new Set(old.assets.keys());
  {
    const input = createInterface({ input: process.stdin, terminal: false });
    try {
      console.log('READY');
      const line = await input[Symbol.asyncIterator]().next();
      assert.ok(!line.done && line.value.trim() === 'CHECK', 'expected CHECK on stdin');
    } finally {
      input.close();
    }
  }

  const nav = old.page.getByRole('navigation', { name: '网站导航' });
  await publicPage(old, '/strategies', api.strategies, '策略研究',
    () => nav.getByRole('link', { name: '策略广场' }).click());
  await old.verify('old tab /strategies');
  const lazy = [...old.assets.keys()].find(path =>
    /^\/assets\/StrategyList-.*\.js$/.test(path) && !seen.has(path) && !current.has(path));
  assert.ok(lazy, 'no old-only lazy strategy bundle fetched on navigation');
  assert.equal(old.documents(), 1, 'old document was replaced');
  console.log('verified old lazy chunk', lazy, old.assets.get(lazy));

  const fresh=await tab(current);
  const p=fresh.page;
  const button=(p,name)=>p.getByRole('button',{name,exact:true});
  const links=p=>p.locator('.stock-links li a');
  const stock=p=>p.locator('.quote-identity span');
  const path=p=>new URL(p.url()).pathname;
  const read=async(p,query)=>{
    const res=await p.request.get('/api/v1/markets/securities?page=1&page_size=30'+query,{maxRedirects:0});
    assert.equal(res.status(),200);
    const json=await res.json();
    assert.equal(json.code,0);
    const q=new URLSearchParams(query);
    if(q.has('exchange')) {
      assert.equal(json.data.applied_exchange,q.get('exchange'));
      assert.ok(json.data.items.every(s=>s.exchange===q.get('exchange')));
    }
    return json.data.items.map(s=>s.stock_code);
  }
  const settled=async(p,code,date='')=>{
    await p.waitForURL(u=>u.pathname==='/markets/'+code && (u.searchParams.get('date')||'')===date);
    await stock(p).filter({hasText:code}).waitFor();
    await p.locator('.ql-pane').first().waitFor();
    await p.waitForLoadState('networkidle');
    assert.ok(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
    assert.deepEqual(errors,[]);
  };
  const list=async(p,codes)=>{
    await links(p).first().getByText(codes[0],{exact:true}).waitFor();
    await p.waitForLoadState('networkidle');
    const shown=await links(p).locator('small').allTextContents();
    assert.deepEqual(shown,codes.slice(0,shown.length));
    assert.ok(shown.length>=2);
    const rects=await links(p).evaluateAll(a=>a.map(el=>{const r=el.getBoundingClientRect();return [r.x,r.y]}));
    assert.ok(rects.every(([x,y],i)=>x===rects[0][0]&&(!i||y>rects[i-1][1])));
    return shown;
  };
  const universe=await read(p,'');
  await fresh.open('/markets/stocks');
  await settled(p,universe[0]);
  await list(p,universe);
  console.log('desktop first daily chart',universe[0]);
  const scope=async(name,code)=>{
    const rows=await read(p,'&exchange='+code);
    await p.locator('.stock-list-controls .ant-select').click();
    const options=p.locator('.ant-select-item-option-content:visible');
    await options.first().waitFor();
    assert.deepEqual(await options.allInnerTexts(),['全部股票','自选 0','上交所','深交所','北交所']);
    await options.getByText(name,{exact:true}).click();
    if (rows.length) await list(p,rows);
    else await p.getByText(name+'暂无股票').waitFor();
    assert.equal(path(p),'/markets/'+universe[0]);
    console.log(code,'first',rows[0]||'empty','chart retained');
  };
  await scope('北交所','BSE');
  await scope('上交所','SSE');
  await scope('深交所','SZSE');
  const filtered=await read(p,'&exchange=SZSE&keyword=002');
  const box=p.getByLabel('搜索股票',{exact:true});
  await box.fill('002');
  await p.waitForResponse(r=>new URL(r.url()).pathname.endsWith('/securities')&&new URL(r.url()).searchParams.get('keyword')==='002');
  const visible=await list(p,filtered);
  assert.equal(path(p),'/markets/'+universe[0]);
  assert.ok(filtered.length>visible.length);
  await links(p).last().click();
  await settled(p,visible.at(-1));
  await button(p,'下一只').click();
  await settled(p,filtered[visible.length]);
  await button(p,'上一只').click();
  await settled(p,visible.at(-1));
  await fresh.verify('scoped search, across pages and back');
  const mobile=await tab(current,{width:618,height:665});
  const m=mobile.page;
  const date='2026-12-14';
  await mobile.open('/markets/stocks?exchange=SZSE&q=002&date='+date);
  await settled(m,filtered[0],date);
  assert.equal(await m.locator('.stock-sidebar:visible').count(),0);
  await button(m,'股票列表').click();
  await list(m,filtered);
  await links(m).nth(1).click();
  await settled(m,filtered[1],date);
  await m.locator('.stock-sidebar:visible').waitFor({state:'hidden'});
  await mobile.open('detail',true);
  await settled(m,filtered[1],date);
  await mobile.verify('618x665 scoped first, drawer, date and reload');
  await fresh.open('/markets/stocks?view=watchlist');
  await p.getByText(/自选暂为空/).first().waitFor();
  await fresh.open('/markets/stocks');
  await settled(p,universe[0]);
  await links(p).nth(1).locator('..').getByRole('button',{name:/加入自选/}).click();
  await links(p).nth(1).locator('..').getByRole('button',{name:/移出自选/}).waitFor();
  assert.equal(path(p),'/markets/'+universe[0]);
  await fresh.open('/markets/stocks?view=watchlist');
  await settled(p,universe[1]);
  const pool=p.getByRole('link',{name:'用自选做公式选股'});
  await pool.click();
  const login=async(target)=>{
    await p.waitForURL(u=>u.pathname==='/login' && u.searchParams.get('next')===target);
    await p.locator('input[type=password]').first().waitFor();
    await fresh.verify('guest redirect '+target);
  };
  await login('/formulas/screener?pool=guest-watchlist');
  for (const target of ['/formulas','/trainings','/backtests','/workspace']) {
    await fresh.open(target);
    await login(target);
  }
  for(const [target,endpoint,heading] of [['/strategies',api.strategies,'策略研究'],['/community',api.community,'社区']]){
    for(const reload of [false,true]){
      await publicPage(fresh,target,endpoint,heading,()=>fresh.open(target,reload));
      await fresh.verify((reload?'refresh ':'direct ')+target);
    }
  }
  await Promise.all([old.settleImages(),fresh.settleImages(),mobile.settleImages()]);
  assert.deepEqual(errors,[]);
}
try{await run(); console.log('PASS anonymous old/new browser checks',origin)}
catch(e){console.error('FAIL',e.message,errors);process.exitCode=1}
finally{await browser.close();process.stdin.pause()}
