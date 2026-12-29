import { chromium } from 'playwright';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import assert from 'node:assert/strict';
const old = process.env.OLD_WEB_DIST;
assert.ok(old);
const next = resolve('dist');
const browser = await chromium.launch();
const base = 'https://preview.test';
try {
  const context = await browser.newContext({viewport:{width:1280,height:900},locale:'zh-CN',serviceWorkers:'block'});
  context.setDefaultTimeout(8000);
  let current = old;
  const js = [], errors = [];
  context.on('page', page => page.on('pageerror', err => errors.push(err.message)));
  await context.route('**/*', route => {
    const url = new URL(route.request().url());
    if (url.origin !== base) return route.abort();
    const p = url.pathname;
    if (p.startsWith('/api/')) {
      if (p.endsWith('/markets/funds')) assert.ok(!url.searchParams.has('date'));
      const data = p.endsWith('/markets/funds') ? {date:'2026-12-25',groups:[],trend:[]} : p.endsWith('/markets/overview') ? {
        date:url.searchParams.get('date')||'2026-12-28', indices:[],active:[],
        breadth:{stock_count:2,up_count:1,flat_count:0,down_count:1,amount_yuan:10},
      } : p.endsWith('/markets/breadth') ? {date:'2026-12-28',summary:[],series:[],benchmarks:{}} : {items:[],total:0};
      return route.fulfill({json:{code:0,data}});
    }
    const file = route.request().isNavigationRequest()?'/index.html':p;
    if (!/^\/[A-Za-z0-9._/-]+$/.test(file) || file.includes('..')) return route.abort();
    let from = current;
    let body;
    try { body=readFileSync(current+file); } catch {
      if (current !== next || !file.startsWith('/assets/')) return route.fulfill({status:404});
      from=old;
      try { body=readFileSync(old+file); } catch { return route.fulfill({status:404}); }
    }
    if (/\/MarketCenter-.*\.js$/.test(file)) js.push([current===old?'old':'new',from===old?'old':'new',file]);
    const mime={html:'text/html',js:'application/javascript',css:'text/css',jpg:'image/jpeg',svg:'image/svg+xml'};
    return route.fulfill({body,contentType:mime[file.split('.').pop()]||'application/octet-stream'});
  });
  const tab=await context.newPage();
  await tab.goto(base+'/learn');
  const go=tab.getByRole('navigation',{name:'网站导航'}).getByRole('link',{name:'行情中心'});
  await go.waitFor();
  assert.deepEqual(js,[]);
  current=next;
  await go.click();
  const check=async (page,expected)=>{
    await page.locator('.market-panel').filter({hasText:'市场涨跌分布'}).getByText('2026-12-28 收盘').waitFor();
    assert.equal(await page.getByLabel('交易日',{exact:true}).inputValue(),expected);
    assert.equal(new URL(page.url()).search,'');
  };
  await check(tab,'2026-12-28');
  await tab.getByRole('navigation',{name:'行情中心'}).getByText('资金流向').click();
  const checkFunds=async(page,expected)=>{
    await page.getByText('2026-12-25 收盘',{exact:true}).waitFor();
    assert.equal(await page.getByLabel('交易日',{exact:true}).inputValue(),expected);
    assert.equal(new URL(page.url()).search,'');
  };
  await checkFunds(tab,'2026-12-25');
  const fresh=await context.newPage();
  await fresh.goto(base+'/markets/funds');
  await checkFunds(fresh,'2026-12-25');
  await tab.reload();
  await checkFunds(tab,'2026-12-25');
  current=old;
  await fresh.reload();
  await checkFunds(fresh,'2026-12-25');
  assert.deepEqual(errors,[]);
  assert.deepEqual(js.map(([active,source])=>[active,source]),[['new','old'],['new','new'],['new','new'],['old','old']]);
  console.log(JSON.stringify({browser:browser.version(),oldTab:'pass',newTab:'pass',refresh:'pass',rollbackReload:'pass',js,errors}));
} finally { await browser.close(); }
