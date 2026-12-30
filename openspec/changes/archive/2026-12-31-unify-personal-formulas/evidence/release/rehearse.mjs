import {createRequire} from 'node:module';
import {resolve,join} from 'node:path';
import {readFileSync,existsSync} from 'node:fs';
import {createHash} from 'node:crypto';
import assert from 'node:assert/strict';
const {chromium}=createRequire(resolve('package.json'))('playwright');
const root=process.argv[2], host='https://formula-rehearsal.invalid';
const digest=data=>createHash('sha256').update(data).digest('hex');
const sample={name:'同名',rule_type:'stock_select',visibility:1,description:'测试',formula_profile:'tdx_daily_v1',created_at:123,updated_at:456};
const keys={'quantlab-formulas':JSON.stringify({version:0,state:{formulas:[{...sample,id:'f-123',expression:'C>10'}],extra:42}}),
 'ql-formula-drafts-71':JSON.stringify([{...sample,id:'temp-1',expression:'C>11'}])};
const browser=await chromium.launch();
try {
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
 const file=document?'index.html':path.slice(1);
 if(!/^[A-Za-z0-9_./-]+$/.test(file)||file.includes('..'))return route.abort();
 let version=live;
 if(file.startsWith('assets/')&&!existsSync(join(root,live,file)))version=live==='old'?'new':'old';
 const f=join(root,version,file);
 if(!existsSync(f)){errors.push(file);return route.abort()}
 if(file.includes('/FormulaScreener-'))assets.push({live,version,file});
 return route.fulfill({path:f,headers:{'cache-control':'no-store'}});
});
const p=await ctx.newPage();p.setDefaultTimeout(9000);
p.on('pageerror',e=>errors.push(e.message));
async function verify(){
 const raw=await p.evaluate(ks=>Object.fromEntries(ks.map(k=>[k,localStorage.getItem(k)])),Object.keys(keys));
 assert.deepEqual(raw,keys); assert.deepEqual(changes,[]);assert.deepEqual(errors,[]);
}
async function library(){
 const entry=await p.goto('/formulas');
 assert.equal(digest(await entry.body()),digest(readFileSync(join(root,live,'index.html'))));
 await p.getByText((live==='old'?'2':'3')+' 个公式',{exact:true}).waitFor();
 const shown=await p.locator('article.entry code').allTextContents();
 assert.deepEqual(shown.sort(),live==='old'?['C>11','C>20']:['C>10','C>11','C>20']);
 await verify();
 console.log(live,'library',shown,'storage intact');
}
await library();
for(const next of ['new','old']){
 const original=live,count=docs;
 live=next;
 await p.getByRole('button',{name:/公式选股/}).first().click();
 await p.getByRole('button',{name:'开始选股'}).waitFor();
 assert.equal(docs,count);
 assert.equal(assets.at(-1)?.version,original);
 assert.equal(assets.at(-1)?.live,next);
 console.log('existing tab after switch',assets.at(-1));
 await verify();await library();
}
live='new';await library();
console.log('PASS', {docs,changes,errors});
}finally{await browser.close()}
