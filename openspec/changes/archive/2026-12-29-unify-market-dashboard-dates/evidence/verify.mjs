import {readFileSync} from 'node:fs';
import {preview} from 'vite';
import {chromium} from 'playwright';
import assert from 'node:assert/strict';
const payload=JSON.parse(readFileSync(process.argv[2], 'utf8'));
const server=await preview({logLevel:'error',preview:{host:'127.0.0.1',port:0,open:false}});
const browser=await chromium.launch();
const expected={overview:28,turnover:28,funds:21,sectors:29,'sectors/BK1.DC':24,quotes:28,etfs:25,'etfs/510001.SH/history':22};
const origin='http://127.0.0.1:'+server.httpServer.address().port;
const problems=[];
try {
  const page=await browser.newPage({locale:'zh-CN',viewport:{width:656,height:665}});
  page.setDefaultTimeout(8000);
  page.on('pageerror',e=>problems.push(e.message));
  await page.addInitScript(()=>localStorage.setItem('quantlab-watchlists',JSON.stringify({
    version:0,state:{lists:{guest:[{stock_code:'510001',stock_name:'样例证券'}]},imported:{}}})));
  await page.route('**/*',route=>{
    const url=new URL(route.request().url());
    if(url.origin!==origin)return route.abort();
    if(!url.pathname.startsWith('/api/'))return route.continue();
    let key=url.pathname.slice('/api/v1/markets/'.length);
    if(key==='sectors'&&url.searchParams.has('date'))key='sectors28';
    const data=key==='breadth'?{date:'2026-12-28',summary:[],series:[],benchmarks:{}}:payload[key]||{items:[]};
    return route.fulfill({json:{code:0,data}});
  });
  for(const [key,num] of Object.entries(expected)){
    const link=key==='overview'?'':key==='quotes'?'/watchlist':'/'+key.replace('/history','');
    const day='2026-12-'+num;
    await page.goto(origin+'/markets'+link);
    await page.getByText(day+' 收盘',{exact:false}).first().waitFor();
    const value=await page.getByLabel('交易日',{exact:true}).inputValue();
    assert.equal(value,day);
    assert.equal(new URL(page.url()).search,'');
    console.log(key,value,'OK');
  }
  assert.deepEqual(problems,[]);
}finally{await browser.close();await new Promise(r=>server.httpServer.close(r));}
