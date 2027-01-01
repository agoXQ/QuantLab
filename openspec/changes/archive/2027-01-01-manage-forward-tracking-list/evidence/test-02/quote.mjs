import { createRequire } from 'node:module';
import assert from 'node:assert/strict';
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
const baseURL=process.env.COMMUNITY_BASE_URL;
assert.match(baseURL,/^http:\/\/127\.0\.0\.1:\d+$/);
const browser=await chromium.launch();
const page=await browser.newPage({baseURL,viewport:{width:1450,height:980}});
page.setDefaultTimeout(6000);
await page.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({state:{isAuthenticated:true,userId:1,accessToken:'viewer'},version:0})));
let mine=null,votes=0,shared=false;
const date='2027-01-01';
await page.route('**/api/v1/**',async r=>{
 const req=r.request(),{pathname:p}=new URL(req.url());
 const send=data=>r.fulfill({json:{code:0,data}});
 if(p.endsWith('/securities/300525'))return send({security:{stock_code:'300525',stock_name:'博思软件',exchange:'SZSE'}});
 if(p.endsWith('/prediction/daily-poll')){
  if(req.method()==='POST'){assert.deepEqual(req.postDataJSON(),{direction:'up',vote_date:date});votes++;mine='up'}
  return send({code:'300525',name:'博思软件',vote_date:date,share_state:shared?'published':'none',content_id:shared?8:undefined,poll:{state:'open',mine,up_tenths:mine?1000:null,down_tenths:mine?0:null,server_time:date+'T15:00:00+08:00',closes_at:'2027-01-02T00:00:00+08:00'}})
 }
 if(p.endsWith('/prediction/share')){assert.equal(req.postDataJSON().vote_date,date);shared=true;return send({content_id:8})}
 if(p.endsWith('/prediction/poll'))throw Error('old poll used');
 return send({items:[]});
});
try{
 await page.goto('/markets/300525#stock-prediction');
 const dialog=page.getByRole('dialog');
 await dialog.getByText('暂无投票').waitFor();
 assert.doesNotMatch(await dialog.innerText(),/%|\d+\s*票/);
 await dialog.getByRole('button',{name:'看涨',exact:true}).click();
 await dialog.getByText(/100.0%/).waitFor();
 await dialog.getByText('分享到社区').click();
 await dialog.getByText(/查看社区帖子/).waitFor();
 assert.ok(shared);assert.equal(votes,1);assert.doesNotMatch(await dialog.innerText(),/\d+\s*票/);
 console.log('quote zero state, dated vote, one-sided result, share and no raw counts OK');
} catch(e){console.log((await page.locator('body').innerText()).slice(0,500));throw e}finally{await browser.close()}
