// Run via TestBrowserExecutorPG (-tags browser), with a built QL_SQL_FE_ROOT.
// Report fixed checkpoint names only, never page text, SQL, headers or Playwright errors.
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')

const baseURL = process.env.BROWSER_BASE
const prefix = '/api/v1/admin/sql/'
let step = 'launch'

async function run() {
  assert(!process.env.QL_SQL_TEST_DSN)
  assert.match(baseURL, /^http:\/\/127\.0\.0\.1:\d+$/)
  const token = fs.readFileSync(0, 'utf8')
  assert(token)
  const { chromium } = require(path.join(process.env.QL_SQL_FE_ROOT, 'node_modules/playwright'))
  const browser = await chromium.launch()
  try {
    const page = await browser.newPage({ baseURL, serviceWorkers: 'block' })
    page.setDefaultTimeout(8000)
    let errors = 0
    let confirmations = 0
    page.on('pageerror', () => errors++)
    page.on('request', (req) => {
      if (new URL(req.url()).pathname === prefix + 'confirm') confirmations++
    })
    await page.addInitScript((accessToken) => {
      const state = { userId: 1, accessToken, refreshToken: 'synthetic', isAuthenticated: true }
      localStorage.setItem('quantlab-auth', JSON.stringify({ state, version: 0 }))
    }, token)
    await page.route('**/*', (route) => {
      const url = new URL(route.request().url())
      if (url.origin !== baseURL) return route.abort()
      // Only non-console endpoints are simulated. The SQL responses come from PG.
      if (url.pathname.startsWith('/api/') && !url.pathname.startsWith(prefix)) {
        const data = url.pathname.endsWith('/users/1')
          ? { user: { id: 1, nickname: 'fixture' } }
          : { items: [], enabled: false }
        return route.fulfill({ json: { code: 0, data } })
      }
      return route.continue()
    })
    await exercise(page)
    assert.equal(confirmations, 1)
    assert.equal(errors, 0)
  } finally {
    await browser.close()
  }
}

async function exercise(page) {
  const click = (name) => page.getByRole('button', { name, exact: true }).click()
  const edit = async (sql) => {
    await page.locator('.cm-content').click()
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.insertText(sql)
  }
  const collect = async (key, action) => {
    const [response] = await Promise.all([
      page.waitForResponse((r) => new URL(r.url()).pathname === prefix + key),
      action(),
    ])
    if (response.status() !== 200) console.log('HTTP', key, response.status())
    assert.equal(response.status(), 200)
    assert.equal(response.headers()['cache-control'], 'no-store')
    const body = await response.json()
    assert.equal(body.code, 0)
    return body.data
  }
  step = 'catalog'
  const catalog = await collect('catalog', () => page.goto('/admin/sql'))
  assert.equal(catalog.target.targetId, 'demo')
  assert.equal(catalog.tables.length, 4)
  const masked = catalog.tables.find((t) => t.table === 'masked')
  assert.deepEqual(masked.columns.map((c) => c.name), ['id'])
  await page.getByText('demo_note').first().waitFor()

  step = 'query'
  await edit('SELECT id, note FROM public.demo_note WHERE id = 42')
  const original = await collect('query', () => click('运行查询'))
  assert.deepEqual(original.rows, [['42', '待核对']])
  await page.locator('tbody').getByText('待核对', { exact: true }).waitFor()

  step = 'update preview'
  await click('写入')
  await edit("UPDATE public.demo_note SET note='已核对' WHERE id=42")
  const pending = await collect('preview', () => click('预览变更'))
  assert.equal(pending.state, 'PREVIEWED')
  assert.equal(pending.affected, 1)
  assert.equal(pending.changes[0].key.id, '42')
  assert.equal(pending.changes[0].before.note, '待核对')
  assert.equal(pending.changes[0].after.note, '已核对')
  await page.locator('dialog del').filter({ hasText: '待核对' }).waitFor()
  await page.locator('dialog ins').filter({ hasText: '已核对' }).waitFor()

  step = 'confirm'
  const submitted = await collect('confirm', () => click('确认写入'))
  step = 'confirm result'
  assert.equal(submitted.operationId, pending.operationId)
  assert.equal(submitted.state, 'COMMITTED')
  assert.equal(submitted.actorId, '1')
  assert.equal(submitted.affected, 1)
  step = 'confirm display'
  await page.getByText('已提交').first().waitFor()

  step = 'primary-key verification'
  const reread = await collect('query', () => click('查询验证'))
  assert.deepEqual(reread.rows, [['42', '已核对']])
  await page.locator('tbody').getByText('已核对', { exact: true }).waitFor()
  console.log('PASS catalog, query, update diff, confirmation and primary-key verification')

  step = 'delete cancellation'
  await click('写入')
  await edit('DELETE FROM public.demo_note WHERE id=42')
  const deletion = await collect('preview', () => click('预览变更'))
  assert.equal(deletion.action, 'DELETE')
  assert.equal(deletion.changes[0].before.note, '已核对')
  assert.equal(deletion.changes[0].after, null)
  await page.getByText('无法撤销').first().waitFor()
  const cancelled = await collect('cancel', () => click('取消'))
  assert.equal(cancelled.operationId, deletion.operationId)
  assert.equal(cancelled.state, 'CANCELLED')

  step = 'history'
  const history = await collect('history', () => click('操作记录'))
  const expected = [
    [original, 'SUCCEEDED'],
    [submitted, 'COMMITTED'],
    [reread, 'SUCCEEDED'],
    [cancelled, 'CANCELLED'],
  ]
  for (const [item, state] of expected) {
    assert.equal(history.items.find((v) => v.operationId === item.operationId)?.state, state)
    await page.getByRole('dialog').getByText(item.operationId, { exact: true }).waitFor()
  }
  for (const sensitive of ['已核对', '待核对', pending.confirmation, deletion.confirmation]) {
    assert(!JSON.stringify(history).includes(sensitive))
  }
  console.log('PASS cancelled deletion and redacted operation history')
}

run().catch(() => {
  console.log('FAIL browser test at ' + step)
  process.exitCode = 1
})
