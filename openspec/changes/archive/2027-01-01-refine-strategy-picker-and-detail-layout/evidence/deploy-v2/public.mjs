import {createRequire} from 'node:module'
import assert from 'node:assert/strict'
import {createInterface} from 'node:readline'
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright')
const b=await chromium.launch()
const baseURL='https://quantlab.wang'
const bad=[]
async function open(expected){
 const p=await b.newPage({baseURL,viewport:{width:977,height:665}})
 p.setDefaultTimeout(15000)
 p.on('pageerror',e=>bad.push(e.message.slice(0,140)))
 p.on('response',r=>{
  const u=new URL(r.url())
  if(u.origin!==baseURL)return
  if(['script','stylesheet'].includes(r.request().resourceType())) {
   if(!r.ok() || !/javascript|css/.test(r.headers()['content-type']))bad.push([u.pathname,r.status()])
  }
  if(u.pathname.startsWith('/api/v1/strategies') && !r.ok())bad.push([u.pathname,r.status()])
  if(u.pathname.startsWith('/api/'))console.log('API',r.status(),u.pathname)
 })
 await p.goto('/strategies?tab=square')
 const entry=await p.locator('script[type=module]').first().getAttribute('src')
 console.log('ENTRY',entry)
 assert.equal(entry,expected)
 const card=p.locator('article.entry').filter({hasText:'单策略'}).first()
 await card.waitFor()
 assert.equal(await card.getByRole('button',{name:/分享|编辑/}).count(),0)
 console.log('SQUARE',await p.locator('article.entry').count())
 return async (mode)=>{
   await card.getByText('详情',{exact:true}).click()
   await p.waitForURL(/\/strategies\/\d+/)
   console.log('DETAIL',new URL(p.url()).pathname)
   await p.getByText('公式预览',{exact:true}).first().waitFor()
   if(mode==='fresh'){
    await p.reload()
    await p.getByText('公式预览',{exact:true}).first().waitFor()
    await p.getByText('版本表现对比',{exact:true}).first().waitFor()
    assert.doesNotMatch(await p.locator('body').innerText(),/信号跟踪|关联训练|训练胜率/)
    console.log('TABS',await p.locator('[aria-label="公式类别"] button').count())
   }
   assert.deepEqual(bad,[])
   console.log('OK',mode)
 }
}
try{
 const old=await open('/assets/index-DQ34sDau.js')
 if(process.argv[2]==='live'){
  console.log('READY')
  const reader=createInterface({input:process.stdin})
  for await(const msg of reader){assert.equal(msg,'VERIFY');break}
  await old('old-tab')
  await (await open('/assets/index-BoNxwGPV.js'))('fresh')
 } else await old('baseline')
} finally {await b.close()}
