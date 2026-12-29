import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { resolve, join, basename } from 'node:path';
import { pathToFileURL } from 'node:url';
import { mkdtemp } from 'node:fs/promises';
const root = resolve(process.argv[2]);
const req = createRequire(join(root, 'package.json'));
const dep = name => import(pathToFileURL(req.resolve(name)).href);
const {createServer} = await dep('vite');
const {chromium} = req('playwright');
const trace = await mkdtemp('/private/tmp/qlq-ac37-results-');
const server = await createServer({ root, cacheDir: join(trace,'vite'), server:{host:'127.0.0.1', port:0, hmr:false},logLevel:'error'});
await server.listen();
const browser = await chromium.launch();
console.log('AC-3.7',basename(root),process.version,browser.version(),trace);
const date='2025-12-19';
const stocks=Array.from({length:24},(_,n)=>({stock_code:String(600001+n),stock_name:'样本股'+(n+1),exchange:'SSE'}));
function series(code) {
  const n=Number(code)-600000;
  return Array.from({length:168},(_,i)=>{
    const trade_date=new Date(Date.parse(date)-(167-i)*86400000).toISOString().slice(0,10);
    const close=10*n+i/100,volume=n*1000+i;
    return {code:code+'.SH',trade_date,close,volume,amount:volume*close,pre_close:close-0.01,open:close-0.05,high:close+0.1,low:close-0.1};
  });
}
const frame = p=>p.evaluate(async()=>{for(let i=0;i<6;i++)await new Promise(requestAnimationFrame)});
async function run(width,height) {
 const mobile=width<500;
 const p=await browser.newPage({viewport:{width,height},hasTouch:mobile});
 p.setDefaultTimeout(15000);
 p.setDefaultNavigationTimeout(45000);
 const errors=[],calls=[],saved=[];
 const button=name=>p.getByRole('button',{name,exact:true});
 p.on('pageerror',e=>errors.push(e.message));
 await p.addInitScript(()=>localStorage.setItem('quantlab-auth', JSON.stringify({version:0,state:{accessToken:'fixture',userId:31,isAuthenticated:true}})));
 // Expose the public chart API only in browser memory to measure pane alignment.
 await p.route('**/TrainingKLineChart.tsx*',async r=>{
    const response=await r.fetch();
    const body=(await response.text()).replace('chartRef.current = chart;', 'chartRef.current = window.quoteChart = chart;');
    await r.fulfill({response,body});
 });
 await p.route('**/api/v1/**',async r=>{
    const req=r.request();
    const {pathname:path,searchParams:q}=new URL(req.url());
    const method=req.method(),body=req.postData()?req.postDataJSON():null;
    calls.push({path,method,body,q:Object.fromEntries(q)});
    const send=data=>r.fulfill({json:{code:0,data}});
    if(path.endsWith('/watchlist/items') && method==='POST'){saved.push(...body.items);return send({added:1,unchanged:0})}
    if(path.endsWith('/watchlist'))return send({items:saved,date});
    if(path.endsWith('/securities')){
      const size=+q.get('page_size'),anchor=stocks.findIndex(s=>s.stock_code===q.get('anchor_code'))+1;
      const position=anchor+Number(q.get('step')||0),page=anchor?Math.ceil(position/size):+q.get('page');
      return send({page,page_size:size,total:stocks.length,items:stocks.slice((page-1)*size,page*size),...(anchor?{location:{status:'found',anchor_position:anchor,position}}:{})});
    }
    const code=path.match(/\/(\d{6})(?:\/|$)/)?.[1];
    if(path.includes('/securities/'))return send({security:stocks.find(s=>s.stock_code===code)});
    if(path.endsWith('/history'))return send({source:'daoshare',version:'17',chart_ready:true,instrument:{code:code+'.SH'},items:series(code)});
    if(path.endsWith('/chart-context'))return send({version:'17',rows:[]});
    return send({items:[]});
 });
 async function check(i,left=false) {
   const s=stocks[i-1], rows=series(s.stock_code), last=rows.at(-1);
   await p.waitForURL('**/markets/'+s.stock_code+'?date='+date);
   await p.locator('h1').filter({hasText:new RegExp('^'+s.stock_name+'$')}).waitFor();
   await p.locator('.ql-board strong').filter({hasText:last.close.toFixed(2)}).waitFor();
   await p.waitForFunction(()=>window.quoteChart?.panes().length===2);
   if(left) assert.equal(await p.locator('.stock-sidebar [aria-current=page] small').innerText(),s.stock_code);
   assert.ok((await p.locator('.ql-board strong').innerText()).includes(date));
   await frame(p);
 }
 const range=()=>p.evaluate(()=>window.quoteChart.timeScale().getVisibleLogicalRange());
 async function hover(code,label) {
   const pos=await p.evaluate(()=>{
     const chart=window.quoteChart,ts=chart.timeScale();
     const index=Math.round(ts.coordinateToLogical(ts.width()*0.46));
     const boxes=chart.panes().map(pane=>pane.getHTMLElement().getBoundingClientRect());
     return {index,x:boxes[0].left+ts.logicalToCoordinate(index),ys:boxes.map(b=>b.top+b.height*0.68)};
   });
   const expected=series(code)[pos.index];
   assert.ok(expected&&expected.trade_date<date);
   for(const y of pos.ys){
     await p.mouse.move(pos.x,y,{steps:3});
     await frame(p);
     const values=await p.evaluate(()=>({head:document.querySelector('.ql-board strong').innerText,metrics:Object.fromEntries([...document.querySelectorAll('.ql-board dl > div')].map(d=>[d.querySelector('dt').innerText,d.querySelector('dd').innerText])),vol:document.querySelector('.ql-pane[data-indicator=volume]').innerText}));
     console.log(label,Math.round(y),pos.index,JSON.stringify(values));
     assert.ok(values.head.includes(expected.trade_date));
     assert.equal(values.metrics['收盘'],expected.close.toFixed(2));
     assert.equal(values.metrics['成交量'],expected.volume.toFixed(2)+'股');
     assert.ok(values.vol.includes(expected.volume.toFixed(2)));
   }
   return pos;
 }
 try {
   await p.goto(server.resolvedUrls.local[0]+'markets/600001?date='+date);
   await p.locator('.app-header').waitFor({state:'attached'});
   await check(1,!mobile);
   console.log("first view",width,await range());
   if(!mobile){
     const row=p.locator('.stock-sidebar a').filter({hasText:'600002'});
     await row.focus(); await p.keyboard.press('Enter');
     await check(2,true);
     await p.keyboard.press('PageDown');
     await check(3,true);
     assert.equal(calls.filter(c=>c.q.step==='1').length,1);
     const initial=await range(), pos=await hover('600003','initial');
     await p.mouse.move(pos.x,pos.ys[0]);
     await p.mouse.down();await p.mouse.move(pos.x+175,pos.ys[0],{steps:20});await p.mouse.up();
     await frame(p);
     const dragged=await range();
     assert.ok(dragged.to<initial.to-1);
     await hover('600003','dragged');
     await button('放大').click();await frame(p);
     const zoom=await range();
     assert.ok(zoom.to-zoom.from < dragged.to-dragged.from);
     await hover('600003','zoom');
     await button('回到最新').click();
     await check(3,true);
     const restored=await range();
     assert.ok(restored.to>=167);
     console.log('desktop OK',width,height,{initial,dragged,zoom,restored});
   } else {
     for(const name of ['上一只','下一只','股票列表','加入自选','更多'])assert.ok(await button(name).isVisible());
     await button('加入自选').tap();await button('移出自选').waitFor();
     await button('下一只').tap();await check(2);
     await button('股票列表').tap();
     const drawer=p.getByRole('dialog',{name:'股票列表'});
     await drawer.getByRole('link',{name:/600004/}).tap();
     await drawer.waitFor({state:'hidden'});await check(4);
     await button('更多').tap();
     const sheet=p.getByRole('dialog',{name:'更多操作'});
     await sheet.waitFor(); await frame(p);
     await sheet.evaluate(async el=>{const root=el.closest('.ant-drawer')||el; await Promise.allSettled(root.getAnimations({subtree:true}).map(a=>a.finished))});
     await frame(p);
     for(const name of ['预测走势','形态选股','公式选股']){
       const link=sheet.getByText(name,{exact:true});
       await link.waitFor();
       const metrics=await link.evaluate(el=>{const b=el.getBoundingClientRect();const hit=document.elementFromPoint(b.x+b.width/2,b.y+b.height/2);return {bottom:b.bottom,limit:innerHeight,ok:!!hit && (el.contains(hit)||hit.contains(el))};});
       console.log(name,metrics);
       assert.ok(metrics.bottom<=metrics.limit&&metrics.ok,'menu target '+name);
     }
     await p.keyboard.press('Escape');await sheet.waitFor({state:'hidden'});
     await check(4);
     const writes=calls.filter(c=>c.path.includes('/watchlist')&&c.method!=='GET');
     assert.equal(writes.length,1);
     assert.equal(writes[0].method,'POST');assert.deepEqual(writes[0].body.items.map(s=>s.stock_code),['600001']);
     console.log('phone OK',width,height,writes[0].body,p.url());
   }
   assert.deepEqual(errors,[]);
   await p.screenshot({path:join(trace,width+'.png')});
 } catch(error) {
   console.log('failure',width,errors,await p.locator('body').innerText().catch(()=>''));await p.screenshot({path:join(trace,width+'-failed.png')});throw error;
 } finally{await p.close()}
}
try{for(const [w,h] of [[1366,768],[360,740],[390,844]]) await run(w,h)}finally{await browser.close();await server.close()}

