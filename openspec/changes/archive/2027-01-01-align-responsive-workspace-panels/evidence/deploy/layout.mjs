import {createRequire} from 'node:module';
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
import assert from 'node:assert/strict';
const baseURL='https://quantlab.wang';
if(!(await fetch(baseURL)).ok) throw Error('snapshot unavailable');
const browser=await chromium.launch();
try {
const p=await browser.newPage({baseURL,viewport:{width:977,height:665}});
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{accessToken:'fixture',refreshToken:'fixture',userId:71,isAuthenticated:true},version:0})));
const strategy={id:7,title:'缩量减亏 V04 · 日收益波动率测试策略',user_id:71,author_name:'wdxq109',current_version_id:12,category:'选股',favorite_count:0,fork_count:1,view_count:24};
const items=Array.from({length:6},(_,n)=>({...strategy,id:n+7}));
const ranks=items.slice(0,4).map((s,n)=>({...s,strategy_name:s.title,strategy_id:s.id,rank:n+1,total_return:0.3153,sharpe_ratio:1.3,max_drawdown:0.23,win_rate:0.72,rank_change:0}));
await p.route('**/*',async r=>{
 const u=new URL(r.request().url());
 if (u.origin!==baseURL) return r.abort();
 if(!u.pathname.startsWith('/api/'))return r.request().method()==='GET' ? r.continue() : r.abort();
 const path=u.pathname.slice(7);
 let data={items:[]};
 if(path==='/strategies') data={items};
 if(path==='/strategies/7') data={strategy:{...strategy,created_at:1798761600,author_id:71,status:2}};
 if(path==='/strategies/7/versions')data={items:[{id:12,version_no:'v1',strategy_id:7}]};
 if(path==='/rankings')data={items:ranks};
 if(path==='/markets/calendar')data={items:[{trade_date:'2026-12-10',is_open:true}]};
 if(path.includes('metrics'))data={active_strategies:116,today_backtests:1,community_creators:0};
 return r.fulfill({json:{code:0,data}});
});
p.on('pageerror',e=>{console.log('error',e.message.slice(0,100));process.exitCode=1});
await p.goto('/workspace');
await p.locator('.ant-table-row').nth(3).waitFor();
await p.reload();
assert.equal(await p.locator('script[type=module]').first().getAttribute('src'),'/assets/index-DQ34sDau.js');
await p.locator('.ant-table-row').nth(3).waitFor();
await p.locator('.study-recommendation').nth(5).waitFor();
console.log(browser.version());
for (const width of [977, 360, 390, 767, 768, 900, 901, 1280, 1440, 1600, 1920]){
  await p.setViewportSize({ width, height: width===977?665:900 });
  await p.waitForTimeout(250);
  const panel=p.locator('.ant-card').filter({hasText:'策略排行榜'}).first();
  await panel.scrollIntoViewIfNeeded();
  if(width===390) await panel.evaluate(c=>window.scrollBy(0,c.getBoundingClientRect().top-68));
  if(width===977) await p.evaluate(()=>window.scrollTo(0,document.body.scrollHeight));
  if([977,390,1600].includes(width)) await p.screenshot({path:new URL('live-'+width+'.png',import.meta.url).pathname,animations:'disabled',fullPage:false});
  const result=await panel.evaluate(c=>{
    const hot=document.querySelector('.study-recommendation').closest('.ant-col').querySelector('.ant-card');
    const scroll=c.querySelector('.ant-table-content'), a=c.getBoundingClientRect(), b=hot.getBoundingClientRect();
    const title=c.querySelector('h5'), main=document.querySelector('main');
    const issue= Math.max(main.scrollWidth-main.clientWidth,document.documentElement.scrollWidth-innerWidth,hot.scrollWidth-hot.clientWidth,c.scrollWidth-c.clientWidth,title.scrollWidth-title.clientWidth);
    const aligned=innerWidth<768 ? a.bottom<b.top && Math.abs(a.left-b.left)<1 && Math.abs(a.right-b.right)<1 : a.right<b.left && Math.abs(a.bottom-b.bottom)<1 && Math.abs(a.top-b.top)<1;
    scroll.scrollLeft=scroll.scrollWidth;
    const last=scroll.querySelector('thead th:last-child').getBoundingClientRect();
    const end=last.right<=a.right+1&&last.left>a.left;
    const maxScroll=scroll.scrollLeft;
    scroll.scrollLeft=0;
    return {width:innerWidth,aligned,issue,end,maxScroll,bottomDiff:Math.round(a.bottom-b.bottom)};
  });
  console.log(result);
  if(!result.aligned||result.issue>1||!result.end)process.exitCode=1;
}
}finally{await browser.close()}
