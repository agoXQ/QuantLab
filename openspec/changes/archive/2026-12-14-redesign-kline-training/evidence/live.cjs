const {chromium}=require('playwright')
const assert=require('node:assert/strict')
const gateway='http://127.0.0.1:18275'
const origin=process.env.TRAINING_URL||'http://127.0.0.1:5246'
async function run(){
 const user={username:'workspace14',email:'workspace14@example.com',password:require('node:crypto').randomBytes(15).toString('hex')+'Aa1'}
 async function request(path){
  const response=await fetch(gateway+'/api/v1/users/'+path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(user)})
  const body=await response.json()
  assert.equal(body.code,0,body.message)
  return body.data
 }
 await request('register')
 const login=await request('login')
 const browser=await chromium.launch()
 try{
 const page=await browser.newPage({viewport:{width:1366,height:768}})
 page.on('pageerror',e=>console.log('pageerror',e.message))
 page.setDefaultTimeout(5000)
 await page.addInitScript(auth=>localStorage.setItem('quantlab-auth',JSON.stringify({version:0,state:auth})),{accessToken:login.access_token,refreshToken:login.refresh_token,userId:login.user_id,isAuthenticated:true})
 await page.route('**/api/v1/**',async route=>{
   const url=new URL(route.request().url())
   if(!url.pathname.includes('/trainings')&&!url.pathname.includes('/users'))return route.fulfill({json:{code:0,data:{items:[]}}})
   const resp=await route.fetch({url:gateway+url.pathname+url.search})
   const body=await resp.json()
   if(body.code||route.request().method()==='POST')console.log(url.pathname.split('/').pop(),resp.status(),body.code,body.message)
   await route.fulfill({response:resp})
 })
 const click=name=>page.getByRole('button',{name}).first().click()
 try{
 await page.goto(origin+'/trainings')
 await click('快速开始')
 await page.locator('.tw').waitFor()
 await page.waitForTimeout(350)
 await page.screenshot({path:'/tmp/live-kline.png'})
 await click(/半仓买入/)
 await page.getByText('观望至次日开盘').waitFor()
 await click('观望至次日开盘')
 await page.getByText('观望至今日收盘').waitFor()
 await click('返回训练看板')
 await click('继续上次训练')
 await page.getByText('观望至今日收盘').waitFor()
 await page.setViewportSize({width:390,height:844})
 await page.waitForTimeout(450)
 await page.screenshot({path:'/tmp/live-mobile.png'})
 await click('自定义委托')
 await page.getByLabel('委托类型').selectOption('MARKET')
 await click(/填入全部可卖/)
 await click(/^卖出$/)
 await page.getByText('观望至次日开盘').waitFor()
 await click('结束训练')
 await click('结束并复盘')
 await page.getByText('本局训练结果').waitFor()
 await click('查看复盘')
 await page.getByText(/训练复盘/).first().waitFor()
 console.log('REAL SERVICES PASS')
 }catch(e){console.log((await page.locator('body').innerText()).slice(-500));throw e}
 }finally{await browser.close()}
}
run().catch(e=>{console.error(e);process.exitCode=1})
