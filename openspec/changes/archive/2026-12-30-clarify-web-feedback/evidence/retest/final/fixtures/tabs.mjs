// Run from build 6 using node --input-type=module < tabs.mjs with OLD_DIST set.
import { chromium } from 'playwright'
import { existsSync, statSync } from 'node:fs'
import { resolve, sep } from 'node:path'
import assert from 'node:assert/strict'
const versions = { old: resolve(process.env.OLD_DIST), next: resolve('dist') }
const origin = 'https://ql-feedback.invalid'
const chunks = {old:'StrategyList-DEG4tBmK.js', next:'StrategyList-CyY4MPCx.js'}
let live = 'old'
const browser = await chromium.launch()
try {
  for (const start of ['old','next']) {
    assert.equal(live, start)
    const target = start === 'old' ? 'next' : 'old'
    const ctx = await browser.newContext({serviceWorkers:'block'})
    let documents = [], fallback = [], errors = []
    await ctx.route('**/*', async route => {
      const req = route.request(), url = new URL(req.url())
      if (url.origin !== origin || req.method() !== 'GET') {
        errors.push('denied ' + url.pathname)
        return route.abort()
      }
      if (url.pathname.startsWith('/api/')) return route.fulfill({json:{code:0,data:{items:[],list:[],total:0}}})
      const doc = req.resourceType() === 'document'
      if (doc) documents.push(live)
      const key = doc ? 'index.html' : url.pathname.slice(1)
      let dir = versions[live], path = resolve(dir,key)
      if (key.startsWith('assets/') && !existsSync(path) && live === target) {
        dir = versions[start]
        path = resolve(dir,key)
        fallback.push(key)
      }
      if (!path.startsWith(dir + sep) || !existsSync(path) || !statSync(path).isFile()) {
        errors.push(key)
        return route.abort()
      }
      return route.fulfill({path})
    })
    const page = await ctx.newPage()
    page.setDefaultTimeout(6000)
    page.on('pageerror', e => errors.push(e.message))
    await page.goto(origin + '/welcome')
    await page.getByRole('heading',{name:'练交易，验证策略'}).first().waitFor()
    live = target
    await page.getByRole('navigation',{name:'网站导航'}).getByRole('link',{name:'策略广场'}).click()
    await page.getByRole('heading',{name:'策略研究'}).first().waitFor()
    assert.deepEqual(documents,[start])
    assert.ok(fallback.includes('assets/' + chunks[start]), JSON.stringify(fallback))
    await page.reload()
    await page.getByRole('heading',{name:'策略研究'}).first().waitFor()
    assert.deepEqual(documents,[start,target])
    assert.deepEqual(errors,[])
    console.log('PASS', start, '->', target, 'SPA lazy load', chunks[start], 'refresh',documents.join(' -> '),'errors',errors.length)
    await ctx.close()
  }
} finally { await browser.close() }
