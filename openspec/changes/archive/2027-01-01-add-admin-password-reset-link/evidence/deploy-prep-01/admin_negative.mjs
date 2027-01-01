import { createRequire } from 'node:module'
import { pathToFileURL } from 'node:url'
import { strict as assert } from 'node:assert'
const root=process.env.ROOT+'-f-retest'
const use=createRequire(root+'/package.json')
const {chromium}=use('playwright')
const {preview}=await import(pathToFileURL(use.resolve('vite')))
const server=await preview({root,configFile:false,preview:{host:'127.0.0.1',port:0}})
const origin=server.resolvedUrls.local[0]
const b=await chromium.launch()
try {
const p=await b.newPage({baseURL:origin})
p.setDefaultTimeout(7000)
const calls=[]
let reply=0
await p.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({version:0,state:{accessToken:'synthetic',refreshToken:'local',isAuthenticated:true,userId:1}})))
await p.route('**/api/v1/**',async route=>{
 const req=route.request(),url=new URL(req.url())
 if(!url.pathname.includes('password-reset/'))return route.fulfill({json:{code:0,data:{enabled:false}}})
 const op=url.pathname.split('/').at(-1)
 calls.push(op)
 const data={target_id:'3',email_hint:'s***@example.org',username_hint:'s***',proof:'fixture',proof_until:new Date(Date.now()+300000).toISOString(),eligible:true,found:true}
 if(op==='lookup'){
  reply++
  await new Promise(resolve=>setTimeout(resolve,400))
  if(reply===3)return route.fulfill({status:401,json:{code:401,reason:'LOGIN_REQUIRED'}})
  if(reply===2)data.latest={issue_id:'fixture',state:'PENDING',expires_at:new Date(Date.now()+60000).toISOString(),next_issue_at:new Date(Date.now()+50000).toISOString()}
 }
 if(op==='issue')return route.fulfill({status:403,json:{code:403,reason:'REAUTH_FAILED'}})
 if(op==='revoke')return route.abort()
 return route.fulfill({json:{code:0,data:op==='access'?{enabled:true}:data}})
})
await p.goto('/admin/password-reset')
const email=p.getByLabel('注册邮箱')
const query=p.getByRole('button',{name:'查询账号'})
await email.fill('invalid')
await query.click()
assert(!calls.includes('lookup'))
assert.equal(await email.evaluate(x=>x.validity.typeMismatch),true)
await email.fill('synthetic@example.org')
await query.click()
assert(await query.isDisabled())
assert(await email.isDisabled())
await p.getByLabel('核验方式').selectOption('PRIOR_PRIVATE')
await p.getByLabel('已核验',{exact:false}).check()
const password=p.getByLabel('管理员当前密码')
await password.fill('fake-password')
await p.getByRole('button',{name:'生成重置链接'}).click()
await p.getByText(/管理员密码验证失败/).waitFor()
assert.equal(await password.inputValue(),'')
assert.equal(calls.filter(v=>v==='issue').length,1)
console.log('Incomplete email prevented, pending query disabled, incorrect re-auth clears password, no reissue PASS')
await query.click()
p.once('dialog',d=>d.accept())
await p.getByRole('button',{name:'撤销链接'}).click()
await p.getByText(/结果尚未确认.*查询最近记录/).waitFor()
assert.equal(calls.filter(v=>v==='revoke').length,1)
assert.equal(await p.getByText(/s\*\*\*@example/).count(),0)
await query.click()
await p.getByText(/登录状态已失效/).waitFor()
assert.equal(await p.getByText(/s\*\*\*@example/).count(),0)
assert.equal(await password.count(),0)
console.log('Revoke lost response warns to check, 1 request, expired session clears result PASS')
}finally{await b.close();await server.close()}
