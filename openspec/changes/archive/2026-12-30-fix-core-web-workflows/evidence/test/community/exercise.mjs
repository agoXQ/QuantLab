import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {join} from 'node:path';
const {chromium} = createRequire(join(process.cwd(),'package.json'))('playwright');
const {COMMUNITY_GATEWAY:gateway,COMMUNITY_BASE_URL:baseURL,ACCOUNT_A,EVIDENCE}=process.env;
for (const url of [baseURL,gateway]) assert.match(url,/^http:\/\/127\.0\.0\.1:\d+$/);
const browser=await chromium.launch();
try {
for (const width of [1366,851,390]) {
 const page=await browser.newPage({baseURL,hasTouch:width===390,viewport:{width,height:width===390?844:768}});
 page.setDefaultTimeout(9000);
 const btn=name=>page.getByRole('button',{name,exact:true}).first();
 const click=el=>width===390?el.tap():el.click();
 const image=id=>page.screenshot({path:join(EVIDENCE,id+'-'+width+'.png'),animations:'disabled'});
 const state=async (name,count)=>page.waitForFunction(([name,count])=>{
    const el=document.querySelector('button[aria-label$="'+name.slice(-2)+'"]');
    return el&&!el.disabled&&el.getAttribute('aria-label')===name&&el.textContent.trim().endsWith(String(count));
 },[name,count]);
 const trace=[];
 let mode='', release;
 const blocked=new Promise(resolve=>{release=resolve});
 await page.addInitScript(accessToken=>{
   localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:1,accessToken,refreshToken:'test-1',isAuthenticated:true},version:0}));
 },ACCOUNT_A);
 await page.route('**/api/v1/**',async route=>{
   const req=route.request();
   const {pathname,search}=new URL(req.url());
   if(!pathname.startsWith('/api/v1/community/')) return route.fulfill({json:{code:0,data:{items:[]}}});
   if(pathname.endsWith('/reactions')&&mode==='offline'){
     trace.push('re-read dropped');return route.abort();
   }
   const write=req.method()!=='GET';
   if(write){
      trace.push(req.method()+' '+pathname.slice('/api/v1/community/'.length)+' '+mode);
      if(mode==='reject')return route.fulfill({status:400,json:{code:10001,message:'invalid parameter'}});
      if(mode==='drop-request')return route.abort();
   }
   const response=await route.fetch({url:gateway+pathname+search});
   if(pathname.endsWith('/reactions'))trace.push('GET reactions '+response.status());
   if(write&&mode==='hold')await blocked;
   if(write&&mode==='drop-response'){
      assert.equal(response.status(),204);
      mode='offline';return route.abort();
   }
   return route.fulfill({response});
 });
 try{
   await page.goto('/community');
   await state('收藏',1);
   mode='hold';
   await click(btn('收藏'));
   await page.getByText('核对中…').first().waitFor();
   assert.ok(await btn('收藏').isDisabled());
   await btn('收藏').evaluate(el=>el.click());
   await image('39-inflight');
   release();
   await state('取消收藏',2);
   assert.equal(trace.filter(s=>s.startsWith('POST')).length,1);
   mode='';
   await click(page.getByRole('link',{name:'post 1',exact:true}));
   await state('取消收藏',2);
   await click(btn('取消收藏'));
   await state('收藏',1);
   await click(page.getByRole('button',{name:/返回社区/}));
   await state('收藏',1);
   await page.reload();
   await state('收藏',1);
   await click(page.getByRole('link',{name:'post 1',exact:true}));
   await state('收藏',1);
   await click(btn('收藏'));
   await state('取消收藏',2);
   const draft=page.getByRole('textbox',{name:'评论内容'});
   await draft.fill('草稿保持');
   const pos=await page.evaluate(()=>document.scrollingElement.scrollTop);
   await click(btn('点赞'));
   await state('取消点赞',1);
   assert.equal(await draft.inputValue(),'草稿保持');
   assert.equal(await page.evaluate(()=>document.scrollingElement.scrollTop),pos);
   await click(page.getByRole('button',{name:/返回社区/}));
   await state('取消点赞',1);
   await click(btn('取消点赞'));
   await state('点赞',0);
   await click(page.getByRole('link',{name:'post 1',exact:true}));
   await state('点赞',0);
   await state('取消收藏',2);
   mode='reject';
   await click(btn('取消收藏'));
   await page.getByText('操作未完成，请重试').first().waitFor();
   await state('取消收藏',2);
   await state('点赞',0);
   mode='drop-request';
   const check=page.waitForResponse(r=>r.url().includes('/reactions?'));
   await click(btn('取消收藏'));
   await check;
   await state('取消收藏',2);
   mode='drop-response';
   await click(btn('取消收藏'));
   const retry=btn('状态未知，重新核对');
   await retry.waitFor();
   assert.ok(await btn('取消收藏').isDisabled());
   assert.ok(await btn('点赞').isDisabled());
   await image('41-recheck');
   mode='';
   await click(retry);
   await state('收藏',1);
   await state('点赞',0);
   assert.equal(trace.filter(s=>s.startsWith('DELETE')).length,5);
   console.log('PASS 37–41 width',width);
 } finally {
    console.log('sequence',JSON.stringify(trace));
    await page.close();
 }
}
} finally{await browser.close()}

