// Independent built-site diagnostic based on a5b3acb0 scripts/stock-sidebar.browser.mjs setup, panelMetrics and test 2.1.
// Invoke from the test export via node --input-type=module < panels.mjs.
import { locatedPage } from './scripts/stock-location-fixture.mjs';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { test, after } from 'node:test';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const server = await createServer({ server: { port: 0, host: '127.0.0.1' } });
await server.listen();
const browser = await chromium.launch();
after(async () => {
  await browser.close();
  await server.close();
});
const stocks = Array.from({ length: 30 }, (_, i) => ({
  stock_code: String(600000 + i),
  stock_name: ['浦发银行', '样例银行', '测试银行'][i] ?? '证券' + i,
  exchange: 'SSE',
}));
const date = '2026-12-14';
async function setup(t, mobile = false, path = '/markets/600000?date=' + date, live = false) {
  const p = await browser.newPage({
    baseURL: 'http://127.0.0.1:5318',
    viewport: live
      ? { width: 1366, height: 814 }
      : mobile
        ? { width: 390, height: 844 }
        : { width: 1366, height: 768 },
    hasTouch: mobile,
  });
  t.after(() => p.close());
  p.setDefaultTimeout(5000);
  const state = { searches: [], codes: [], errors: [], account: 1 };
  p.on('pageerror', (e) => state.errors.push(e.message));
  await p.route('**/api/v1/**', async (r) => {
    const { pathname, searchParams: q } = new URL(r.request().url());
    const send = (data) => r.fulfill({ json: { code: 0, data } });
    const fail = () => r.fulfill({ status: 500, json: { code: 500, message: 'fixture failure' } });
    if (pathname.endsWith('/securities')) {
      const key = q.get('keyword') ?? '';
      state.searches.push(key);
      if (live) {
        const response = await r.fetch({ url: process.env.SIDEBAR_LIVE + pathname + '?' + q });
        return r.fulfill({ response });
      }
      const page = Number(q.get('page')),
        size = Number(q.get('page_size'));
      const next = q.has('cursor') || page > 1;
      if (state.failList || (next && state.failNext)) return fail();
      const all = stocks
        .slice(0, state.limit ?? stocks.length)
        .filter((s) => (s.stock_name + s.stock_code).includes(key));
      if (q.has('anchor_code')) return send(locatedPage(all, q));
      if (page) {
        if (page === 2 && state.delayPage) await state.delayPage;
        return send({
          items: all.slice((page - 1) * size, page * size),
          page,
          page_size: size,
          total: all.length,
        });
      }
      return send({
        items: next ? all.slice(14) : all.slice(0, 15),
        cursor: { has_more: !next && all.length > 15, next_cursor: '15' },
      });
    }
    if (pathname.endsWith('/watchlist')) return send({ items: [stocks[state.account]] });
    if (pathname.includes('/securities/')) {
      const code = pathname.split('/').at(-1);
      state.codes.push(code);
      if (code === state.delayCode) await state.delay;
      return send({ security: stocks.find((s) => s.stock_code === code) });
    }
    if (pathname.endsWith('/bars')) {
      if (state.failBars) return fail();
      const code = q.get('stock_code');
      return send({
        items: state.empty
          ? []
          : Array.from({ length: 80 }, (_, i) => {
              const base = 10 + Number(code.slice(-1));
              const close =
                i === 79 ? base : base - (79 - i) * 0.013 + Math.sin(i / 5) * 0.36 + Math.cos(i * 3.1) * 0.06;
              const open = close + 0.13 * Math.sin(i * 1.8);
              return {
                stock_code: code,
                trade_date: new Date(Date.parse(date) - (79 - i) * 86400000).toISOString().slice(0, 10),
                open,
                close,
                low: Math.min(open, close) - 0.06,
                high: Math.max(open, close) + 0.07,
                volume: 1000 + i * 25,
                amount: 10000 + i * 250,
              };
            }),
      });
    }
    return send({ items: [] });
  });
  await p.goto(path, { timeout: 20_000 });
  await p
    .locator('h1,h2')
    .filter({ hasText: /浦发银行|所有股票/ })
    .first()
    .waitFor({ timeout: 12000 });
  const side = p.locator('.stock-sidebar');
  const row = (code) => side.getByRole('link', { name: new RegExp(code) });
  const button = (name) => p.getByRole('button', { name, exact: true });
  t.after(() => assert.deepEqual(state.errors, []));
  return { p, side, row, button, state };
}

