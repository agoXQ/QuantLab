// node /private/tmp/qlq-browser-perf.mjs <FE directory> [output.json] [--legacy]
// All API responses come from fixtures. Nothing is written to the target project.
import { createRequire } from 'node:module';
import { resolve, join } from 'node:path';
import { mkdtemp, writeFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
import assert from 'node:assert/strict';

const args = process.argv.slice(2).filter(x=>x!=='--legacy');
assert.ok(args[0], 'Expected an FE checkout or exported source directory');
const root = resolve(args[0]);
const legacy = process.argv.includes('--legacy');
const dest = resolve(args[1] ?? '/private/tmp/qlq-perf-' + Date.now() + '.json');
const require = createRequire(join(root, 'package.json'));
const { chromium } = require('playwright');
const { createServer } = await import(pathToFileURL(require.resolve('vite')).href);
const cacheDir = await mkdtemp('/private/tmp/qlq-vite-');
const { default: react } = await import(pathToFileURL(require.resolve('@vitejs/plugin-react')).href);
const server = await createServer({
  root, configFile:false, plugins:[react()], resolve:{alias:{'@':join(root,'src')}}, cacheDir, logLevel:'error',
  server:{ host:'127.0.0.1',port:0,open:false,watch:null,hmr:false },
});
await server.listen();
const browser = await chromium.launch();
const n=5, count=300, to='2025-12-31', symbol='600693.SH';
const security = {stock_code:'600693',stock_name:'东百集团',exchange:'SSE'};
const modes=legacy?['day-none']:['day-none','day-pre','week-pre','month-pre'];
const viewport={width:1366,height:768};
const result={
  root, startedAt:new Date().toISOString(), chromium:browser.version(), vite:require('vite/package.json').version,
  node:process.version, playwright:require('playwright/package.json').version,
  legacy, viewport, samplesPerMode:n, fixtureBars:count, source:'Vite development server, Playwright HTTP fixtures, no database or upstream calls',
  methodology:{
    session:'Five isolated browser contexts. Each visits the raw daily view and selects previously uncached adjusted daily, weekly and monthly series. A warm-up context is excluded.',
    firstMs:'XHR send to first rendered K chart, including the local HTTP fixture and two animation frames after candle data installation.',
    appendMs:'First earlier-page XHR send to first rendered prepended data, including the fixture and the same two animation frames.',
    firstHttpMs:'First request send to response. Browser routing and synthetic JSON payload only.',
    appendHttpMs:'First earlier-page request send to response. Browser routing and synthetic JSON payload only.',
    ma250Ms:'First target-series XHR send until MA250 is populated at the latest visible bar with the expected arithmetic mean, including necessary page requests and paints.',
    navigationMs:'Only for day-none. Browser navigation to first rendered chart, including loading the application modules.',
    quantile:'nearest rank for p50 and p95', chart:'The served chart module is instrumented only in the test browser to observe the candle count and render frames. No file modification.',
    baseline:legacy?'Original fixed MA defaults, no MA250. Earlier page obtained by scrolling the timeline.':'Stock MA250 preference restored before mount, older pages requested through the chart or the visible earlier-data control.',
  },raw:{},summary:{},
};
for(const mode of modes)result.raw[mode]=[];

const iso = d=>d.toISOString().slice(0,10);
function dataset(period,adjustment) {
  const date = new Date(to);
  const rows=[];
  for(let i=count-1;i>=0;i--) {
    const trade_date=iso(date);
    const start=new Date(date);
    if(period==='week')start.setUTCDate(date.getUTCDate()-(date.getUTCDay()+6)%7);
    if(period==='month')start.setUTCDate(1);
    const raw_close=12+i/250;
    const close=raw_close*(adjustment==='pre'?.9+i/2990:1);
    rows.unshift({trade_date,code:symbol,first_date:iso(start),period_start:iso(start),completion:'closed',
      open:close-.01,high:close+.03,low:close-.02,close,raw_close,
      pre_close:null,pct_chg:null,amplitude:null,volume:(200000+i)*20,amount:close*(200000+i)*20});
    date.setTime(+start-86400000);
    while([0,6].includes(date.getUTCDay()))date.setUTCDate(date.getUTCDate()-1);
  }
  return rows;
}
const all = Object.fromEntries(modes.map(m=>[m,dataset(...m.split('-'))]));
const format = new Intl.NumberFormat('zh-CN',{minimumFractionDigits:2,maximumFractionDigits:2});
async function sample(number) {
  const ctx = await browser.newContext({ viewport });
  const page = await ctx.newPage();
  const errors=[];
  page.setDefaultTimeout(20000);
  page.on('pageerror',err=>errors.push(err.message));
  await page.addInitScript(({legacy})=>{
    if(!legacy)localStorage.setItem('ql.stock.main.v1',JSON.stringify({
      version:1,selected:'ma',ma:[250],ema:[12,26],boll:{period:20,multiplier:2},
    }));
    const runs=window.qlRuns={};
    const open=XMLHttpRequest.prototype.open, send=XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.open=function(method,url,...args) {
      const parsed=new URL(url,location.href);
      if(parsed.pathname.endsWith('/history')||parsed.pathname.endsWith('/series')){
        const q=parsed.searchParams;
        this.qlMode=parsed.pathname.endsWith('/history')?'day-none':q.get('period')+'-'+q.get('adjustment');
      }
      return open.call(this,method,url,...args);
    };
    XMLHttpRequest.prototype.send=function(...args) {
      if(this.qlMode){
        const run=runs[this.qlMode]??={requests:[],paints:[]};
        const entry={start:performance.now()};
        run.requests.push(entry);
        this.addEventListener('load',()=>{entry.end=performance.now();});
      }
      return send.apply(this,args);
    };
    window.qlMounted=(chart,candle)=>{
      window.qlChart=chart;
      candle.subscribeDataChanged(()=>{
        const active=document.querySelector('.quote-period [aria-pressed=true]')?.textContent;
        const period=active?.includes('周')?'week':active?.includes('月')?'month':'day';
        const adj=document.querySelector('select[aria-label="复权方式"]')?.value??'none';
        const run=runs[period+'-'+adj];
        const bars=candle.data().length;
        if(!run||!bars||run.paints.some(p=>p.bars===bars))return;
        const point={bars,installed:performance.now()};
        run.paints.push(point);
        requestAnimationFrame(()=>requestAnimationFrame(()=>{
          const host=document.querySelector('.stock-chart-plot canvas');
          if(host?.clientWidth>0&&host?.clientHeight>0&&document.querySelector('.ql-board')) {
            point.painted=performance.now();
            point.legend=document.querySelector('.stock-quote-legend')?.textContent;
          }
        }));
      });
    };
  },{legacy});
  // Read-only instrumentation of the script delivered to this page.
  await page.route('**/TrainingKLineChart.tsx*', async r=>{
    const response=await r.fetch();
    const source=await response.text();
    const marker='chartRef.current = chart;';
    if(!source.includes(marker))errors.push('Chart attachment marker unavailable');
    await r.fulfill({response,body:source.replace(marker,marker+' window.qlMounted(chart,candle);')});
  });
  await page.route('**/api/v1/**',async r=>{
    const {pathname:path,searchParams:q}=new URL(r.request().url());
    const send=data=>r.fulfill({json:{code:0,data}});
    if(path.endsWith('/securities'))return send({items:[security],page:1,page_size:Number(q.get('page_size')||1),total:1,
      location:{status:'found',position:1,anchor_position:1}});
    if(path.includes('/securities/'))return send({security});
    if(path.endsWith('/history')){
      const limit=Number(q.get('limit'));
      if(limit!==240)errors.push('history limit '+limit);
      return send({source:'daoshare',version:'123',instrument:{code:symbol},chart_ready:true,
        items:all['day-none'].filter(x=>x.trade_date<=q.get('to')).slice(-limit)});
    }
    if(path.endsWith('/series')){
      const period=q.get('period'),adjustment=q.get('adjustment');
      const mode=period+'-'+adjustment;
      const before=q.get('before');
      const limit=Number(q.get('limit'));
      if(!all[mode]||limit!==60||q.get('to')!==to)errors.push('Unexpected route '+r.request().url());
      if(before&&(q.get('version')!=='123'||q.get('anchor_date')!==to||q.get('effective_to')!==to))errors.push('cursor changed');
      const available=all[mode].filter(x=>!before||x.period_start<before);
      const items=available.slice(-limit);
      return send({code:symbol,source:'daoshare',version:'123',period,adjustment,
        anchor_date:to,effective_to:to,items,next_before:available.length>limit?items[0].period_start:null});
    }
    if(path.endsWith('/chart-context'))return send({version:'123',rows:[]});
    if(path.includes('intraday'))errors.push('Unexpected intraday request');
    return send({items:[]});
  });
  try{
    await page.goto(server.resolvedUrls.local[0]+'markets/600693?date='+to,{waitUntil:'domcontentloaded'});
    for(const mode of modes){
      if(mode==='day-pre')await page.getByLabel('复权方式').selectOption('pre');
      if(mode==='week-pre'||mode==='month-pre')await page.getByRole('button',{name:mode==='week-pre'?'周 K':'月 K',exact:true}).click();
      const initial=mode==='day-none'?240:60;
      for(let bars=initial;bars<=count;bars+=60){
        await page.waitForFunction(([mode,bars])=>window.qlRuns[mode]?.paints.some(p=>p.bars===bars&&p.painted),
          [mode,bars],{timeout:45000});
        if(bars===count)break;
        await page.evaluate(({mode,bars,legacy})=>{
          const run=window.qlRuns[mode];
          if(run.paints.some(p=>p.bars>bars)||run.requests.length>run.paints.length)return;
          const earlier=Array.from(document.querySelectorAll('button')).find(b=>b.textContent==='加载更早行情');
          if(legacy||!earlier)window.qlChart.timeScale().setVisibleLogicalRange({from:0,to:59});
          else earlier.click();
        },{mode,bars,legacy});
      }
      const run=await page.evaluate(mode=>window.qlRuns[mode],mode);
      const [first,append]=run.requests;
      const [one,two]=run.paints;
      const last=run.paints.at(-1);
      if(!legacy){
        const expected=format.format(all[mode].slice(-250).reduce((v,d)=>v+d.close,0)/250);
        assert.ok(last.legend.includes('MA250 '+expected), mode+' expected MA250 '+expected+', got '+last.legend);
      }
      assert.equal(run.requests.length,mode==='day-none'?2:5);
      const metrics={firstMs:one.painted-first.start,appendMs:two.painted-append.start,
        firstHttpMs:first.end-first.start,appendHttpMs:append.end-append.start};
      if(mode==='day-none')metrics.navigationMs=one.painted;
      if(!legacy)metrics.ma250Ms=last.painted-first.start;
      for(const [key,value] of Object.entries(metrics)){
        assert.ok(Number.isFinite(value)&&value>=0,key+' '+value);
        metrics[key]=+value.toFixed(2);
      }
      if(number)result.raw[mode].push({...metrics,requestCount:run.requests.length,observedBars:run.paints.map(p=>p.bars),legend:last.legend});
      console.log(number?'sample '+number:'warm-up',mode,JSON.stringify(metrics));
    }
    assert.deepEqual(errors,[]);
  }catch(error){
    console.error('Browser diagnostics',errors,await page.evaluate(()=>({runs:window.qlRuns,content:document.body.innerText.slice(0,700)})).catch(()=>null));
    throw error;
  }finally{await ctx.close();}
}
try{
  for(let i=0;i<=n;i++)await sample(i);
  for(const mode of modes){
    const rows=result.raw[mode], summary={n:rows.length};
    for(const field of Object.keys(rows[0]).filter(k=>k.endsWith('Ms'))){
      const values=rows.map(row=>row[field]).sort((a,b)=>a-b);
      summary[field]={p50:values[Math.ceil(n*.50)-1],p95:values[Math.ceil(n*.95)-1]};
    }
    result.summary[mode]=summary;
  }
  await writeFile(dest,JSON.stringify(result,null,2)+'\n');
  console.log(dest,JSON.stringify(result.summary));
}finally{
  await browser.close();
  await server.close();
}
