import {createRequire} from 'node:module';
import {resolve,join} from 'node:path';
import {readFileSync,existsSync} from 'node:fs';
import {createHash} from 'node:crypto';
import assert from 'node:assert/strict';
const {chromium}=createRequire(resolve('package.json'))('playwright');
const root=process.argv[2], host='https://quantlab.wang',old=process.env.BASELINE==='1';
const cfg=JSON.parse(readFileSync(new URL('./config.json',import.meta.url)));
const index=cfg.sets[old?'live':'published'][2];
const manifest=Object.fromEntries(readFileSync(new URL('../release/'+(old?'live':'publish')+'.sha256',import.meta.url),'utf8').trim().split('\n').map(x=>x.split('  ').reverse()));
const legacy='quantlab-formulas',draft='ql-formula-drafts-71',tdx='tdx_daily_v1',name='旧版同名';
const formula = (id, expression) => ({
  name,
  expression,
  id,
  visibility: 1,
  rule_type: 'stock_select',
  description: '云端原文',
  owner_id: 71,
  formula_profile: tdx,
  created_at: 100,
  updated_at: 200,
});
const records = Array.from({ length: 5 }, (_, i) => formula(11 + i, 'C>' + (201 + i)));
const T = { ...formula('temp-71', 'C>111'), description: '暂存原文' };
const snap = async (p) =>
  p.evaluate(([a, b]) => [localStorage.getItem(a), localStorage.getItem(b)], [legacy, draft]);
const entry = (p, v) => p.locator('article.entry').filter({ has: p.getByText(v, { exact: true }) });
const menu = (p) => p.locator('.ant-select-dropdown:visible:not(.ant-slide-up)');
const keys={[legacy]:JSON.stringify({version:0,state:{formulas:[{...formula('f-123','C>101'),description:'原文'}],extra:42}}),[draft]:JSON.stringify([T])};
const cloud=structuredClone(records),trainings=[],trials=[],writes=[],fetched=new Map();
const digest=data=>createHash('sha256').update(data).digest('hex');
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

await ctx.routeWebSocket('**/*',ws=>{errors.push('blocked websocket');return ws.close()});
await ctx.route('**/*',async route=>{
 const request=route.request(),u=new URL(request.url()),path=u.pathname,method=request.method();
 try{
  assert.equal(u.origin,host);
  if(path.startsWith('/api/')){
   let data={items:[],total:0};
   if(method==='POST'&&path==='/api/v1/trainings'){
    trainings.push(request.postDataJSON());
    return await route.fulfill({json:{code:422,message:'isolated'}});
   }else if(method==='POST'&&path==='/api/v1/formulas/evaluate'){
    trials.push(request.postDataJSON());
    data={plan_type:'FILTER',formula_hash:'fixture',formula_profile:tdx,selection:['600000']};
   }else if(method==='POST'&&path==='/api/v1/formulas/validate'){
    data={valid:true,formula_profile:tdx};
   }else if(method!=='GET'){
    writes.push([method,path]);throw new Error('blocked write');
   }
   if(path.endsWith('/users/me'))data={user:{id:71,username:'fixture'}};
   if(path.endsWith('/formulas/library'))data={items:cloud,total:5};
   if(path.endsWith('/formulas/functions'))data={functions:[],formula_profile:tdx};
   if(path.endsWith('/markets/calendar'))data={items:[{trade_date:'2026-12-10',is_open:true}]};
   if(path.endsWith('/securities'))data={items:[{stock_code:'600000',stock_name:'样本'}],total:1};
   if(path.endsWith('/strategies/plan-support'))data={version:2};
   return await route.fulfill({json:{code:0,data}});
  }
  const doc=request.resourceType()==='document',file=doc?'index.html':path.slice(1);
  if(doc){docs++;assert(['/formulas','/formulas/screener','/formulas/sandbox','/trainings','/strategies/new'].includes(path))}
  assert.equal(method,'GET');assert(!request.headers()['authorization']);assert(Object.hasOwn(manifest,file));
  if(root)return await route.fulfill({path:join(root,file)});
  if(!doc&&fetched.has(file))return await route.fulfill(fetched.get(file));
  const res=await route.fetch({maxRedirects:0,timeout:20000});
  assert.equal(res.status(),200);
  const type=res.headers()['content-type'],body=await res.body();
  assert.equal(digest(body),doc?index:manifest[file]);
  if(doc)assert.match(type,/text\/html/);
  if(file.endsWith('.js'))assert.match(type,/javascript/);
  if(file.endsWith('.css'))assert.match(type,/text\/css/);
  const reply={body,contentType:type};
  if(!doc)fetched.set(file,reply);
  await route.fulfill(reply);
 }catch(e){errors.push([path,e.message.slice(0,140)]);console.error(errors);await route.abort().catch(()=>{})}
});
const p=await ctx.newPage();p.setDefaultTimeout(15000);
p.on('pageerror',e=>errors.push(e.message));
p.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,160))});
const btn=name=>p.getByRole('button',{name,exact:true});
async function visit(url,locator){
 await p.goto(url);await locator.waitFor();
 await p.reload();await locator.waitFor();assert.equal(new URL(p.url()).pathname,url.split('?')[0]);
 assert.deepEqual(errors,[]);console.log('direct and refresh',url);
}
async function train(p, btn, expr, absent = []) {
  await p.goto('/trainings');
  await btn('自定义设置').click();
  const input = p.getByRole('combobox', { name: '选择选股公式' });
  await input.click();
  await input.fill(name);
  await menu(p).locator('.ant-select-item-option').filter({ hasText: 'C>201' }).waitFor();
  for (const x of absent)
    assert.equal(await menu(p).locator('.ant-select-item-option').filter({ hasText: x }).count(), 0);
  await input.fill(expr);
  await menu(p).locator('.ant-select-item-option').filter({ hasText: expr }).click();
  const sent = p.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith('/trainings'));
  await p.getByText('查找可练习的行情', { exact: true }).click();
  const body = (await sent).postDataJSON();
  assert.equal(body.formula_text, expr);
  assert.equal(body.formula_id, undefined);
  assert.equal(body.formulaKey, undefined);
}

