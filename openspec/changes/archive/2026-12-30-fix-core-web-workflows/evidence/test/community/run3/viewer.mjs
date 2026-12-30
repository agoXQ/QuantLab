import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {join} from 'node:path';
import {performance} from 'node:perf_hooks';
const {chromium} = createRequire(join(process.cwd(),'package.json'))('playwright');
const {COMMUNITY_GATEWAY:gateway,COMMUNITY_BASE_URL:baseURL,ACCOUNT_A,ACCOUNT_B,EVIDENCE} = process.env;
for(const url of [baseURL,gateway]) assert.match(url,/^http:\/\/127\.0\.0\.1:\d+$/);
const browser=await chromium.launch();
console.log('Chromium',browser.version());
try {
for(const width of [1366,851,390]){
 const p=await browser.newPage({baseURL,hasTouch:width===390,viewport:{width,height:width===390?844:768}});
 p.setDefaultTimeout(9000);
 const writes=[], times=[];
 let nextLogin=2,expired=false,refreshes=0,blockRead;
 const b=(name)=>p.getByRole('button',{name,exact:true}).first();
 const click=async(el)=>width===390?el.tap():el.click();
 const timeline=(s)=>{times.push([Math.round(performance.now()),s])};
 const image=async(id)=>p.screenshot({path:join(EVIDENCE,id+'-'+width+'.png'),animations:'disabled'});
 const gate=()=>{
   let open,ready;
   const started=new Promise(resolve=>{ready=resolve});
   const barrier=new Promise(resolve=>{open=resolve});
   blockRead=async()=>{ready();await barrier};
   return {open,started};
 };
 const checkState=async(label,count)=>{
    await p.waitForFunction(([label,count])=>{
       const el=document.querySelector('button[aria-label="'+label+'"]');
       return el&&!el.disabled&&el.innerText.trim().endsWith(String(count));
    },[label,count]);
 };
 await p.route('**/api/v1/**',async route=>{
   const req=route.request();
   const {pathname,search}=new URL(req.url());
   if(pathname.endsWith('/users/login')) return route.fulfill({json:{code:0,data:{
     user_id:nextLogin,access_token:nextLogin===1?ACCOUNT_A:ACCOUNT_B,refresh_token:'fixture-'+nextLogin,
   }}});
   if(pathname.endsWith('/users/token/refresh')){
     refreshes++;
     return route.fulfill({status:401,json:{code:30001,message:'login required'}});
   }
   if(!pathname.startsWith('/api/v1/community/')) return route.fulfill({json:{code:0,data:{items:[]}}});
   const short=pathname.slice('/api/v1/community/'.length);
   const src={url:gateway+pathname+search};
   if(req.method()!=='GET'){
     writes.push([req.method(),short]);
     if(expired)src.headers={...req.headers(),authorization:'Bearer expired-test-fixture'};
   }
   const response=await route.fetch(src);
   if(short==='reactions'&&blockRead){
     const hold=blockRead;
     blockRead=undefined;
     timeline('private response held');
     await hold();
   }
   timeline(req.method()+' '+short+' '+response.status());
   await route.fulfill({response});
 });
 try {
   const target=width===851?'/community/1?from=acceptance#comments':'/community';
   const dest=target==='/community'?'/community/1':target;
   const guestAction=width===851?'登录后点赞':'登录后收藏';
   await p.goto(target);
   await click(b(guestAction));
   await p.waitForURL('**/login?**');
   assert.equal(new URL(p.url()).searchParams.get('next'),dest);
   await click(p.getByRole('link',{name:'返回首页'}));
   await p.waitForURL('**/welcome');
   assert.equal(writes.length,0);
   await p.goto(target);
   await click(b(guestAction));
   await p.waitForURL('**/login?**');
   const hold=gate();
   await p.locator('input[type=email]').fill('acceptance@example.test');
   await p.locator('input[type=password]').fill('only-for-ui');
   await click(p.locator('button[type=submit]'));
   await p.waitForURL(url=>url.pathname+url.search+url.hash===dest);
   await Promise.race([hold.started,p.waitForTimeout(5000)]);
   await p.getByText('核对中…',{exact:true}).first().waitFor();
   assert.ok(await b('收藏').isDisabled());
   assert.equal(await b('收藏').getAttribute('aria-pressed'),null);
   await image('34-login-wait');
   timeline('login pending, disabled');
   hold.open();
   await checkState('取消收藏',1);
   assert.equal(writes.length,0);
   const next=gate();
   await p.evaluate(v=>{
      const data=JSON.stringify({state:{userId:1,accessToken:v,refreshToken:'fixture-1',isAuthenticated:true},version:0});
      localStorage.setItem('quantlab-auth',data);
      window.dispatchEvent(new StorageEvent('storage',{key:'quantlab-auth',newValue:data}));
   },ACCOUNT_A);
   await Promise.race([next.started,p.waitForTimeout(5000)]);
   await p.getByText('核对中…',{exact:true}).first().waitFor();
   assert.equal(await b('取消收藏').count(),0);
   assert.ok(await b('收藏').isDisabled());
   await image('35-switch');
   timeline('viewer changed, disabled without previous selection');
   next.open();
   await checkState('收藏',1);
   await checkState('点赞',0);
   assert.equal(writes.length,0);
   expired=true;
   await click(b('点赞'));
   await b('登录后点赞').waitFor();
   assert.equal(refreshes,1);
   assert.equal(writes.length,1);
   await image('42-logged-out');
   await click(b('登录后点赞'));
   await p.waitForURL('**/login?**');
   assert.equal(new URL(p.url()).searchParams.get('next'),dest);
   assert.equal(writes.length,1);
   expired=false;
   nextLogin=1;
   if(width===390){
     await p.locator('input[type=email]').fill('acceptance@example.test');
     await p.locator('input[type=password]').fill('only-for-ui');
     await click(p.locator('button[type=submit]'));
     await checkState('点赞',0);
     await p.goto('/community');
     await click(p.getByRole('link',{name:'post 98',exact:true}));
     await p.waitForURL('**/community/98');
     await checkState('点赞',0);
     await click(b('点赞'));
     await p.getByText('内容不存在或未公开').first().waitFor();
     await image('42-private-post');
     await p.goBack();
     await p.waitForURL('**/community');
     await p.getByRole('link',{name:'post 1',exact:true}).waitFor();
     await p.getByRole('link',{name:'post 98',exact:true}).waitFor({state:'detached'});
     assert.equal(writes.length,2);
   }
   console.log('PASS width',width,'destination',dest,'attempts',JSON.stringify(writes));
 } finally {
    console.log('timing_ms',JSON.stringify(times));
    await p.close();
 }
}
} finally {await browser.close()}

