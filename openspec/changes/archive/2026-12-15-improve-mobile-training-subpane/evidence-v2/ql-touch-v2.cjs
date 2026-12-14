// Start Vite on 5246. All API calls are intercepted in an isolated context.
const { chromium } = require('playwright');
const assert = require('node:assert/strict');
const origin = process.env.TRAINING_URL || 'http://127.0.0.1:5246';
async function run(browser, width, height, closed = false) {
  const page = await browser.newPage({ viewport: { width, height }, hasTouch:true, isMobile:true, deviceScaleFactor:3 });
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.setDefaultTimeout(5000);
  await page.addInitScript(() =>
    localStorage.setItem(
      'quantlab-auth',
      JSON.stringify({ version: 0, state: { accessToken: 'mock', userId: 1, isAuthenticated: true } }),
    ),
  );
  const bars = Array.from({ length: 90 }, (_, i) => ({
    bar_index: i,
    trade_date: new Date(2025, 0, i + 1).toISOString().slice(0, 10),
    open: 10,
    close: 10 + Math.sin(i),
    high: 11,
    low: 9,
    volume: i % 2 ? 12345 : 4321,
    partial: i === 89,
  }));
  // The same non-uniform candles used for the approved closing-stage preview.
  if (closed) {
    const price = (i) =>
      10.07 +
      0.23 * Math.sin(i * 0.31) +
      0.085 * Math.sin(i * 2.32) +
      0.056 * Math.cos(i * 0.7) +
      0.008 * (i - 85);
    bars.forEach((bar, i) => {
      const open = price(i - 1) + 0.035 * Math.cos(i * 4);
      Object.assign(bar, {
        open,
        close: price(i),
        partial: false,
        high: Math.max(open, price(i)) + 0.025 + (0.075 * (1 + Math.cos(i * 8))) / 2,
        low: Math.min(open, price(i)) - 0.04 - (0.06 * (1 + Math.cos(i * 3))) / 2,
        volume: Math.round(
          (1.2 + Math.sin(i * 5) * 0.5 + Math.cos(i * 2.5) * 0.25 + (i % 13 === 0 ? 1.5 : 0)) * 18950000,
        ),
        amount: 358200000,
      });
    });
  }
  const session = {
    session_id: '1',
    display_name: '随机盲练',
    blind_mode: true,
    current_cash: 50000,
    current_asset: 102000,
    initial_asset: 100000,
    status: 'RUNNING',
    current_stage: closed ? 2 : 1,
    bar_count: 60,
    current_bar_index: 89,
    revealed_bars: bars,
    fee_config: { buy_commission_rate: 0.0003, min_commission: 5 },
    position: {
      total_quantity: 5200,
      available_quantity: 5000,
      avg_cost_price: 9.8,
      market_value: 52000,
      today_buy_quantity: 200,
    },
    orders: [],
    trades: [],
  };
  const writes = [];
  let historyQueries = 0;
  const result = {
    session_id: '1',
    symbol: 'TEST',
    profit_amount: 2000,
    return_rate: 0.02,
    initial_asset: 100000,
    final_asset: 102000,
    is_win: true,
    trade_count: 1,
  };
  let fail = false,
    active = true,
    refreshFailed = true;
  await page.route('**/*', async (route) => {
    const req = route.request(),
      url = new URL(req.url());
    if (url.origin !== origin) return route.abort();
    if (!url.pathname.startsWith('/api/')) return route.continue();
    const action = url.pathname.split('/').pop();
    if (req.method() === 'POST') writes.push(action);
    const ok = (data) => route.fulfill({ json: { code: 0, data } });
    if (action === 'bars') {
      historyQueries++;
      return ok({ bars: bars.slice(0, 15), has_more: false });
    }
    if (action === 'orders' && session.session_id === '2')
      return ok({ session, order: { status: 5, reject_reason: '测试拒单' } });
    if (action === 'trainings' && req.method() === 'POST')
      return ok({ batch_id: 'b2', opportunities: [{ opportunity_id: 'third', status: 2 }] });
    if (action === 'sessions') {
      active = true;
      Object.assign(session, { session_id: '3', status: 2, current_stage: 1, bar_count: 60 });
      return ok({ session });
    }
    if (action === 'advance' && session.session_id !== '1') {
      session.status = session.session_id === '2' ? 4 : 7;
      active = false;
      result.is_win = session.status !== 7;
      result.bankrupt_after_completed = session.status === 7;
      return ok({ session });
    }
    if (action === 'orders') session.orders = [{ ...req.postDataJSON(), order_id: 'o', status: 'PENDING' }];
    if (action === '1' && !fail && !refreshFailed) {
      refreshFailed = true;
      return route.fulfill({ status: 503, json: { code: 503 } });
    }
    if (action === 'advance') {
      if (fail) {
        fail = false;
        return route.fulfill({ status: 503, json: { code: 503 } });
      }
      session.current_stage = 2;
      bars[89].partial = false;
    }
    if (action === 'cancel') session.orders[0].status = 'CANCELLED_ORDER';
    if (action === 'complete') {
      session.status = 'COMPLETED';
      active = false;
    }
    const data = {
      items: [],
      account: {},
      session: active || action !== 'active-session' ? session : null,
      training_start_bar_index: closed ? 78 : 89,
      batch_id: '1',
      bars,
      orders: session.orders,
      trades: [],
      ...(!active ? { result } : {}),
    };
    await route.fulfill({ json: { code: 0, data } });
  });
  const text = (t) => page.getByText(t, { exact: true }).first();
  const button = (t) => page.getByRole('button', { name: t }).first();
  const mobilePane = height === 740 || width === 390;
  if (mobilePane) {
    // Inspect the real chart via the Vite fixture only.
    await page.route('**/TrainingKLineChart.tsx*', async route => {
      const response = await route.fetch();
      const body = (await response.text()).replace('chartRef.current = chart;', 'chartRef.current = globalThis.testChart = chart;');
      await route.fulfill({ response, body });
    });
  }
  await page.goto(origin + '/trainings');
  await text('继续上次训练').click();
  await button(/半仓买入/).waitFor();
  await page.locator('canvas').first().waitFor();
  await page.mouse.move(2, 2);
  await page.waitForTimeout(350);
  if (mobilePane) {

    await button('1 张副图').tap();
    const board = button(/^看板$/);
    await board.waitFor();
    await page.waitForTimeout(500);
    await page.locator('.tw-canvas tr').first().tap({position:{x:110,y:50}});
    await board.tap();
    const title = page.locator('.ql-board strong');
    const chosen = await title.innerText();
    assert.match(chosen, /第 (?!89 )\d+ 根/);
    await board.tap();
    await button('观望至今日收盘').tap();
    await button('观望至次日开盘').waitFor();
    await board.tap();
    assert.match(await title.innerText(), /第 89 根/);
    assert.notEqual(await page.locator('.ql-board dd').nth(3).innerText(),'—');
    assert.deepEqual(writes,['advance']);
    await board.tap();
    await button(/^指标$/).tap();
    await button('放大').tap();
    await button(/^指标$/).tap();
    assert.deepEqual(errors,[]);
    console.log(width, 'touch 3x PASS', chosen, writes);
  }
  await page.close();
}
(async()=>{const browser=await chromium.launch();try{await run(browser,390,844)}finally{await browser.close()}})();
