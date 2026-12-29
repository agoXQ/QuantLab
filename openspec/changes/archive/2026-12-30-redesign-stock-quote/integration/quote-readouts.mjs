// Usage: node quote-readouts.mjs <test export> <build export> <evidence directory>
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';
import { join, extname } from 'node:path';
const [test, build, out] = process.argv.slice(2);
const { chromium } = createRequire(join(test, 'package.json'))('playwright');
const dates = ['2026-12-22','2026-12-23','2026-12-24','2026-12-25','2026-12-28'];
const code = '600693.SH';
const stock = {stock_code:'600693', stock_name:'东百集团', exchange:'SSE'};
const days = [];
for (let i=0; days.length<100; i++) {
  const d = new Date(Date.parse(dates.at(-1))-i*86400000);
  if (d.getUTCDay() % 6 === 0) continue;
  const open = 7.85+Math.sin(i/7)*.5+Math.sin(i*2.6)*.11;
  const close = open+Math.cos(i*1.7)*.13;
  days.unshift({code,trade_date:d.toISOString().slice(0,10),open,close,high:open+.16,low:open-.17,volume:13800000+i%8*2000000,amount:121000000});
}
let seed = 403;
const rand = () => (seed=seed*16807%2147483647)/2147483647;
let price = 7.65;
const series = dates.map((date,index)=>{
  const pre_close = price;
  const items = Array.from({length:240},(_,i)=>{
    const mins = i<120 ? 571+i : 781+i-120;
    const time = String(Math.floor(mins/60)).padStart(2,'0')+':'+String(mins%60).padStart(2,'0');
    price = Math.round(100*(price+(rand()-.5)*.04+[.0005,.0009,-.001,.001,-.0004][index]))/100;
    const volume = Math.round((.3+rand())*(600+4000*Math.exp(-i/18)+1500*Math.exp(-(239-i)/14)))*100;
    return {time,price,volume,amount:price*volume};
  });
  return {date,code,pre_close,items};
});
const browser = await chromium.launch();
try {
  const p = await browser.newPage({viewport:{width:656,height:665},hasTouch:true});
  const errors=[], requests=[];
  p.on('pageerror',e=>errors.push(String(e)));
  await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({version:0,state:{accessToken:'fixture',userId:1,isAuthenticated:true}})));
  await p.route('**/*',async r=>{
    const u=new URL(r.request().url());
    if (u.hostname!=='quote.test') return r.abort();
    const path=u.pathname;
    const answer=data=>r.fulfill({json:{code:0,data}});
    if (path.endsWith('/securities')) return answer({items:[stock],page:1,page_size:+u.searchParams.get('page_size'),total:1,location:{status:'found',position:1,anchor_position:1}});
    if (path.endsWith('/securities/600693')) return answer({security:stock});
    if (path.endsWith('/history')) return answer({items:days,source:'daoshare',chart_ready:true,version:'12'});
    if (path.endsWith('/intraday-sessions')) return answer({code,as_of:dates.at(-1),server_time:'2026-12-28T15:01:00+08:00',days:dates.map(date=>({date,suspended:false}))});
    if (path.endsWith('/intraday')) {
      const date=u.searchParams.get('date');
      requests.push(date);
      return answer(series.find(d=>d.date===date));
    }
    if (path.startsWith('/api/')) return answer({items:[]});
    const file=path.startsWith('/markets/')?'index.html':path.slice(1);
    const mime={'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.jpg':'image/jpeg','.png':'image/png'};
    const body=await readFile(join(build,'dist',file)).catch(()=>null);
    return body ? r.fulfill({contentType:mime[extname(file)],body}) : r.fulfill({status:404});
  });
  const shot=async name=>{
    await p.evaluate(async()=>{
      await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      await Promise.allSettled(document.getAnimations().filter(a=>a.effect?.getComputedTiming().iterations!==Infinity).map(a=>a.finished));
      await document.fonts.ready;
    });
    return p.screenshot({path:join(out,name+'.png')});
  };
  const button=name=>p.getByRole('button',{name,exact:true});
  await p.goto('http://quote.test/markets/600693?date='+dates.at(-1));
  await p.locator('.ql-board').waitFor();
  assert.equal(requests.length,0);
  await button('主图参数').click();
  await p.getByLabel('MA 周期',{exact:true}).fill('5,13,34');
  await shot('main-editor');
  await p.getByRole('dialog').locator('.ant-btn-primary').click();
  await p.locator('.stock-quote-legend').filter({hasText:'MA13'}).waitFor();
  await button('五日分时').tap();
  await p.waitForFunction(()=>Array.from(document.querySelectorAll('[data-line=price]')).filter(el=>el.getAttribute('d').length>50).length===5);
  assert.deepEqual(requests,[...dates].reverse());
  const plot=p.locator('.stock-intraday-plot');
  await plot.focus();
  await p.keyboard.press('End');
  await p.getByText(/2026-12-28 15:00/).first().waitFor();
  for (const width of [656,390]) {
    await p.setViewportSize({width,height:width===656?665:844});
    await p.evaluate(()=>document.fonts.ready);
    await p.evaluate(()=>new Promise(done=>requestAnimationFrame(()=>requestAnimationFrame(()=>requestAnimationFrame(done)))));
    assert.deepEqual(await p.locator('[data-line=price]').evaluateAll(lines=>lines.map(l=>l.getAttribute('d').split('M').length-1)),[2,2,2,2,2]);
    assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth>innerWidth),false);
    await shot('five-day-'+width);
  }
  await button('返回日 K').tap();
  await p.locator('.stock-quote-legend').filter({hasText:'MA13'}).waitFor();
  await button('更多').tap();
  await p.getByRole('dialog',{name:'更多操作'}).waitFor();
  for (const label of ['公式选股','形态选股','预测走势']) {
    await p.getByRole('dialog',{name:'更多操作'}).getByText(label,{exact:true}).waitFor();
  }
  await shot('actions-390');
  assert.deepEqual(errors,[]);
  console.log('PASS dist, MA 5/13/34, 5 × 240 minutes, 10 segments, menu and resume',requests);
} finally {
  await browser.close();
}
