// From the frontend build directory run node --input-type=module - <output-directory> with this script on stdin.
// Synthetic local fixtures. No market data or user account is fetched.
import assert from 'node:assert/strict';
import { mkdir } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { chromium } from 'playwright';
import { preview } from 'vite';

assert.ok(process.argv[2], 'Usage: node screens.mjs <output-directory>');
const destination = resolve(process.argv[2]);
await mkdir(destination, { recursive: true });
const yi = 100_000_000;
const dates = { funds: '2026-12-25', sectors: '2026-12-29', etfs: '2026-12-24' };
const common = (date) => ({
  date, source: 'fixture', status: 'complete', updated_at: date + 'T16:18:00+08:00',
});

const sectors = [
  ['半导体', 2.36, 1132, 91, 36, 39.21], ['通信设备', 1.48, 956, 67, 18, 27.85],
  ['软件开发', -0.63, 823, 47, 72, -12.63], ['电池', 1.19, 754, 57, 29, 15.74],
  ['消费电子', 0.72, 627, 63, 38, 10.59], ['证券', -1.32, 516, 9, 38, -23.14],
  ['光伏设备', -1.86, 476, 12, 41, -17.22], ['汽车零部件', 0.88, 425, 132, 63, 7.64],
  ['银行', 0.27, 388, 28, 13, 5.23], ['医疗器械', -0.95, 328, 35, 82, -6.87],
  ['有色金属', 1.62, 310, 38, 11, 9.51], ['化学制药', -0.42, 289, 47, 76, -4.63],
].map(([name, pct_chg, amount, up_count, down_count, flow], i) => ({
  code: 'BK' + (1010 + i), category: '行业板块', name, pct_chg, amount: amount * yi,
  up_count, down_count, net_amount: flow * yi, close: 1560 + i * 123.52,
}));

const fundDays = [1, 2, 3, 4, 7, 8, 9, 10, 11, 14, 15, 16, 17, 18, 21, 22, 23, 24, 25];
const fundTrend = [-21.8, 35.14, 91.48, -54.26, -74.3, 29.78, -17.5, 98.12, 41.86, 79.65,
  -112.44, -41.69, 23.29, 116.2, 62.44, -34.27, -14.81, -88.79, 29.28, 83.46];
const rank = (index, change, net) => ({
  code: sectors[index].code, name: sectors[index].name, pct_chg: change,
  net_amount: net * yi, net_amount_rate: null,
});
const funds = {
  ...common(dates.funds),
  market: {
    net_amount: 83.46 * yi, net_amount_rate: 0.52,
    super_large_net: 58.21 * yi, large_net: 25.25 * yi,
    medium_net: -34.83 * yi, small_net: -48.63 * yi,
  },
  trend: ['2026-11-30', ...fundDays.map((d) => '2026-12-' + String(d).padStart(2, '0'))]
    .map((trade_date, i) => ({ trade_date, net_amount: fundTrend[i] * yi })),
  groups: [{
    scope: 'moneyflow_ind_dc', category: '行业', status: 'complete',
    inflow: [rank(0, 2.13, 32.25), rank(3, 1.64, 25.9), rank(1, 1.21, 19.38), rank(7, 0.79, 11.64)],
    outflow: [rank(2, -1.44, -20.39), rank(8, -0.48, -14.16), rank(6, -1.05, -9.83), rank(9, -0.72, -6.32)],
  }],
};
const etfs = [
  ['510300.SH', '沪深300ETF', '000300.SH', '沪深300', 4.13, 0.75, 83.52, 456.29, 2.41],
  ['510050.SH', '上证50ETF', '000016.SH', '上证50', 2.87, 0.39, 49.7, 302.46, -1.59],
  ['159915.SZ', '创业板ETF', '399006.SZ', '创业板指', 2.68, 1.24, 43.21, 276.92, 1.26],
  ['588000.SH', '科创50ETF', '000688.SH', '科创50', 1.32, -0.67, 37.26, 721.34, 2.36],
  ['510500.SH', '中证500ETF', '000905.SH', '中证500', 6.45, 0.72, 30.72, 108.53, -0.83],
  ['512100.SH', '中证1000ETF', '000852.SH', '中证1000', 2.64, -0.19, 21.43, 145.79, 1.06],
  ['512880.SH', '证券ETF', '399975.SZ', '证券公司', 1.21, -0.82, 17.67, 216.13, -0.52],
  ['512480.SH', '半导体ETF', 'H30184.CSI', '中华半导体', 1.16, 1.53, 15.49, 114.63, 0.47],
].map(([code, name, index_code, index_name, close, pct_chg, amount, shares, delta]) => ({
  code, name, index_code, index_name, close, pct_chg, amount: amount * yi, shares: shares * yi,
  shares_change: delta * yi, nav: close, size: shares * close * yi,
}));
const fixtures = {
  funds,
  sectors: { ...common(dates.sectors), items: sectors },
  etfs: {
    ...common(dates.etfs), shares_status: 'complete', items: etfs,
    indices: etfs.map((item) => ({ code: item.index_code, name: item.index_name })),
  },
};
const ready = { funds: '.fund-trend-bar', sectors: '.market-heatmap-tile', etfs: '.market-panel tbody .market-instrument' };
const dimensions = [[1366, 880], [656, 665], [360, 800]];

