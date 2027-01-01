import fs from 'node:fs'
import assert from 'node:assert/strict'
import {randomBytes} from 'node:crypto'
import {createRequire} from 'node:module'
const root=process.env.ROOT
const { chromium }=createRequire(root+'-f-retest/package.json')('playwright')
const site=fs.readFileSync(root+'-output/origin','utf8')
assert.match(site,/^https:\/\/127\.0\.0\.1:\d+$/)
const browser=await chromium.launch()
let phase='start'
try {
const ctx=async(width,touch=false)=>browser.newContext({baseURL:site,ignoreHTTPSErrors:true,viewport:{width,height:840},hasTouch:touch,isMobile:touch})
const ac=await ctx(1366)
const admin=await ac.newPage()
const pw=randomBytes(18).toString('hex')
const fresh=randomBytes(18).toString('hex')
const email=n=>'browser'+n+'@example.org'
for(let i=1;i<=3;++i){
 const res=await ac.request.post('/api/v1/users/register',{data:{username:'webqa'+i,email:email(i),password:pw}})
 assert.equal(res.status(),201)
}
async function login(c,i,password=pw) {
 const res=await c.request.post('/api/v1/users/login',{data:{email:email(i),password}})
 assert.equal(res.status(),200)
 const {data}=await res.json()
 assert.equal(Number(data.user_id),i)
 return {userId:i,accessToken:data.access_token,refreshToken:data.refresh_token,isAuthenticated:true}
}
const auth=await login(ac,1)
await admin.addInitScript(auth=>{
 localStorage.setItem('quantlab-auth',JSON.stringify({state:auth,version:0}))
 // Isolate the clipboard from the workstation, while exercising the one-shot UI.
 Object.defineProperty(navigator,'clipboard',{value:{writeText: async value=>{window.handoff=value}}})
},auth)
phase='administrator workflow'
await admin.goto('/admin/password-reset')
await admin.getByLabel('注册邮箱').fill(email(3))
await admin.getByRole('button',{name:'查询账号'}).click()
await admin.getByLabel('核验方式').selectOption('PRIOR_PRIVATE')
await admin.getByLabel('已核验',{exact:false}).check()
await admin.getByLabel('管理员当前密码').fill(pw)
await admin.getByRole('button',{name:'生成重置链接'}).click()
await admin.getByRole('button',{name:'复制链接'}).click()
await admin.getByText(/已复制/).waitFor()
const link=await admin.evaluate(()=>window.handoff)
assert(link.startsWith(site+'/reset-password#token='))
const key=link.split('=')[1]
assert.equal(await admin.getByRole('button',{name:'复制链接'}).count(),0)
async function clean(page) {
 const s=await page.evaluate(()=>[JSON.stringify(localStorage),JSON.stringify(sessionStorage),JSON.stringify(history.state),document.body.innerHTML,location.href].join(' '))
 for(const x of [key,pw,fresh])assert(!s.includes(x))
}
await clean(admin)
console.log('Real HTTPS admin page, verification, one-shot handoff, no DOM/history/storage secret PASS')
phase='JS disabled preview'
const bot=await browser.newContext({javaScriptEnabled:false,ignoreHTTPSErrors:true})
const chat=await bot.newPage()
let requests=0
chat.on('request',r=>{if(r.url().includes('/api/'))requests++})
const landing=await chat.goto(link)
assert.equal(landing.status(),200)
assert.equal(landing.headers()['cache-control'],'no-store')
assert.equal(landing.headers()['referrer-policy'],'no-referrer')
assert(landing.headers()['content-security-policy'].includes("frame-ancestors 'none'"))
assert.equal(requests,0)
const leaks=[]
for(const width of [1280,320,390]){
 phase='preview '+width
 const user=await ctx(width,width<500)
 const u=await user.newPage()
 let writes=0
 u.on('request',r=>{
 if(!r.url().startsWith(site+'/')||r.url().includes(key)||r.headers().referer)leaks.push('origin or referrer')
 if(r.url().endsWith('/complete'))writes++
 })
 await u.goto(link)
 const input=u.getByLabel('新密码',{exact:true})
 await input.waitFor()
 await clean(u)
 assert(await u.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1))
 if(width===1280){
  await u.reload()
  await u.getByText(/链接无效/).waitFor()
  await u.goto(link)
  await input.waitFor()
 }
 if(width!==390){assert.equal(writes,0);continue}
 await input.fill(fresh)
 await u.getByLabel('确认新密码').fill(fresh)
 await u.getByRole('button',{name:'确认重置'}).tap()
 await u.getByText(/密码已重置/).waitFor()
 assert.equal(writes,1)
 await clean(u)
 assert(!(await u.evaluate(()=>JSON.parse(localStorage.getItem('quantlab-auth')||'{}').state?.isAuthenticated)))
 await u.goto(link)
 await u.getByText(/链接无效/).waitFor()
 assert.equal(writes,1)
 await login(user,3,fresh)
}
assert.equal(leaks.length,0)
console.log('JS-off preview 0 APIs, CSP/Referrer/Cache, desktop reload+reopen, 320px, mobile touch submit, 1 write, no third party, no auto login, re-login and replay PASS')
} catch(e) {console.log('FAILED phase',phase,'class',e.name,'line',e.stack.split('\n').find(x=>x.includes('tls_browser.mjs'))?.split('mjs:').pop()); process.exitCode=1}
finally{await browser.close()}
