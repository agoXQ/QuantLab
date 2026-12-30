import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {resolve} from 'node:path'
const {chromium}=createRequire(resolve('package.json'))('playwright')
const base=new URL(process.env.BASE_URL)
assert.equal(base.href,base.origin+'/')
const local=base.origin==='http://127.0.0.1:51999'
assert(base.origin==='https://quantlab.wang')
const baseline=process.env.BASELINE==='1'
const log=o=>console.log(JSON.stringify(o))
const failures=[], requests=[]
const browser=await chromium.launch()
async function open(width){
  const ctx=await browser.newContext({baseURL:base.origin,serviceWorkers:'block',viewport:{width,height:width===390?844:768},hasTouch:width===390})
  await ctx.routeWebSocket('**/*',ws=>{failures.push('websocket blocked');return ws.close()})
  await ctx.route('**/*',async route=>{
    const req=route.request(),u=new URL(req.url()), path=u.pathname,api=path.startsWith('/api/')
    try{
      assert.equal(u.origin,base.origin)
      assert.equal(req.method(),'GET')
      assert(!req.headers()['authorization'])
      if (!api) return await route.continue()
      const res=await route.fetch({maxRedirects:0,timeout:15000})
      assert.equal(res.status(),200,path+' status '+res.status())
      const type=res.headers()['content-type']||''
      if(req.resourceType()==='document')assert.match(type,/text\/html/)
      if(req.resourceType()==='script')assert.match(type,/javascript/)
      if(req.resourceType()==='stylesheet')assert.match(type,/text\/css/)
      if(api){assert.equal((await res.json()).code,0,path+' business error');requests.push(path)}
      await route.fulfill({response:res})
    }catch(e){failures.push(path+' '+e.message);await route.abort().catch(()=>{})}
  })
  const p=await ctx.newPage()
  p.on('response',r=>{
    let type=r.headers()['content-type']||''
    if(r.status()!==200 || (r.request().resourceType()==='script'&&!type.includes('javascript'))||(r.request().resourceType()==='stylesheet'&&!type.includes('text/css')))failures.push('http '+r.status()+' '+new URL(r.url()).pathname)
  })
  p.setDefaultTimeout(14000)
  p.on('pageerror',e=>failures.push(e.message))
  p.on('console',m=>{if(m.type()==='error')failures.push(m.text().slice(0,160))})
  p.on('requestfailed',req=>{const msg=req.failure()?.errorText, path=new URL(req.url()).pathname;log({path,msg});failures.push(path+' '+msg)})
  return p
}
const settle=async p=>{
 await p.waitForLoadState('networkidle')
 await p.evaluate(async()=>{for(const img of document.images)if(img.src.endsWith('/QuantLab_logo.jpg')){await img.decode();if(!img.naturalWidth)throw Error('logo')}})
}
const get=async(p,path)=>{const res=await(path?p.goto(path):p.reload());assert.equal(res.status(),200);await settle(p)}
const waitAPI=(p,path)=>p.waitForResponse(r=>new URL(r.url()).pathname.startsWith("/api/")&&new URL(r.url()).pathname.endsWith(path)).then(r=>r.json()).then(j=>{assert.equal(j.code,0);return j.data})
async function guest(){
 const p=await open(1366)
 for(const path of ['/rankings','/strategies','/unavailable-guest-check']){
  for(const reload of [false,true]){
   const api=path==='/rankings'?waitAPI(p,'/rankings'):path==='/strategies'?waitAPI(p,'/research/assets'):null
   await get(p,reload?null:path)
   assert.equal(new URL(p.url()).pathname,path)
   if(path==='/rankings'){
    const data=await api
    await p.getByRole('heading',{name:'排行榜',exact:true}).waitFor()
    if(data.items?.length){
     const rows=p.locator('tbody tr.ant-table-row')
     await rows.first().waitFor()
     const n=await rows.count()
     assert.equal(n,Math.min(data.items.length,20))
     const label=await p.locator('thead th').nth(3).innerText()
     if(!baseline)assert.equal(label,'收益评分')
     const cells=await rows.evaluateAll(rs=>rs.map(r=>[r.cells[3].innerText,r.cells[6].innerText,getComputedStyle(r.cells[6].querySelector('span')).color]))
     if(!baseline)for(const [i,cell] of cells.entries()){
       const {score,max_drawdown:d=0}=data.items[i]
       assert.deepEqual(cell,[(Number.isFinite(score)?score:0).toFixed(1),Number.isFinite(d)?Math.abs(d*100).toFixed(2)+'%':'—','rgb(139, 148, 158)'])
     }
     log({path,reload,n,label,sample:cells[0]})
    }else{await p.getByText('暂无排行数据').waitFor();log({path,reload,empty:true,metrics:'UNTESTED'});assert.fail('no ranking data')}
   }else if(path==='/strategies'){
    const data=await api
    await p.getByRole('heading',{name:'策略研究',exact:true}).waitFor()
    await p.getByRole('tab',{name:'策略广场',selected:true}).waitFor()
    assert(!data.warnings?.length)
    const n=data.items?.length||0
    if(n){await p.locator('article.entry').nth(n-1).waitFor();assert.equal(await p.locator('article.entry').filter({hasText:'公开 ·'}).count(),n)}
    else await p.getByText('暂无匹配的策略').waitFor()
    log({path,reload,publicStrategies:n})
   }else{
    await p.getByText('404',{exact:true}).waitFor()
    if(!baseline)await p.getByText('页面不存在',{exact:true}).waitFor()
    if(reload&&!baseline){
     await p.getByRole('button',{name:'返回首页'}).click()
     await p.waitForURL(base.origin+'/')
     await p.locator('.welcome-hero h1').waitFor();await settle(p)
    }
    log({path,reload,after:new URL(p.url()).pathname})
   }
  }
 }
 for(const path of ['/formulas','/trainings','/backtests','/portfolios']){
  await get(p,path)
  await p.locator('.login-page input[type=password]').waitFor()
  const url=new URL(p.url())
  assert.equal(url.pathname,'/login')
  assert.equal(url.searchParams.get('next'),path)
  log({path,login:url.pathname+url.search})
 }
 await settle(p);await p.context().close()
}
async function stocks(width){
 const p=await open(width), mobile=width===390
 const act=el=>mobile?el.tap():el.click()
 const rows=p.locator('.stock-links li a')
 const directory=async q=>{
  await p.getByRole('heading',{name:'所有股票',exact:true}).waitFor()
  await rows.nth(2).waitFor()
  const url=new URL(p.url())
  assert.equal(url.pathname,'/markets/stocks')
  assert.equal(url.searchParams.get('q')||'',q)
  assert.equal(await p.getByLabel('搜索股票').inputValue(),q)
 }
 await get(p,'/markets/stocks'); await directory('')
 await get(p); await directory('')
 const searched=p.waitForResponse(r=>new URL(r.url()).pathname.endsWith('/securities')&&new URL(r.url()).searchParams.get('keyword')==='6000')
 await p.getByLabel('搜索股票').fill('6000')
 await searched;await settle(p)
 await rows.nth(2).waitFor()
 const codes=await rows.evaluateAll(rs=>rs.slice(0,3).map(a=>new URL(a.href).pathname.split('/').pop()))
 assert.equal(new Set(codes).size,3)
 assert(codes.every(x=>/^\d{6}$/.test(x)&&x.includes('6000')))
 const detail=async code=>{
   await p.waitForURL(u=>u.pathname==='/markets/'+code)
   await p.locator('canvas').first().waitFor()
   await p.locator('.stock-board-back').waitFor();await settle(p)
   if(!mobile)await p.locator('.stock-sidebar a[aria-current=page]').filter({hasText:code}).waitFor()
 }
 await act(rows.nth(1));await detail(codes[1])
 await act(p.getByRole('button',{name:'下一只',exact:true}));await detail(codes[2])
 await get(p);await detail(codes[2])
 await act(p.locator('.stock-board-back'));await directory('6000')
 assert((await rows.nth(2).getAttribute('href')).includes(codes[2]))
 log({width,mode:mobile?'touch':'click',direct:true,refresh:true,from:codes[1],to:codes[2],back:new URL(p.url()).search})
 await settle(p);await p.context().close()
}
try{
 log({base:base.origin,localMock:local,baseline})
 await guest()
 await stocks(1366)
 await stocks(390)

 assert.deepEqual(failures,[])
 log({passed:true,requests:requests.length})
}finally{log({failures});await browser.close()}