// Probe snapshots are collected in browser time. The original 1px tolerance remains unchanged.
function snapshot(el) {
  const box = node => {
    const rect = node.getBoundingClientRect()
    return {top:rect.top, bottom:rect.bottom, height:rect.height}
  }
  const footer=box(el.querySelector('.stock-quote-footer'))
  const chart=box(el)
  const plot=box(el.querySelector('.stock-chart-plot'))
  const notes=[...el.querySelectorAll('.ql-note,.quote-pane-missing')].map(node=>({
    className:node.className, text:node.innerText, ...box(node)
  }))
  return {ms:performance.now(),footer,chart,plot,notes,scrollTop:el.scrollTop,
    scrollHeight:el.scrollHeight,clientHeight:el.clientHeight,
    remaining:el.scrollHeight-el.scrollTop-el.clientHeight,
    footerOverflow:footer.bottom-chart.bottom,visible:footer.bottom<=chart.bottom+1,
    ma60missing:el.querySelector('.stock-quote-legend')?.innerText.includes('MA60 —')}
}
async function panelMetrics(p) {
  return p.evaluate(async () => {
    for (let i = 0; i < 4; i++) await new Promise(requestAnimationFrame);
    const box = (selector) => document.querySelector(selector).getBoundingClientRect();
    const left = box('.stock-sidebar'),
      right = box('.stock-quote-chart');
    const area = box('.stock-sidebar-scroll');
    const rows = Array.from(document.querySelectorAll('.stock-sidebar li'), (el) =>
      el.getBoundingClientRect(),
    );
    const visible = rows.filter((r) => r.bottom > area.top + 1 && r.top < area.bottom - 1);
    return {
      error: Math.max(Math.abs(left.top - right.top), Math.abs(left.bottom - right.bottom)),
      gap: innerHeight - left.bottom,
      count: visible.length,
      partial: visible.filter((r) => r.top < area.top - 1 || r.bottom > area.bottom + 1).length,
      first: rows.indexOf(visible[0]),
      last: rows.indexOf(visible.at(-1)),
      capacity: Math.floor(area.height / 46),
      clipped: document.documentElement.scrollWidth > innerWidth,
    };
  });
}
test('2.1 equal desktop panels and accessible chart panes', async (t) => {
  const { p, button } = await setup(t);
  await p.locator('canvas').first().waitFor();
  for (const [width, height, panes] of [
    [1366, 768, 1],
    [1440, 900, 0],
    [1920, 1080, 1],
    [1366, 768, 4],
  ]) {
    await p.setViewportSize({ width, height });
    await button(panes + ' 张副图').click();
    // React renders headers before the chart library sizes the actual panes.
    await p.waitForFunction((n) => {
      const titles = [...document.querySelectorAll('.ql-pane')];
      const plots = [...document.querySelectorAll('.tv-lightweight-charts tr')]
        .map((row) => row.getBoundingClientRect())
        .filter((row) => row.height >= 80);
      return titles.length === n && plots.length === n + 1 &&
        titles.every((title, i) => Math.abs(title.getBoundingClientRect().top - plots[i + 1].top) <= 1);
    }, panes);
    await p.waitForFunction(
      () =>
        document.querySelectorAll('.stock-sidebar li').length ===
        Math.floor(document.querySelector('.stock-sidebar-scroll').getBoundingClientRect().height / 46),
    );
    const m = await panelMetrics(p);
    assert.ok(m.error <= 1, JSON.stringify(m));
    assert.ok(Math.abs(m.gap - 8) <= 1 && !m.clipped);
    const chart = p.locator('.stock-quote-chart');
    console.log(width, height, panes, m.error, m.count, m.partial);
    assert.equal(m.partial, 0);
    if (panes === 1) {
      assert.ok(
        await chart.evaluate((el) => el.scrollHeight <= el.clientHeight + 1),
        'default chart should fit',
      );
      if (process.env.SHOTS)
        await p.screenshot({ path: process.env.SHOTS + '/board-' + width + '.png', animations: 'disabled' });
    }
    const beforeScroll = await chart.evaluate(snapshot);
    await chart.evaluate((el) => {
      el.scrollTop = el.scrollHeight;
    });
    const afterScroll = await chart.evaluate(snapshot);
    // After scrolling, a stationary pointer can land on a historical candle.
    // Insufficient history should not push the plots or the footer out of view.
    if (panes === 4) {
      const canvas = await p.locator('.stock-chart-plot').boundingBox();
      const top = (await chart.boundingBox()).y;
      await p.mouse.move(canvas.x + 100, top + 80);
      await p.locator('.stock-quote-legend').filter({hasText: 'MA60 —'}).waitFor();
      await p.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    }
    const original = await chart.evaluate(snapshot);
    if (panes === 4) await p.waitForTimeout(500);
    const settled = panes === 4 ? await chart.evaluate(snapshot) : original;
    console.log(JSON.stringify({width,height,panes,metrics:m,beforeScroll,afterScroll,original,settled}));
    assert.ok(original.footer.bottom <= original.chart.bottom + 1, 'original frame, footer overflow = '+original.footerOverflow);
    if (panes===4) {
      assert.ok(settled.notes.some(n=>n.className==='quote-pane-missing' && n.text.includes('历史不足')))
      assert.equal(settled.remaining,0)
      assert.equal(await p.locator('.stock-quote-chart .ql-note').count(),0)
      await p.locator('.quote-pane-missing').first().waitFor({state:'visible'})
      await p.screenshot({path:process.env.ROOT+'/results/panels-1366.png'})
    }
    assert.ok(settled.footer.bottom <= settled.chart.bottom + 1, 'settled frame, footer overflow = '+settled.footerOverflow);
    await chart.evaluate((el) => {
      el.scrollTop = 0;
    });
  }
});

