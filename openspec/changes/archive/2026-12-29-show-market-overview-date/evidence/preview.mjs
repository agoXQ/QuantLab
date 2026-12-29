import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { preview } from 'vite';
const server = await preview({configFile:false,preview:{host:'127.0.0.1',port:0}});
const base = 'http://127.0.0.1:' + server.httpServer.address().port;
const browser = await chromium.launch();
console.log('Chromium', browser.version());
try {
  for (const [width, height] of [[656,665],[1280,900],[360,780]]) {
    const page = await browser.newPage({viewport:{width,height},locale:'zh-CN',timezoneId:'Asia/Shanghai'});
    const errors = [];
    const requests = [];
    page.on('pageerror', e=>errors.push(e.message));
    page.setDefaultTimeout(10000);
    await page.addInitScript(()=>localStorage.setItem('quantlab-auth', JSON.stringify({
      state:{accessToken:'fixture',refreshToken:'fixture',userId:71,isAuthenticated:true},version:0
    })));
    const latest = '2026-12-28';
    await page.route('**/*',route => {
      const u=new URL(route.request().url());
      if (u.origin!==base) return route.abort();
      if (!u.pathname.startsWith('/api/')) return route.continue();
      let data={items:[],total:0};
      if (u.pathname.endsWith('/markets/overview')) {
        requests.push(u.search);
        data={
          date:u.searchParams.get('date') || latest,
          updated_at:'2026-12-29T01:30:00+08:00',status:'ready',active:[],
          indices:[['000001.SH',3553.67,-0.11],['000300.SH',3899.96,-0.07],['399001.SZ',10274.88,-0.34],['399006.SZ',2194.40,0.23]].map(([code,close,pct_chg])=>({code,close,pct_chg})),
          breadth:{stock_count:5575,up_count:2030,down_count:3355,flat_count:190,unclassified_count:0,amount_yuan:null},
        };
      }
      if (u.pathname.endsWith('/markets/breadth')) data={date:route.request().postDataJSON().date,summary:[],series:[],benchmarks:{}};
      return route.fulfill({json:{code:0,data}});
    });
    await page.goto(base+'/markets');
    const input=page.getByLabel('交易日',{exact:true});
    await page.getByText('2026-12-28 收盘 · 更新于 12/29 01:30').waitFor();
    await page.waitForLoadState('networkidle');
    assert.equal(await input.inputValue(),latest);
    assert.deepEqual(requests,['']);
    assert.equal(new URL(page.url()).search,'');
    const [bounds,overflow]=await input.evaluate(el=>[el.getBoundingClientRect().toJSON(),document.documentElement.scrollWidth-innerWidth]);
    assert.ok(bounds.x>=0 && bounds.right <= width && !overflow);
    console.log(width,await input.inputValue(),'overflows by',overflow,'px');
    if (width===656) await page.screenshot({path:'market-656.png'});
    else await page.locator('.market-heading').screenshot({path:'heading-'+width+'.png'});
    await input.fill('2026-12-25');
    await page.getByText(/2026-12-25 收盘 · 更新于/).waitFor();
    assert.equal(await input.inputValue(),'2026-12-25');
    await page.getByRole('button',{name:'最新收盘'}).click();
    await page.getByText(/2026-12-28 收盘 · 更新于/).waitFor();
    assert.equal(await input.inputValue(),latest);
    assert.deepEqual(errors,[]);
    console.log('Manual selection and reset passed at',width);
    await page.close();
  }
} finally {
  await browser.close();
  await server.close();
}
