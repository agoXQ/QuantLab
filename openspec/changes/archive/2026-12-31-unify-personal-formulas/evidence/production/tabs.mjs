import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {resolve} from 'node:path'
import {createHash} from 'node:crypto'
import {createInterface} from 'node:readline'
const {chromium}=createRequire(resolve('package.json'))('playwright')
import {readFileSync} from 'node:fs'
const cfg=JSON.parse(readFileSync(new URL('./config.json',import.meta.url)))
const site='https://quantlab.wang', hash=buf=>createHash('sha256').update(buf).digest('hex')
const emit=msg=>console.log(JSON.stringify(msg))
const browser=await chromium.launch()
const tabs={}
async function warm(which) {
 const host=site;
 const sample={name:'同名',rule_type:'stock_select',visibility:1,description:'测试',formula_profile:'tdx_daily_v1',created_at:123,updated_at:456};
const keys={'quantlab-formulas':JSON.stringify({version:0,state:{formulas:[{...sample,id:'f-123',expression:'C>10'}],extra:42}}),
 'ql-formula-drafts-71':JSON.stringify([{...sample,id:'temp-1',expression:'C>11'}])};

 const ctx=await browser.newContext({baseURL:host,serviceWorkers:'block'});
const errors=[],changes=[],assets=[];
let live='old',docs=0;
await ctx.exposeFunction('recordWrite',key=>changes.push(key));
await ctx.addInitScript(data=>{
 if(!localStorage.getItem('quantlab-auth')){
  localStorage.setItem('quantlab-auth',JSON.stringify({state:{userId:71,accessToken:'fixture',refreshToken:'fixture',isAuthenticated:true},version:0}));
  for(const [k,v] of Object.entries(data))localStorage.setItem(k,v);
 }
 for(const op of ['removeItem','clear','setItem']){
  const raw=Storage.prototype[op];
  Storage.prototype[op]=function(...args){
   if(this===localStorage&&(op==='clear'||Object.hasOwn(data,args[0])))window.recordWrite(op+':'+args[0]);
   return raw.apply(this,args);
  };
 }
},keys);
await ctx.route('**/*',async route=>{
 const request=route.request(),u=new URL(request.url()),path=u.pathname;
 if(u.origin!==host||request.method()!=='GET'){errors.push([request.method(),path]);return route.abort()}
 if(path.startsWith('/api/')){
  let data={items:[],total:0};
  if(path.endsWith('/users/me'))data={user:{id:71,username:'fixture'}};
  if(path.endsWith('/formulas/library'))data={items:[{...sample,id:1,expression:'C>20',owner_id:71}],total:1};
  if(path.endsWith('/formulas/functions'))data={functions:[],formula_profile:'tdx_daily_v1'};
  if(path.endsWith('/markets/calendar'))data={items:[{trade_date:'2026-12-10',is_open:true}]};
  return route.fulfill({json:{code:0,data}});
 }
 const document=request.resourceType()==='document';
 if(document)docs++;

 if(request.headers()['authorization']){errors.push('unexpected authorization');return route.abort()}
 return route.continue();
 });
 const p=await ctx.newPage();p.setDefaultTimeout(18000);
 p.on('pageerror',e=>errors.push(e.message));
 p.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,100))});
 async function verify(){
  const raw=await p.evaluate(ks=>Object.fromEntries(ks.map(k=>[k,localStorage.getItem(k)])),Object.keys(keys));
  assert.deepEqual(raw,keys); assert.deepEqual(changes,[]);assert.deepEqual(errors,[]);
 }
 async function library(version,reload){
  const entry=reload?await p.reload():await p.goto('/formulas');
  assert.equal(hash(await entry.body()),cfg.sets[version][2]);
  const fresh=version==='published';
  await p.getByText((fresh?'3':'2')+' 个公式',{exact:true}).waitFor();
  const shown=await p.locator('article.entry code').allTextContents();
  assert.deepEqual(shown.sort(),fresh?['C>10','C>11','C>20']:['C>11','C>20']);
  await verify();
  return shown;
 }
 const before=await library(which,false);
 return async target=>{
  const key='assets/FormulaScreener-'+(which==='live'?'cS2yrLoC':'CUlzkMC-')+'.js';
  const lazy=p.waitForResponse(site+'/'+key);
  await p.getByRole('button',{name:/公式选股/}).first().click();
  const response=await lazy;
  assert.equal(response.status(),200);
  assert.match(response.headers()['content-type'],/javascript/);
  assert.equal(hash(await response.body()),cfg.files[key]);
  await p.getByRole('button',{name:'开始选股'}).waitFor();
  assert.equal(docs,1);await verify();
  const after=await library(target,false);
  assert.equal(docs,2);
  return {before,after,key,changes,errors};
 }
}
async function open(which){
 const errors=[],state={nav:null,aborts:[]}
 const ctx=await browser.newContext({baseURL:site,serviceWorkers:'block'})
 const page=await ctx.newPage()
 page.setDefaultTimeout(18000)
 let docs=0
 await ctx.route('**/*',route=>{
  const req=route.request()
  if(req.method()!=='GET'||new URL(req.url()).origin!==site||req.headers()['authorization']){errors.push('unexpected request');return route.abort()}
  if(req.resourceType()==='document')docs++
  return route.continue()
 })
 page.on('pageerror',e=>errors.push(e.message))
 page.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,100))})
 page.on('requestfailed',r=>{
  if(state.nav && r.url()===site+'/QuantLab_logo.jpg' && r.failure()?.errorText==='net::ERR_ABORTED')state.aborts.push({nav:state.nav,at:new URL(page.url()).pathname,reason:'net::ERR_ABORTED'})
  else errors.push([new URL(r.url()).pathname,r.failure()?.errorText])
 })
 page.on('response',r=>{if(r.status()!==200)errors.push([new URL(r.url()).pathname,r.status()])})
 const doc=await page.goto('/welcome')
 const h=hash(await doc.body())
 assert.equal(h,cfg.sets[which][2])
 await page.getByRole('heading',{name:'练交易，验证策略'}).first().waitFor()
 await page.waitForLoadState('networkidle')
 const img=page.locator('img[src*="QuantLab_logo.jpg"]:visible').first()
 await img.waitFor()
 const dim=await img.evaluate(async el=>{await el.decode();return [el.naturalWidth,el.naturalHeight,el.getBoundingClientRect().width]})
 assert(dim.every(x=>x>0))
 assert.equal(docs,1)
 assert.deepEqual(errors,[])
 tabs[which]={page,errors,state,docs:()=>docs,formula:await warm(which)}
 return {which,h,dim,docs}
}
async function jump(which,target){
 const {page,docs,errors,state}=tabs[which],key=which==='live'?'assets/StrategyList-CyY4MPCx.js':'assets/StrategyList-BqGZp9Nz.js'
 const logo=async()=>{
  const img=page.locator('img[src*="QuantLab_logo.jpg"]:visible').first()
  await img.waitFor()
  const dims=await img.evaluate(async el=>{await el.decode();return [el.naturalWidth,el.naturalHeight,el.getBoundingClientRect().width]})
  assert(dims.every(x=>x>0))
  return dims
 }
 state.nav='welcome to strategy'
 const lazy=page.waitForResponse(site+'/'+key)
 await page.getByRole('navigation',{name:'网站导航'}).getByRole('link',{name:'策略广场'}).click()
 const res=await lazy
 assert.equal(res.status(),200)
 assert.match(res.headers()['content-type'],/javascript/)
 const sha=hash(await res.body())
 assert.equal(sha,cfg.files[key])
 await page.getByRole('heading',{name:'策略研究'}).first().waitFor()
 await page.waitForLoadState('networkidle')
 const spaLogo=await logo()
 assert.equal(docs(),1)
 state.nav='strategy reload'
 const next=await page.reload()
 const entry=hash(await next.body())
 assert.equal(entry,cfg.sets[target][2])
 await page.getByRole('heading',{name:'策略研究'}).first().waitFor()
 await page.waitForLoadState('networkidle')
 const refreshedLogo=await logo()
 state.nav=null
 const probe=await page.request.get(site+'/QuantLab_logo.jpg',{maxRedirects:0})
 assert.equal(probe.status(),200)
 assert.match(probe.headers()['content-type'],/image\/jpeg/)
 const logoSha=hash(await probe.body())
 assert.equal(logoSha,cfg.files['QuantLab_logo.jpg'])
 assert.equal(docs(),2)
 assert.deepEqual(errors,[])
 return {formula:await tabs[which].formula(target),which,target,key,sha,entry,spaLogo,refreshedLogo,logoSha,navAborts:state.aborts,singleDocument:true,heading:'策略研究'}
}
try{
 for await(const line of createInterface({input:process.stdin})){
  const [cmd,a,b]=line.split(' ')
  if(cmd==='end')break
  try{emit({ok:true,cmd,result:cmd==='open'?await open(a):await jump(a,b)})}
  catch(e){emit({ok:false,cmd,error:e.message.slice(0,350),errors:tabs[a]?.errors||[]});}
 }
}finally{await browser.close()}