const server = await preview({
  logLevel: 'error', preview: { host: '127.0.0.1', port: 0, hmr: false, open: false },
});
let browser;
try {
  const baseURL = 'http://127.0.0.1:' + server.httpServer.address().port;
  browser = await chromium.launch();
  for (const [width, height] of dimensions) {
    const context = await browser.newContext({
      baseURL, viewport: { width, height }, locale: 'zh-CN', timezoneId: 'Asia/Shanghai',
      colorScheme: 'dark', reducedMotion: 'reduce', serviceWorkers: 'block',
      isMobile: width === 360, hasTouch: width === 360, deviceScaleFactor: 1,
    });
    await context.addInitScript(() => localStorage.setItem('quantlab-auth', JSON.stringify({
      state: { userId: 71, accessToken: 'fixture', refreshToken: 'fixture', isAuthenticated: true },
      version: 0,
    })));
    const problems = [];
    const reads = [];
    await context.route('**/*', async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      if (url.origin !== baseURL) return route.abort();
      if (!url.pathname.startsWith('/api/')) return route.continue();
      const path = url.pathname.slice('/api/v1/'.length);
      const name = path.split('/')[1];
      const send = (data) => route.fulfill({ json: { code: 0, data } });
      if (request.method() !== 'GET') problems.push('Unexpected request ' + request.method() + ' ' + path);
      if (path === 'users/71') return send({ user: { id: 71, username: '本地验收' } });
      if (path.startsWith('markets/')) {
        reads.push(url.pathname + url.search);
        if (url.searchParams.has('date')) problems.push('Pinned latest query ' + url.search);
        if (Object.hasOwn(fixtures, name) && path === 'markets/' + name) return send(fixtures[name]);
        problems.push('Unexpected market data request ' + path);
      }
      return send({ enabled: false, allowed: false, items: [] });
    });
    const page = await context.newPage();
    page.setDefaultTimeout(20_000);
    page.on('pageerror', (error) => problems.push(error.message));
    for (const [name, date] of Object.entries(dates)) {
      reads.length = 0;
      const path = '/markets/' + name;
      await page.goto(path);
      await page.locator(ready[name]).first().waitFor();
      await page.getByText(date + ' 收盘', { exact: false }).first().waitFor();
      const input = page.getByLabel('交易日', { exact: true });
      await input.waitFor();
      await page.waitForFunction((expected) => document.querySelector('.market-date input')?.value === expected, date);
      await page.evaluate(async () => {
        await document.fonts.ready;
        await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      });
      const geometry = await input.evaluate((element) => {
        const { width, height, left, top, right, bottom } = element.getBoundingClientRect();
        const holder = element.closest('.market-date');
        const main = element.closest('.market-center');
        const fits = [element, holder, main, document.documentElement].every((node) =>
          node && node.scrollWidth <= node.clientWidth + 1);
        const uncovered = [[left + 5, top + height / 2], [right - 5, top + height / 2]].every(([x, y]) =>
          document.elementFromPoint(x, y) === element);
        return { width, height, left, top, right, bottom, fits, uncovered };
      });
      const file = join(destination, name + '-' + width + 'x' + height + '.png');
      await page.screenshot({ path: file, animations: 'disabled', fullPage: false });
      const detail = file + ' ' + JSON.stringify(geometry);
      assert.equal(await input.inputValue(), date, detail);
      assert.equal(page.url(), baseURL + path, 'Latest view should not write a date to the URL');
      assert.equal(await page.getByRole('button', { name: '最新收盘' }).count(), 0);
      assert.ok(geometry.left >= 0 && geometry.top >= 0 && geometry.right <= width && geometry.bottom <= height, detail);
      assert.ok(geometry.width > 0 && geometry.height > 0 && geometry.fits && geometry.uncovered, detail);
      assert.ok(reads.length && reads.every((read) => read.split('?')[0] === '/api/v1' + path), JSON.stringify(reads));
      assert.deepEqual(problems, []);
      console.log(JSON.stringify({ file, path, date, reads, geometry }));
    }
    await context.close();
  }
} finally {
  await browser?.close();
  await new Promise((resolve) => server.httpServer.close(resolve));
}
