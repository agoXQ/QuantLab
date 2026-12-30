import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {resolve} from 'node:path'
import {createHash} from 'node:crypto'
import {createInterface} from 'node:readline'
const {chromium}=createRequire(resolve('package.json'))('playwright')
const cfg={"base":"926455abf8874c4606466f4b774c7cb6608ce57d","commit":"246c95518a66d9568f3b8a589d6cc3a20efabb9e","batch":"web-feedback-246c9551-01","sha":"4fd9063e538d1496aaa5669f3fb0a37075d387d605ad54192958e66f3b1b556a","sets":{"live":[1475,"2fd706b70d7eefd7b1fd3048d1e86ebdbe4f9610306b5dd7ccbb46c63d971ecf","4bdda04e5ba810bdf9557139480984a0d0c7de593a4954b51bc32fe3326ec16b"],"candidate":[118,"a9dde01f093121be1db81ac503885ac1929e211ade0d69081e26d661b902123a","4034da7bafacca61699d70760a10d8daaad85db3a0bc71949ed2b0149b406909"],"published":[1541,"8cc0590083a7b8b382307ca6b36cee8bcc3221a6a6b06e1a67118b6d5165baef","4034da7bafacca61699d70760a10d8daaad85db3a0bc71949ed2b0149b406909"],"rollback":[1541,"6fc0aef1717dd6a3d00ecfe065431c5e7f2e293b1a2d1b2648e0d24352dd7070","4bdda04e5ba810bdf9557139480984a0d0c7de593a4954b51bc32fe3326ec16b"]},"files":{"QuantLab_logo.jpg":"8ebcf2aad0bed918feeb5bab5cf8dc8c2b08bf1dec60634abbc1be18270938a8","assets/StrategyList-DEG4tBmK.js":"e78db10f96f201a69952889dcbd3e2d1d7abe61d8858c5d8ce55a5dcbc59e775","assets/antd-DQB0YuUS.js":"b30bd78e8947d9f516c2af1b0dae69db21f5576cdd289e67c7e4ee73f7ec516e","assets/codemirror-D4ETpFPT.js":"0099a6b93e86832af63cec85846bf06700646329c6ae9b2a231413b0bb0119ce","assets/index-COBdYcYk.js":"68cc222437f19eb9592b780b6e537c7f3ab8cbc0abb8327752150ce8dd64d49e","assets/index-CdDqX4ip.css":"59816196e4d3bfe21b6687380bc31eac2aa7ddafd291b2210d90649a24fd9d20","assets/StrategyList-CyY4MPCx.js":"480be90776eead2f868b729c46b3e5766587df04b1e6075f91d990664c334c6e","assets/index-BvnPNO_Q.js":"d18336ba48454aec730d8f2445257a70b47c13e6dc6ee61d255650c98b96ff7b"},"scope":"c7300566a5d77cb6ac5379962fee44734d22f42cde9641a747edeaa41cf5156d","receipt":"fb1122e841af6df27e3c9baed25fcae3d956197ac6aa0c5f021e688dbf41686d","site":"17ab4b0f42b75805c7c59c2b75d307f6c3b36ffdf58b44984a759d71c72a55ac"}
const site='https://quantlab.wang', hash=buf=>createHash('sha256').update(buf).digest('hex')
const emit=msg=>console.log(JSON.stringify(msg))
const browser=await chromium.launch()
const tabs={}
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
 tabs[which]={page,errors,state,docs:()=>docs}
 return {which,h,dim,docs}
}
async function jump(which,target){
 const {page,docs,errors,state}=tabs[which],key=which==='live'?'assets/StrategyList-DEG4tBmK.js':'assets/StrategyList-CyY4MPCx.js'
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
 return {which,target,key,sha,entry,spaLogo,refreshedLogo,logoSha,navAborts:state.aborts,singleDocument:true,heading:'策略研究'}
}
try{
 for await(const line of createInterface({input:process.stdin})){
  const [cmd,a,b]=line.split(' ')
  if(cmd==='end')break
  try{emit({ok:true,cmd,result:cmd==='open'?await open(a):await jump(a,b)})}
  catch(e){emit({ok:false,cmd,error:e.message.slice(0,350),errors:tabs[a]?.errors||[]});}
 }
}finally{await browser.close()}
