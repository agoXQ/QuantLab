// Run in the reviewed FE test export via node --input-type=module < legacy-refresh.mjs.
// QUANTLAB_BROWSER_URL must be the local Vite preview of the build export.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { chromium } from 'playwright'
import { locatedPage } from './scripts/stock-location-fixture.mjs'

const base = new URL(process.env.QUANTLAB_BROWSER_URL)
assert.equal(base.protocol, 'http:')
assert.equal(base.hostname, '127.0.0.1')
assert.ok(base.port)
assert.equal(base.href, base.origin + '/')
const date = '2026-12-14'
const directory = '/markets/stocks?q=6000&date=' + date
const securities = ['样例甲', '样例乙', '样例丙', '样例丁'].map((name,i) => ({
  stock_name: name, stock_code: String(600000 + i), exchange: 'SSE',
}))
const bars = code => Array.from({length:80}, (_,i) => {
  const close = 10 + Number(code.slice(-1)) + i / 100
  return { stock_code: code, trade_date: new Date(Date.parse(date) - (79-i)*86400000).toISOString().slice(0,10),
    open: close - 0.02, close, low: close - 0.08, high: close + 0.12, volume: 1000+i, amount: 20000+i }
})

for (const width of [1366,390]) test('stock directory and daily chart on local dist, ' + width, async t => {
  const browser = await chromium.launch()
  t.after(() => browser.close())
  const context = await browser.newContext({baseURL:base.origin, viewport:{width,height:width===390?844:768},
    hasTouch:width===390, serviceWorkers:'block'})
  const page = await context.newPage()
  const failures = [], documents = [], requests = [], daily = []
  page.setDefaultTimeout(11000)
  page.on('pageerror', err => failures.push(err.message))
  await context.routeWebSocket('**/*', ws => { failures.push('unexpected websocket'); return ws.close() })
  await context.route('**/*', async r => {
    const req = r.request()
    const url = new URL(req.url())
    const { pathname, searchParams:q } = url
    if (url.origin !== base.origin || req.method() !== 'GET') {
      failures.push(req.method() + ' ' + url.origin + pathname)
      return r.abort()
    }
    const send = data => r.fulfill({json:{code:0,data}})
    if (pathname.startsWith('/api/')) {
      if (pathname.endsWith('/securities')) {
        requests.push(Object.fromEntries(q))
        const all = securities.filter(s => (s.stock_code+s.stock_name).includes(q.get('keyword') || ''))
        if (q.has('anchor_code')) return send(locatedPage(all,q))
        if (q.has('page')) {
          const current = Number(q.get('page')), size = Number(q.get('page_size'))
          return send({items:all.slice((current-1)*size,current*size),page:current,page_size:size,total:all.length})
        }
        return send({items:all,cursor:{has_more:false}})
      }
      if (pathname.includes('/securities/'))
        return send({security:securities.find(s=>s.stock_code===pathname.split('/').at(-1))})
      if (pathname.endsWith('/bars')) {
        daily.push(q.get('stock_code'))
        return send({items:bars(q.get('stock_code'))})
      }
      return send({items:[]})
    }
    const response = await r.fetch({maxRedirects:0,timeout:10000})
    const type = response.headers()['content-type'] || ''
    if (!response.ok() || (req.resourceType()==='script' && !/javascript/.test(type)) ||
        (req.resourceType()==='stylesheet' && !/text\/css/.test(type))) {
      failures.push(response.status() + ' ' + pathname + ' ' + type)
      return r.abort()
    }
    if (req.resourceType()==='document') {
      documents.push(pathname)
      if (!type.includes('text/html')) failures.push('missing html ' + pathname)
    }
    return r.fulfill({response})
  })
  const checkDirectory = async () => {
    await page.waitForURL(base.origin + directory)
    await page.getByRole('heading',{name:'所有股票',exact:true}).waitFor()
    await page.locator('.stock-links li a').nth(3).waitFor()
    assert.equal(await page.getByLabel('搜索股票').inputValue(),'6000')
    assert.equal(await page.locator('.stock-links li a').count(),4)
    assert.equal(await page.getByRole('link',{name:'返回市场全景'}).getAttribute('href'), '/markets?date=' + date)
  }
  const checkDetail = async index => {
    const s = securities[index]
    await page.waitForURL(base.origin + '/markets/' + s.stock_code + '?date=' + date)
    await page.getByRole('heading',{name:s.stock_name,exact:true,level:1}).waitFor()
    await page.getByLabel('全部股票 ' + (index+1) + '/4', {exact:true}).waitFor()
    await page.locator('canvas').first().waitFor()
    if (width===1366) await page.locator('.stock-sidebar a[aria-current=page]').getByText(s.stock_name).waitFor()
  }
  assert.equal((await page.goto(directory)).status(),200)
  await checkDirectory()
  assert.equal((await page.reload()).status(),200)
  await checkDirectory()
  assert.equal(requests.filter(q => q.keyword==='6000' && q.limit==='15').length,2)
  const row = page.locator('.stock-links li a').filter({hasText:'样例乙'})
  if (width===390) await row.tap()
  else await row.click()
  await checkDetail(1)
  await page.getByRole('button',{name:'下一只',exact:true}).click()
  await checkDetail(2)
  assert.equal((await page.reload()).status(),200)
  await checkDetail(2)
  assert.ok(daily.includes('600001') && daily.includes('600002'))
  await page.locator('.stock-board-back').click()
  await checkDirectory()
  assert.deepEqual(documents,['/markets/stocks','/markets/stocks','/markets/600002'])
  assert.deepEqual(failures,[])
  console.log(JSON.stringify({width,documents,daily,keyword:'6000',date,from:'600001',to:'600002',failures}))
  await context.close()
})
