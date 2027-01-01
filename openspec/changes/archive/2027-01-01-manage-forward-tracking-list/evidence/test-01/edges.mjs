import { createRequire } from 'node:module';
import assert from 'node:assert/strict';
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
const baseURL=process.env.COMMUNITY_BASE_URL;
assert.match(baseURL,/^http:\/\/127\.0\.0\.1:\d+$/);
const browser=await chromium.launch();
const page=await browser.newPage({baseURL,viewport:{width:360,height:800}});
page.setDefaultTimeout(6000);
const login=id=>JSON.stringify({state:{isAuthenticated:true,userId:id,accessToken:'fixture'+id},version:0});
const switchUser=id=>page.evaluate(auth=>{
 if(auth)localStorage.setItem('quantlab-auth',auth);else localStorage.removeItem('quantlab-auth');
 window.dispatchEvent(new StorageEvent('storage',{key:'quantlab-auth',newValue:auth}));
},id?login(id):null);
await page.addInitScript(auth=>{if(!sessionStorage.getItem('init')){localStorage.setItem('quantlab-auth',auth);sessionStorage.setItem('init','1')}},login(1));
const card=id=>page.locator('[data-post="'+id+'"]');
const button=name=>page.getByRole('button',{name,exact:!['发布内容','返回社区','发布评论'].includes(name)}).first();
const board=name=>page.getByRole('navigation',{name:'社区板块'}).getByRole('link',{name,exact:true});
const modal=page.getByRole('dialog').first();
const row=(id,type='formula',author=1)=>({content:{id,author_id:author,author:{name:'量化小张'.repeat(8)+author},title:'观点'+id+'  '+ '条件验证'.repeat(18),summary:'MA(CLOSE,5)>1\nAND VOL>50\nAND CLOSE>OPEN',content_type:type,object_id:type==='stock_prediction'?20270101300525:0,created_at:1798761600,tags:type==='formula'?['趋势','均线','回调']:[],formula:type==='formula'?{can_screen:true,can_train:true,rule_type:'stock_select'}:undefined}});
const types={stock:'stock_prediction',formula:'formula',research:'strategy',training:'training',general:'post'};
let failure=true,slow=true,lose=true,mine=null,readsFail=false,writes=0,comments=0,deny=true,del=0,up=625;
await page.route('**/api/v1/**',async route=>{
 const req=route.request(),{pathname:p,searchParams:q}=new URL(req.url());
 const uid=req.headers().authorization?.endsWith('2')?2:1;
 const send=(data,meta={})=>route.fulfill({json:{code:0,data,meta}});
 const reject=()=>route.fulfill({status:400,json:{code:10001,message:'请稍后再试'}});
 if(p.endsWith('/boards/feed')){
   const b=q.get('board'),next=q.get('cursor'),self=q.get('scope')==='mine';
   if(b==='stock'&&slow){await new Promise(r=>setTimeout(r,750));slow=false}
   if(b==='training')return send({items:[]},{has_more:false});
   if(next&&failure){failure=false;return reject()}
   const multi=b==='formula'||self&&b==='all';
   const items=Array.from({length:multi&&!next?20:1},(_,i)=>row(next?21:i+1,types[b]||'post',self?uid:1));
   return send({items},{has_more:!!(multi&&!next),next_cursor:multi&&!next?'continue':undefined});
 }
 if(p.endsWith('/prediction-polls')){
   if(readsFail)return route.abort();
   return send({items:[{content_id:1,available:true,code:'300525',name:'博思软件',author_direction:'up',reason:'第一行\n第二行',vote_date:'2027-01-01',poll:{state:'open',up_tenths:up,down_tenths:1000-up,mine,closes_at:'2027-01-02T00:00:00+08:00',server_time:'2027-01-01T12:00:00+08:00'}}]})
 }
 if(p.endsWith('/vote')){writes++;if(lose){readsFail=true;mine='down';lose=false;return route.abort()}return reject()}
 if(p.endsWith('/reactions'))return send({items:q.get('ids').split(',').map(x=>({content_id:+x,available:true,liked:false,favorited:false,like_count:0,favorite_count:0}))});
 if(p.endsWith('/comments')&&req.method()==='POST'){comments++;if(deny)return reject();return send({comment_id:1})}
 if(req.method()==='DELETE'){del++;return reject()}
 if(p.endsWith('/contents/1'))return send({content:row(1).content});
 return send({items:[]});
});
try{
 await page.goto('/community?board=invalid');
 await board('全部').waitFor();
 assert.equal(await board('全部').getAttribute('aria-current'),'page');
 await board('个股预测').click();await board('公式讨论').click();
 await card(20).waitFor();await page.waitForTimeout(850);
 assert.equal(await page.locator('[data-post]').count(),20);
 assert.equal(await board('公式讨论').getAttribute('aria-current'),'page');
 assert.ok(await page.evaluate(()=>document.body.scrollWidth<=360));
 await button('加载更多').click();
 await page.getByText('暂时无法加载社区内容').waitFor();
 assert.equal(await page.locator('[data-post]').count(),20);
 await button(/重.*试/).click();await card(21).waitFor();
 console.log('invalid URL, slow old board, narrow long labels, next-page error and retry OK');
 await page.getByText('我的发布',{exact:true}).click();
 await card(20).waitFor();await button('加载更多').click();await card(21).waitFor();
 await button('删除帖子').click();await modal.waitFor();
 await switchUser(2);await modal.waitFor({state:'hidden'});
 await card(1).locator('strong').filter({hasText:/2$/}).first().waitFor();
 assert.equal(del,0);
 await button('删除帖子').click();await modal.getByRole('button',{name:'确认删除'}).click();
 await modal.waitFor({state:'hidden'});assert.equal(del,1);await card(1).waitFor();
 await board('训练复盘').click();await page.getByText('暂无发布').waitFor();
 await page.getByText('返回社区',{exact:true}).click();await card(1).waitFor();
 assert.equal(await board('全部').getAttribute('aria-current'),'page');
 await board('公式讨论').click();await card(20).waitFor();
 await page.getByText('我的发布',{exact:true}).click();await button('删除帖子').waitFor();
 await board('训练复盘').click();await page.getByText('暂无发布').waitFor();
 await page.reload();await page.getByText('暂无发布').waitFor();
 await page.getByText('返回社区',{exact:true}).click();await card(20).waitFor();
 assert.equal(await board('公式讨论').getAttribute('aria-current'),'page');
 console.log('21 personal posts, account switch cancels deletion, explicit rejection, empty state, public origin OK');
 await board('综合交流').focus();await page.keyboard.press('Enter');await card(1).getByText('动态',{exact:true}).waitFor();
 for(const [name,kind] of [['公式讨论','公式'],['策略研究','策略'],['训练复盘','训练结果'],['综合交流','动态']]){
   await board(name).click();await button('发布内容').click();
   await modal.getByText(kind,{exact:true}).first().waitFor();await page.keyboard.press('Escape');await modal.waitFor({state:'hidden'});
 }
 console.log('keyboard and publish presets OK');
 await board('公式讨论').click();await button('查看评论').click();
 const box=page.getByRole('textbox',{name:'评论内容'});await box.fill('保留草稿');await button('发布评论').click();
 await page.getByText('请稍后再试').first().waitFor();assert.equal(await box.inputValue(),'保留草稿');
 await page.waitForFunction(()=>!document.querySelector('#comments .ant-btn-loading'));
 await page.getByText('请稍后再试').first().waitFor({state:'hidden'});
 assert.equal(comments,1);deny=false;await button('发布评论').click();await page.getByText('评论已发布').waitFor();assert.equal(await box.inputValue(),'');
 await button('返回社区').click();await board('公式讨论').waitFor();
 assert.equal(await board('公式讨论').getAttribute('aria-current'),'page');
 console.log('comment failure preserves draft, successful retry, board return OK');
 await board('个股预测').click();
 await page.getByText(/62.5%/).waitFor();
 assert.doesNotMatch(await card(1).innerText(),/\d+\s*票/);
 await button('看跌').click();await page.getByText('投票状态未知，重新核对').waitFor();
 assert.equal(await button('看涨').count(),0);readsFail=false;up=0;
 await page.getByText('投票状态未知，重新核对').click();await page.getByText('你已投看跌').waitFor();await page.getByText(/100.0%/).waitFor();
 assert.equal(writes,1);
 await button('看 K 线').click();await modal.getByText('你已投看跌').waitFor();
 await modal.getByText('重试行情').waitFor();await page.keyboard.press('Escape');await modal.waitFor({state:'hidden'});
 console.log('pre-vote 5:3, lost response and failed read locked, 100% after recovery, K-line unavailable isolates vote OK');
 mine=null;await switchUser(null);await button('看涨').waitFor();
 await button('看 K 线').click();await modal.getByRole('button',{name:'看涨',exact:true}).click();
 await page.waitForURL('**/login?**');assert.equal(new URL(page.url()).searchParams.get('next'),'/community?board=stock#chart-1');
 assert.equal(writes,1);
 await page.goto('/community?board=stock');await button('查看评论').click();await button('登录后评论').click();await page.waitForURL('**/login?**');
 assert.equal(new URL(page.url()).searchParams.get('next'),'/community/1?board=stock#comments');assert.equal(comments,2);
 console.log('anonymous voting and comments preserve origin and intent without posting OK');
} catch(e){console.log(page.url(),(await page.locator('body').innerText()).slice(0,470));throw e} finally{await browser.close()}
