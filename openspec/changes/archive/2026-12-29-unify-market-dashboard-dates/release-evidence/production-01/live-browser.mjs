// Guest-only production smoke. Run once before switching, keep stdin open.
import {createRequire} from 'node:module';
import {readFileSync, mkdirSync} from 'node:fs';
import {join, resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {createHash} from 'node:crypto';
import {createInterface} from 'node:readline';
import {setTimeout as sleep} from 'node:timers/promises';
const root = fileURLToPath(new URL('../',import.meta.url));
const build = join(root,'runs/QuantLab-FE-unify-market-dashboard-dates-dce7d94-4-build');
const {chromium} = createRequire(join(build,'package.json'))('playwright');
const site = 'https://quantlab.wang', api = '/api/v1/markets/';
const next = JSON.parse(readFileSync(join(root,'v3/web.json'),'utf8')).entry;
const old = {
  'index.html':'745ccd50ea3baf2be134e235009f092f73b57d16c1a841f4d0598161c09bf4bb',
  'assets/index-DEMFLmPW.js':'424790ae6350fac8b9c99de96ed44dfbd712a2db400a5d9fc2cb8e04b55552af',
  'assets/index-CdDqX4ip.css':next['assets/index-CdDqX4ip.css'],
  'assets/MarketCenter-BM1414ex.js':'9777a1fac7954a242efcc3f16c990fce9f2d1028417539c7f3a965e5751fb982',
  'assets/MarketCenter-B589YIGC.css':next['assets/MarketCenter-B589YIGC.css'],
};
let browser, step='startup', current, dir, active=false;
const errors=[], assets=new Set(), summaries=[], pictures=[];
let warnings=0;
function check(ok, reason) {if(!ok) throw Object.assign(new Error(reason),{reason});}
const emit=obj=>console.log(JSON.stringify(obj));
const stamp=d=>/^\d{4}-\d{2}-\d{2}$/.test(d);
const input=p=>p.getByLabel('交易日',{exact:true});
const button=p=>p.getByRole('button',{name:'最新收盘',exact:true});
const safe=()=>check(!errors.length,errors[0]||'browser-error');
async function guest(width,height) {
  const p=await browser.newPage({viewport:{width,height},isMobile:width===360,hasTouch:width===360,
    locale:'zh-CN',timezoneId:'Asia/Shanghai',serviceWorkers:'block',reducedMotion:'reduce'});
  p.setDefaultTimeout(18000);
  await p.addInitScript(()=>localStorage.setItem('quantlab-watchlists', JSON.stringify({
    version:0,state:{lists:{guest:[{stock_code:'600000',stock_name:'浦发银行'}]},imported:{}}
  })));
  const replies=new Map();
  p.on('pageerror',()=>errors.push('uncaught-script'));
  p.on('console',m=>{if(m.type()==='error') errors.push('console-error'); if(m.type()==='warning') warnings++;});
  p.on('response',r=>{
    const path=new URL(r.url()).pathname;
    if(path.startsWith(api)||path.startsWith('/assets/')) replies.set(path,r);
    if(r.status()>=400) errors.push('http-'+r.status()+'-'+r.request().resourceType());
    const type=r.headers()['content-type']||'';
    if(path.startsWith('/assets/') && ((path.endsWith('.css')&&!/text\/css/i.test(type)) ||
      (path.endsWith('.js')&&!/javascript/i.test(type)))) errors.push('unexpected-asset-mime');
  });
  await p.route('**/*',route=>{
    const request=route.request(), u=new URL(request.url());
    const read=['GET','HEAD'].includes(request.method()) ||
      (request.method()==='POST' && u.pathname===api+'breadth');
    if(u.origin!==site||!read||request.headers().authorization||
      (u.pathname.startsWith('/api/')&&!u.pathname.startsWith(api))) {
      errors.push('blocked-unexpected-request');
      return route.abort();
    }
    return route.continue();
  });
  return {p,replies,width};
}
async function shot(t,name) {
  const file=name+'-'+t.width+'.png';
  await t.p.screenshot({path:join(dir,file),animations:'disabled',fullPage:false,timeout:9000});
  pictures.push(file);
}
async function verifyResponse(response,hash,mime) {
  check(response?.status()===200&&mime.test(response.headers()['content-type']||''),'http-or-mime');
  check(createHash('sha256').update(await response.body()).digest('hex')===hash,'hash-mismatch');
}
async function verifyAssets(t,version,market=true) {
  for(const [path,h] of Object.entries(version)) {
    if(!path.startsWith('assets/')||(!market&&path.includes('/MarketCenter-')))continue;
    await verifyResponse(t.replies.get('/'+path),h,path.endsWith('.js')?/javascript/i:/text\/css/i);
    assets.add(path);
  }
  safe();
}
async function navigate(t,path,version=next,reload=false) {
  t.replies.clear();
  let r;
  for(let n=0;n<2;n++) {
    try {
      r=await (reload?t.p.reload():t.p.goto(site+path));
      break;
    } catch(e) {
      if(n||errors.length||!/ERR_CONNECTION_(RESET|CLOSED)|ERR_NETWORK_CHANGED|ERR_TIMED_OUT/.test(e.message)) throw e;
      emit({step,retry:'transport'}); await sleep(700);
    }
  }
  check(t.p.url()===site+path,'navigation-or-date');
  await verifyResponse(r,version['index.html'],/text\/html/i);
}
async function read(t,path,selected=null) {
  const r=t.replies.get(api+path);
  check(r?.status()===200,'missing-response-'+path.split('/')[0]);
  const q=new URL(r.url()).searchParams;
  if(path!=='breadth') check((q.get('date')??q.get('to'))===selected,'pinned-date');
  const obj=await r.json();
  check(obj.code===0&&obj.data,'api-envelope');
  return obj.data;
}
async function verifyDate(t,path,selected=null) {
  const {p}=t;
  const close=p.locator('.market-panel .market-muted').filter({hasText:/^\d{4}-\d{2}-\d{2} 收盘/}).first();
  await close.waitFor();
  const data=await read(t,path,selected);
  const day=path.endsWith('/history')?data.items.at(-1)?.trade_date:data.date;
  check(stamp(day)&&(await close.textContent()).startsWith(day+' 收盘'),'close-mismatch');
  check(await input(p).inputValue()===(selected??day),'input-mismatch');
  check((new URL(p.url()).searchParams.get('date'))===selected,'url-date');
  check(await button(p).count()===(selected?1:0),'reset-state');
  check(await input(p).evaluate(el=>{const b=el.getBoundingClientRect();return b.left>=0&&b.right<=innerWidth&&b.width>0;}),'input-overflow');
  safe();
  return {data,day};
}
async function overview(t,version) {
  const {day}=await verifyDate(t,'overview');
  const panel=t.p.locator('.ma-panel');
  await panel.getByText(/\d{4}-\d{2}-\d{2} 收盘/).first().waitFor();
  if(!t.replies.has(api+'breadth')) await t.p.waitForResponse(r=>new URL(r.url()).pathname===api+'breadth');
  const breadth=(await read(t,'breadth')).date;
  check(stamp(breadth)&&breadth<=day,'breadth-date');
  await panel.getByText(breadth+' 收盘',{exact:true}).waitFor();
  await verifyAssets(t,version);
  return {day,breadth};
}
async function ranking(panel,page,date) {
  const pager=panel.getByRole('group',{name:/榜分页/});
  await pager.locator('[aria-live]').filter({hasText:new RegExp('^'+page+' / ')}).waitFor();
  const total=Number((await panel.locator('header .market-muted').textContent()).match(/共 (\d+) 条/)?.[1]);
  const links=await panel.getByRole('link').evaluateAll(nodes=>nodes.map(n=>n.getAttribute('href')));
  check(total>=13&&links.length===Math.min(10,total-(page-1)*10),'ranking-size');
  check(await pager.locator('[aria-live]').textContent()===page+' / '+Math.ceil(total/10),'ranking-pages');
  check(links.every(h=>h.startsWith('/markets/sectors/')&&h.endsWith('?date='+date)),'ranking-links');
  return links;
}
async function funds(t) {
  const {p,width}=t;
  const path='/markets/funds';
  await navigate(t,path);
  const {data,day}=await verifyDate(t,'funds');
  await shot(t,'funds');
  const past=data.trend.filter(x=>stamp(x.trade_date)&&x.trade_date<day&&x.net_amount!=null).at(-1)?.trade_date;
  check(past,'missing-history');
  step='select-'+width;
  await input(p).fill(past);
  const deep=path+'?date='+past;
  await p.waitForURL(site+deep);
  await p.locator('.fund-summary').getByText(past+' 收盘',{exact:true}).waitFor();
  await verifyDate(t,'funds',past);
  await navigate(t,deep,next,true);
  await verifyDate(t,'funds',past);
  await input(p).clear();
  await p.waitForURL(site+path);
  await p.locator('.fund-summary').getByText(day+' 收盘',{exact:true}).waitFor();
  await verifyDate(t,'funds');
  step='ranking-'+width;
  await p.locator('.fund-rank-controls').getByText('概念',{exact:true}).click();
  const panel=name=>p.locator('.fund-rank-grid > section').filter({hasText:name});
  const a=panel('概念净流入榜'),b=panel('概念净流出榜');
  const i1=await ranking(a,1,day), o1=await ranking(b,1,day);
  await a.getByRole('button',{name:'下一页'}).click();
  const i2=await ranking(a,2,day);
  check(JSON.stringify(o1)===JSON.stringify(await ranking(b,1,day)),'outflow-changed');
  await b.getByRole('button',{name:'下一页'}).click();
  const o2=await ranking(b,2,day);
  check(JSON.stringify(i2)===JSON.stringify(await ranking(a,2,day)),'inflow-changed');
  for(const rows of [[...i1,...i2],[...o1,...o2]]) check(new Set(rows).size===rows.length,'duplicates');
  check(p.url()===site+path&&await input(p).inputValue()===day,'ranking-pinned');
  await shot(t,'page2');
  step='return-'+width;
  await a.getByRole('link').nth(2).click();
  await p.waitForURL(site+i2[2]);
  const back=p.getByRole('link',{name:'返回资金流向',exact:true});
  await back.waitFor();
  check(await input(p).inputValue()===day,'drilldown-date');
  await back.click();
  await p.waitForURL(site+path);
  await p.locator('.fund-summary').getByText(day+' 收盘',{exact:true}).waitFor();
  await verifyDate(t,'funds');
  await input(p).fill(past);
  await p.locator('.fund-summary').getByText(past+' 收盘',{exact:true}).waitFor();
  await button(p).click();
  await p.waitForURL(site+path);
  await p.locator('.fund-summary').getByText(day+' 收盘',{exact:true}).waitFor();
  await verifyDate(t,'funds');
  return {day,past};
}
async function boards(t) {
  const dates={};
  step='overview-'+t.width;
  await navigate(t,'/markets');
  const market=await overview(t,next);
  dates.overview=market.day;
  await shot(t,'overview');
  step='funds-'+t.width;
  const summary=await funds(t);
  dates.funds=summary.day;
  async function board(name,route,endpoint=route) {
    step=name+'-'+t.width;
    await navigate(t,'/markets/'+route);
    const {data,day}=await verifyDate(t,endpoint);
    dates[name]=day;
    if(['sectors','etfs'].includes(name)) await shot(t,name);
    return data;
  }
  await board('turnover','turnover');
  await board('watchlist','watchlist','quotes');
  const sectors=await board('sectors','sectors');
  const sector=sectors.items.find(e=>e.category==='行业板块')?.code??sectors.items[0]?.code;
  check(/^[\w.-]+$/.test(sector||''),'missing-sector');
  await board('sector','sectors/'+sector);
  const etfs=await board('etfs','etfs');
  const etf=etfs.items.find(e=>e.code.startsWith('510300'))?.code??etfs.items[0]?.code;
  check(/^[\w.-]+$/.test(etf||''),'missing-etf');
  await board('etf','etfs/'+etf,'etfs/'+etf+'/history');
  await verifyAssets(t,next);
  await t.p.close();
  safe();
  const result={width:t.width,dates,breadth:market.breadth,manual:summary.past,
    historicalReload:true,clear:true,latest:true,bothPage2:true,rank13Return:true};
  summaries.push(result); emit(result);
}
async function waitForGo() {
  const lines=createInterface({input:process.stdin,terminal:false,crlfDelay:Infinity});
  try {
    console.log('OLD_READY');
    for await (const line of lines) {
      if(!line.trim()) continue;
      check(line.trim()==='GO','unexpected-signal');
      return;
    }
    check(false,'stdin-closed');
  } finally {lines.close();process.stdin.pause();}
}
try {
  check(process.argv[2],'output-dir-required');
  dir=resolve(process.argv[2]);
  mkdirSync(dir,{mode:0o700});
  check(next['index.html']==='b121376f3fbfacf99dc5abe5c2dc6305116163ace3894df0ff4da96080fa8101','wrong-manifest');
  browser=await chromium.launch();
  step='old-learn';
  current=await guest(1366,880);
  await navigate(current,'/learn',old);
  const link=current.p.getByRole('navigation',{name:'网站导航'}).getByRole('link',{name:'行情中心',exact:true});
  await link.click({trial:true});
  await verifyAssets(current,old,false);
  const noMarket=()=>check(![...current.replies.keys()].some(k=>/\/MarketCenter-.*\.js$/.test(k)),'early-market');
  noMarket();
  step='wait-go';
  await waitForGo();
  active=true;
  safe(); noMarket();
  step='old-lazy';
  await link.click();
  const before=await overview(current,old);
  await shot(current,'old-lazy');
  step='new-refresh';
  await navigate(current,'/markets',next,true);
  const after=await overview(current,next);
  emit({oldLazy:before,newRefresh:after});
  await current.p.close();
  for(const [width,height] of [[1366,880],[360,800]]) {
    step='open-'+width;
    current=await guest(width,height);
    await boards(current);
  }
  safe();
  emit({result:'pass',browser:browser.version(),oldLazy:true,newRefresh:true,summaries,assets:[...assets],errors,warnings,pictures});
} catch (e) {
  if(active&&current&&!current.p.isClosed()&&current.p.url().startsWith(site+'/markets')) {
    try {await shot(current,'failure');} catch {}
  }
  emit({result:'fail',step,reason:e.reason??e.name,location:e.stack?.match(/live-browser\.mjs:\d+:\d+/)?.[0],
    errors,warnings,summaries,pictures});
  process.exitCode=1;
} finally {await browser?.close();}
