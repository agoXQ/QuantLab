// Run from the independent web build directory with node --input-type=module < cross-date.mjs.
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { preview } from 'vite';

const server = await preview({ configFile: false, build: { outDir: process.env.WEB_DIST || 'dist' }, preview: { host: '127.0.0.1', port: 0 } });
const browser = await chromium.launch();
const overview = '2026-12-29', funds = '2026-12-28', chosen = '2026-12-24';
try {
  for (const width of [656, 1280]) {
    const page = await browser.newPage({ viewport: { width, height: width === 656 ? 665 : 900 } });
    page.setDefaultTimeout(8000);
    const requests = [], errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.route('**/api/v1/**', async route => {
      const { pathname, searchParams } = new URL(route.request().url());
      let data = { items: [], total: 0 };
      const date = searchParams.get('date');
      if (pathname.endsWith('/overview')) {
        data = { date: date ?? overview, indices: [], active: [], breadth: { stock_count: 2, up_count: 1, flat_count: 0, down_count: 1, amount_yuan: 1000 } };
      } else if (pathname.endsWith('/breadth')) {
        data = { date: route.request().postDataJSON().date, summary: [], series: [], benchmarks: {} };
      } else if (pathname.endsWith('/funds')) {
        data = { date: date ?? funds, status: 'complete', market: { net_amount: 1000 }, trend: [], groups: [] };
      } else if (pathname.endsWith('/funds/rankings')) {
        const direction = searchParams.get('direction'), n = Number(searchParams.get('page'));
        requests.push([date, direction, n]);
        data = { date, direction, page: n, category: 'industry', total: 13, page_size: 10, status: 'complete',
          items: Array.from({ length: 13 }, (_, i) => ({ name: date + '-' + (i+1), code: 'BK' + i, net_amount: (direction === 'inflow' ? 1 : -1) * (13 - i) * 1e8, pct_chg: 1 })).slice(10*(n-1), 10*n) };
      }
      await route.fulfill({ json: { code: 0, data } });
    });
    const input = page.getByLabel('交易日', { exact: true });
    const nav = page.getByRole('navigation', {name:'行情中心'});
    const openFunds = () => nav.getByRole('link', { name: '资金流向' }).click();
    const panels = page.locator('.fund-rank-grid > section');
    const expectFirst = async date => {
      for (const panel of [panels.first(), panels.last()]) {
        await panel.getByRole('link', { name: date + '-1', exact: true }).waitFor();
        assert.ok(await panel.getByRole('button', {name:'上一页'}).isDisabled());
      }
    };
    await page.goto(server.resolvedUrls.local[0] + 'markets');
    await page.waitForFunction(d => document.querySelector('input[aria-label="交易日"]')?.value === d, overview);
    await openFunds();
    await expectFirst(funds);
    assert.equal(await input.inputValue(), '');
    assert.equal(new URL(page.url()).search, '');
    await nav.getByRole('link', {name:'市场全景'}).click();
    await nav.locator('a[aria-current="page"]').filter({ hasText: '市场全景' }).waitFor();
    await page.waitForFunction(d => document.querySelector('input[aria-label="交易日"]')?.value === d, overview);
    await input.fill(chosen);
    await page.waitForURL('**/markets?date=' + chosen);
    await openFunds();
    await expectFirst(chosen);
    assert.equal(await input.inputValue(), chosen);
    for (const panel of [panels.first(), panels.last()]) {
      await panel.getByRole('button', {name:'下一页'}).click();
      await panel.getByRole('link', { name: chosen + '-13', exact: true }).waitFor();
    }
    await page.getByRole('button', { name: '最新收盘' }).click();
    await expectFirst(funds);
    assert.equal(new URL(page.url()).search, '');
    assert.equal(await input.inputValue(), '');
    assert.deepEqual(errors, []);
    assert.deepEqual(requests.sort(), [funds, chosen].flatMap(d => ['inflow', 'outflow'].flatMap(dir =>
      (d === funds ? [1] : [1, 2]).map(n => [d, dir, n]))).sort());
    console.log(width, 'PASS', JSON.stringify(requests));
    await page.close();
  }
} finally {
  await browser.close();
  await server.close();
}
