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
const manifest=JSON.parse(fs.readFileSync(new URL('f-files.json',import.meta.url)))
try{
  if (!process.env.NEW_ONLY){
    const response=await old.goto('/login',{waitUntil:'domcontentloaded'})
    assert.equal(digest(await response.body()),'2867c341be47d56445c9a6e478da281d2a36bdcb024ae023c9bc113043b52ab4')
    await old.locator('input[type=password]').first().waitFor({timeout:15000})
    signal('OLD_READY')
    await new Promise(resolve=>process.stdin.once('data',resolve))
    await old.evaluate(()=>{history.pushState({},'', '/forward/arena');window.dispatchEvent(new PopStateEvent('popstate'))})
    await old.locator('.fw strong.fw-name').filter({hasText:'策略竞技场'}).waitFor({timeout:15000})
    signal('Old tab lazy route PASS')
  }
  const page=await ctx.newPage()
  page.setDefaultTimeout(16000)
  page.on('pageerror',()=>errors.push('runtime'))
  page.on('response',r=>{if(r.url().includes('/assets/')&&r.status()>=400)errors.push('static')})
  for(const width of [1280,360]){
    await page.setViewportSize({width,height:840})
    for(const open of [()=>page.goto('/community?board=stock'),()=>page.reload()]){
      const r=await open()
      assert.equal(r.status(),200)
      assert.equal(digest(await r.body()),manifest['dist/index.html'])
      assert.equal(new URL(page.url()).searchParams.get('board'),'stock')
      const nav=page.locator('.community-board nav')
      await nav.getByText('个股预测',{exact:true}).waitFor()
      assert.equal(await nav.locator('a').count(),6)
      await page.locator('[data-post],.community-board .ant-empty').first().waitFor()
      if (await page.locator('[data-post]').count()){
        const first=page.locator('[data-post]').first()
        await first.locator('strong').first().waitFor()
        assert.doesNotMatch(await first.innerText(),/用户\s*#\d+/)
        const ratio=first.locator('.daily-ratios')
        await ratio.waitFor()
        signal('Confirmed stock board and ratio '+width)
        assert.doesNotMatch(await ratio.innerText(),/\d+\s*票/)
        await first.locator('h3 button').click()
        const dialog=page.getByRole('dialog')
        await dialog.locator('.daily-ratios').waitFor()
        await dialog.locator('canvas, [role=alert]').first().waitFor()
        signal('Chart '+width+' '+(await dialog.locator('canvas').count()?'canvas':'market notice'))
        await page.keyboard.press('Escape')
        await dialog.waitFor({state:'hidden'})
      }
    }
    {
      const nav=page.locator('.community-board nav')
      await nav.getByText('公式讨论',{exact:true}).click()
      await page.waitForURL('**/community?board=formula')
      await page.locator('[data-post],.community-board .ant-empty').first().waitFor()
      signal('Board deep link, author, proportion, modal, formula navigation '+width+' PASS')
    }
  }
  assert.deepEqual(errors,[])
  signal('Community browser PASS')
} finally {await browser.close();process.stdin.pause()}
