// From the independent build directory: WEB_DIST=/path/to/dist node --input-type=module < web-release-check.mjs
import assert from 'node:assert/strict';
import { access } from 'node:fs/promises';
import { resolve } from 'node:path';
import { chromium } from 'playwright';
import { preview } from 'vite';

assert.ok(process.env.WEB_DIST, 'Set WEB_DIST to the unpacked web artifact');
const outDir = resolve(process.env.WEB_DIST);
await access(resolve(outDir, 'index.html'));
const overview = '2026-12-29', funds = '2026-12-28';
const server = await preview({ configFile: false, build: { outDir }, preview: { host: '127.0.0.1', port: 0 } });
let browser;
try {
  const base = new URL(server.resolvedUrls.local[0]);
  assert.equal(base.hostname, '127.0.0.1');
  browser = await chromium.launch();
  for (const width of [656, 1280]) {
    const page = await browser.newPage({
      viewport: { width, height: width === 656 ? 665 : 900 }, locale: 'zh-CN', serviceWorkers: 'block',
    });
    page.setDefaultTimeout(12000);
    const errors = [], breadthDates = [], requests = [];
    page.on('pageerror', err => errors.push(err.message));
    await page.route('**/*', async route => {
      const request = route.request();
      const { origin, pathname, searchParams } = new URL(request.url());
      if (origin !== base.origin) return route.abort();
      if (!pathname.startsWith('/api/')) return route.continue();
      let data = { items: [], total: 0 };
      if (pathname === '/api/v1/markets/overview') {
        data = { date: overview, indices: [], active: [],
          breadth: { stock_count: 2, up_count: 1, flat_count: 0, down_count: 1, amount_yuan: 1000 } };
      } else if (pathname === '/api/v1/markets/breadth') {
        const date = request.postDataJSON().date;
        breadthDates.push(date);
        data = { date, summary: [], series: [], benchmarks: {}, reason: '本地宽度样本已加载' };
      } else if (pathname === '/api/v1/markets/funds') {
        assert.ok(!searchParams.has('date'), 'latest funds must not pin the query date');
        data = { date: searchParams.get('date') ?? funds, status: 'complete', market: { net_amount: 1e8 }, trend: [], groups: [] };
      } else if (pathname === '/api/v1/markets/funds/rankings') {
        const { date, direction, category } = Object.fromEntries(searchParams);
        const n = Number(searchParams.get('page')), inflow = direction === 'inflow';
        const total = inflow ? 23 : 13;
        requests.push([date, category, direction, n]);
        const items = Array.from({ length: total }, (_, i) => ({
          code: 'BK' + (i + 1), name: (inflow ? '流入' : '流出') + (i + 1),
          net_amount: (inflow ? 1 : -1) * (total - i) * 1e8, pct_chg: 1, net_amount_rate: null,
        })).slice((n - 1) * 10, n * 10);
        data = { date, direction, category, page: n, total, page_size: 10, status: 'complete', updated_at: null, items };
      }
      return route.fulfill({ json: { code: 0, data } });
    });
    const input = page.getByLabel('交易日', { exact: true });
    const nav = page.getByRole('navigation', { name: '行情中心' });
    const checkOverview = async () => {
      const panel = page.locator('.market-panel').filter({ has: page.getByRole('heading', { name: '市场宽度', exact: true }) });
      await panel.getByText('本地宽度样本已加载').waitFor();
      await panel.getByText(overview + ' 收盘', { exact: true }).waitFor();
      assert.equal(await input.inputValue(), overview);
      assert.equal(new URL(page.url()).search, '');
    };
    const panels = page.locator('.fund-rank-grid > section');
    const checkFirst = async () => {
      await panels.first().getByRole('link', { name: '流入1', exact: true }).waitFor();
      await panels.last().getByRole('link', { name: '流出1', exact: true }).waitFor();
      assert.equal(await input.inputValue(), funds);
      await page.getByText(funds + ' 收盘', { exact: true }).waitFor();
      assert.equal(new URL(page.url()).search, '');
      assert.ok(await panels.first().getByText('共 23 条').isVisible());
      assert.ok(await panels.last().getByText('共 13 条').isVisible());
    };
    await page.goto(new URL('/markets', base).href);
    await checkOverview();
    await nav.getByRole('link', { name: '资金流向' }).click();
    await checkFirst();
    for (const [panel, name] of [[panels.first(), '流入13'], [panels.last(), '流出13']]) {
      await panel.getByRole('button', { name: '下一页' }).click();
      const row = panel.getByRole('link', { name, exact: true });
      await row.waitFor();
      assert.equal(await row.getAttribute('href'), '/markets/sectors/BK13?date=' + funds);
    }
    assert.ok(await panels.first().getByText('2 / 3').isVisible());
    assert.ok(await panels.last().getByText('2 / 2').isVisible());
    await page.reload();
    await checkFirst();
    await nav.getByRole('link', { name: '市场全景' }).click();
    await checkOverview();
    assert.deepEqual(breadthDates, [overview, overview]);
    assert.deepEqual(requests.slice().sort(), ['inflow', 'outflow'].flatMap(dir =>
      [1, 2, 1].map(n => [funds, 'industry', dir, n])).sort());
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ width, browser: browser.version(), breadthDates, requests, refresh: 'pass', result: 'pass' }));
    await page.close();
  }
} finally {
  await browser?.close();
  await server.close();
}