await visit('/formulas',p.getByText((old?'6':'7')+' 个公式',{exact:true}));
const before=Object.values(keys);assert.deepEqual(await snap(p),before);
await entry(p,'C>201').waitFor();assert.deepEqual(changes,[]);
if(!old){
 await btn('本地').click();await p.getByText('2 个公式',{exact:true}).waitFor();
 assert.deepEqual((await p.locator('article.entry code').allTextContents()).sort(),['C>101','C>111']);
 for(const [url,placeholder,expr] of [['/formulas/screener','从公式库加载选股公式','C>101'],['/formulas/sandbox','选择已保存的公式…','C>111']]){
  const picker=p.locator('.ant-select').filter({hasText:placeholder}).first();
  await visit(url,picker);await picker.click();
  await menu(p).locator('.ant-select-item-option').filter({hasText:expr}).click();
  await p.locator('.cm-content').filter({hasText:expr}).first().waitFor();
  if(url.endsWith('/sandbox')){
   await p.getByRole('combobox',{name:'搜索股票代码或名称'}).click();
   await menu(p).getByText('600000 样本').click();await p.keyboard.press('Escape');
   await p.getByRole('button',{name:/执行试算/}).click();await p.getByRole('region',{name:'试算结果'}).waitFor();
   assert.equal(trials[0].formula,expr);assert.deepEqual(trials[0].universe,['600000']);
  }
 }
 await visit('/strategies/new?blank=upgrade',p.locator('#title'));
 await p.locator('.wb-preview[title="C>101"]').click();
 await p.locator('.ant-modal:visible pre').filter({hasText:'C>101'}).waitFor();
 await visit('/trainings',btn('自定义设置'));
 await train(p,btn,'C>101');
 await p.goto('/formulas');await btn('本地').click();
 const del=entry(p,'C>101').getByLabel('删除公式'),panel=p.locator('.ant-popconfirm:visible');
 await del.click();const info=await panel.innerText();
 for(const field of [name,'本机共享','C>101','其他账号'])assert(info.includes(field));
 await panel.locator('.ant-btn-default').click();await panel.waitFor({state:'hidden'});
 assert.deepEqual(await snap(p),before);assert.deepEqual(changes,[]);assert.deepEqual(writes,[]);
 await del.click();await panel.locator('.ant-btn-primary').click();
 await entry(p,'C>101').waitFor({state:'hidden'});await p.reload();
 await p.getByText('6 个公式',{exact:true}).waitFor();
 const [shared,temp]=await snap(p),expected=JSON.parse(before[0]);expected.state.formulas=[];
 assert.deepEqual(JSON.parse(shared),expected);assert.equal(temp,before[1]);
 await entry(p,'C>201').waitFor();await btn('本地').click();await entry(p,'C>111').waitFor();
 assert.equal(await entry(p,'C>101').count(),0);
 await train(p,btn,'C>201',['C>101']);assert.deepEqual(trainings.map(x=>x.formula_text),['C>101','C>201']);
 assert.deepEqual(changes,['setItem:'+legacy]);assert.deepEqual(cloud,records);
}
assert.deepEqual(errors,[]);assert.deepEqual(writes,[]);
console.log(JSON.stringify({passed:true,index,old,docs,realAssets:fetched.size,cloud:cloud.length,changes,writes,errors,trial:trials.map(x=>x.formula),training:trainings.map(x=>x.formula_text)}));
}finally{await browser.close()}
