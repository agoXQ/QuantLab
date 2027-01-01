import {createRequire} from 'node:module'
import assert from 'node:assert/strict'
import {createHash} from 'node:crypto'
import fs from 'node:fs'
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright')
const site='https://quantlab.wang'
const browser=await chromium.launch()
const ctx=await browser.newContext({baseURL:site})
const old=await ctx.newPage()
const errors=[]
old.on('pageerror',()=>errors.push('old page'))
const digest=b=>createHash('sha256').update(b).digest('hex')
const signal=msg=>process.stdout.write(msg+'\n')
try{
  const response=await old.goto('/login',{waitUntil:'domcontentloaded'})
  assert.equal(digest(await response.body()),'98a1977377a51b708d911b2196c2010d37ea4369ee718147a5beba451bb9ae34')
  await old.locator('input[type=password]').first().waitFor({timeout:12000})
  signal('OLD_READY')
  await new Promise(resolve=>process.stdin.once('data',resolve))
  await old.evaluate(()=>{history.pushState({},'', '/forward/arena');window.dispatchEvent(new PopStateEvent('popstate'))})
  await old.locator('.fw strong.fw-name').filter({hasText:'策略竞技场'}).waitFor({timeout:15000})
  signal('Old tab lazy route PASS')
  if(process.env.OLD_ONLY) process.exitCode=0
  else {
  const page=await ctx.newPage()
  const resetCalls=[]
  page.on('pageerror',()=>errors.push('page'))
  page.on('request',r=>{if(r.url().includes('/password-reset/'))resetCalls.push(r.method())})
  for(const width of [1280,320]){
    await page.setViewportSize({width,height:780})
    for(const open of [()=>page.goto('/reset-password'),()=>page.reload()]){
      const r=await open()
      assert.equal(r.status(),200)
      assert.equal(digest(await r.body()),'2867c341be47d56445c9a6e478da281d2a36bdcb024ae023c9bc113043b52ab4')
      assert.match(r.headers()['cache-control'],/no-store/)
      assert.equal(r.headers()['referrer-policy'],'no-referrer')
      assert.match(r.headers()['content-security-policy'],/frame-ancestors 'none'/)
      await page.getByText(/链接无效或已过期/).first().waitFor({timeout:10000})
      assert.equal(await page.locator('input[type=password]').count(),0)
      assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1))
    }
  }
  assert.equal(resetCalls.length,0)
  signal('Empty link desktop/mobile direct + refresh, CSP and no API PASS')
  await page.goto('/login')
  await page.locator('input[type=password]').first().waitFor({timeout:10000})
  for (const path of ['/strategies','/backtests','/trainings']) {
    await page.goto(path)
    await page.waitForFunction(()=>document.getElementById('root')?.innerText.trim().length>4,null,{timeout:10000})
  }
  assert.equal(errors.length,0)
  signal('Login and protected deep links render PASS')
  }
} finally {
  await browser.close()
  process.stdin.pause()
}

