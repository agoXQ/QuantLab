import { chromium } from 'playwright';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import assert from 'node:assert/strict';
const old = '/private/tmp/QuantLab-FE-show-market-overview-date-7e7b1b1-4-build/dist';
const next = resolve(process.env.WEB_DIST);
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
      if (p.endsWith('/markets/funds') || p.endsWith('/markets/funds/rankings')) {
        const date = '2026-12-28';
        const rows = sign => Array.from({length:13}, (_,i)=>({code:'BK'+i,name:(sign===1?'入':'出')+(i+1),pct_chg:1,net_amount:sign*(13-i)*1e8}));
        const {category,direction,page} = Object.fromEntries(url.searchParams);
        const data = p.endsWith('/markets/funds') ?
          {date,status:'complete',market:{net_amount:1e8},trend:[],groups:[{scope:'moneyflow_ind_dc',category:'行业',status:'complete',inflow:rows(1).slice(0,12),outflow:rows(-1).slice(0,12)}]} :
          {date,category,direction,page:+page,total:13,status:'complete',page_size:10,items:rows(direction==='inflow'?1:-1).slice((page-1)*10,page*10)};
        return route.fulfill({json:{code:0,data}});
      }
      const data = p.endsWith('/markets/overview') ? {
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
  await tab.locator('.ma-panel').getByRole('heading',{name:'市场宽度'}).waitFor();
  assert.equal(await tab.getByLabel('交易日',{exact:true}).inputValue(),'2026-12-28');
  await tab.getByRole('navigation',{name:'行情中心'}).getByRole('link',{name:'资金流向'}).click();
  const check=async (page,isNew)=>{
    const list=page.locator('.fund-rank-grid > section').first();
    await list.getByRole('link',{name:'入1',exact:true}).waitFor();
    assert.equal(await list.locator('header .market-muted').textContent(),isNew?'共 13 条':'前 12');
    if (isNew) {
      await list.getByRole('button',{name:'下一页'}).click();
      await list.getByRole('link',{name:'入13',exact:true}).waitFor();
    } else {
      assert.equal(await list.getByRole('link').count(),12);
    }
  };
  await check(tab,false);
  const fresh=await context.newPage();
  await fresh.goto(base+'/markets/funds');
  await check(fresh,true);
  await tab.reload();
  await check(tab,true);
  current=old;
  await fresh.reload();
  await check(fresh,false);
  assert.deepEqual(errors,[]);
  assert.deepEqual(js.map(([active,source])=>[active,source]),[['new','old'],['new','new'],['new','new'],['old','old']]);
  console.log(JSON.stringify({browser:browser.version(),oldTab:'pass',newTab:'pass',refresh:'pass',rollbackReload:'pass',js,errors}));
} finally { await browser.close(); }
