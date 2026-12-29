// Run from the accepted web build, in a fresh, private signal directory.
// QL_SIGNAL_DIR=/absolute/local/path node --input-type=module < live-smoke.mjs
import { chromium } from 'playwright';
import { isAbsolute, join } from 'node:path';
import { existsSync, lstatSync, writeFileSync } from 'node:fs';
import { setTimeout as sleep } from 'node:timers/promises';
import { createHash } from 'node:crypto';

const site = 'https://quantlab.wang', dir = process.env.QL_SIGNAL_DIR;
const chunks = {
  old: ['MarketCenter-pE0Vln0U.js', 'f0d7bf91f7048d00bff73aeb8bef34ae67b52403eef5c9af863f11623210e4a3'],
  current: ['MarketCenter-BM1414ex.js', '9777a1fac7954a242efcc3f16c990fce9f2d1028417539c7f3a965e5751fb982'],
};
let browser, step = 'setup', armed = false;
const signal = name => join(dir, name);
const emit = data => console.log(JSON.stringify({ at: new Date().toISOString(), ...data }));
const mark = name => writeFileSync(signal(name), new Date().toISOString() + '\n', { flag: 'wx', mode: 0o600 });
const check = (valid, reason) => {
  if (!valid) throw Object.assign(new Error(), { reason });
};
const interrupted = () => check(!existsSync(signal('abort')), 'aborted');
const dateInput = page => page.getByLabel('交易日', { exact: true });
const marketNav = page => page.getByRole('navigation', { name: '行情中心' });
const marketJS = response => /\/assets\/MarketCenter-[\w-]+\.js$/.test(new URL(response.url()).pathname);

async function openGuest(width) {
  const page = await browser.newPage({
    viewport: { width, height: width === 656 ? 665 : 900 }, locale: 'zh-CN', serviceWorkers: 'block',
  });
  page.setDefaultTimeout(18000);
  const issues = [], scripts = [], snapshots = {};
  page.on('pageerror', () => issues.push('page-error'));
  page.on('console', event => { if (event.type() === 'error') issues.push('console-error'); });
  page.on('response', response => {
    if (marketJS(response)) scripts.push(response);
    const path = new URL(response.url()).pathname;
    if (path === '/api/v1/markets/overview') snapshots.overview = response;
    if (path === '/api/v1/markets/breadth') snapshots.breadth = response;
    if (response.status() >= 400) issues.push('http-' + response.status());
  });
  await page.route('**/*', route => {
    const request = route.request(), url = new URL(request.url());
    const read = ['GET', 'HEAD'].includes(request.method()) ||
      (request.method() === 'POST' && url.pathname === '/api/v1/markets/breadth');
    if (url.origin !== site || !read || existsSync(signal('abort'))) return route.abort();
    return route.continue();
  });
  return { page, scripts, snapshots, clean: () => check(!issues.length, issues[0]) };
}

async function verifyChunk(tab, version) {
  const [file, digest] = chunks[version];
  const response = tab.scripts.at(-1);
  check(response?.url() === site + '/assets/' + file, 'unexpected-market-chunk');
  check(response.status() === 200 && /javascript/.test(response.headers()['content-type']), 'chunk-http-or-mime');
  check(createHash('sha256').update(await response.body()).digest('hex') === digest, 'chunk-digest');
  tab.clean();
}

async function overview(tab, version) {
  const { page } = tab;
  const panel = page.locator('.ma-panel');
  await panel.getByRole('heading', { name: '市场宽度', exact: true }).waitFor();
  await panel.getByLabel('宽度范围', { exact: true }).waitFor();
  await panel.locator('.ma-tables, [role="status"], button').first().waitFor();
  check(!(await panel.getByText(/市场宽度加载失败/).count()), 'breadth-error');
  const date = await dateInput(page).inputValue();
  check(/^\d{4}-\d{2}-\d{2}$/.test(date) && page.url() === site + '/markets', 'overview-date');
  const snapshot = await tab.snapshots.overview.json();
  const breadth = await tab.snapshots.breadth.json();
  check(snapshot.code === 0 && snapshot.data.date === date, 'overview-source-date');
  check(breadth.code === 0 && /^\d{4}-\d{2}-\d{2}$/.test(breadth.data.date) &&
    breadth.data.date <= date, 'breadth-source-date');
  await panel.getByText(breadth.data.date + ' 收盘', { exact: true }).waitFor();
  emit({ step, marketDate: date, breadthDate: breadth.data.date });
  await verifyChunk(tab, version);
  return date;
}

async function funds(page) {
  await marketNav(page).getByRole('link', { name: '资金流向', exact: true }).click();
  const summary = page.locator('.fund-summary');
  await summary.locator('.fund-main-total strong').waitFor();
  const date = (await summary.locator('header .market-muted').textContent()).match(/^(\d{4}-\d{2}-\d{2}) 收盘$/)?.[1];
  check(date && !await dateInput(page).inputValue(), 'funds-default-date');
  return date;
}

async function beforeSwitch() {
  step = 'preflight-old-overview';
  const tab = await openGuest(1280);
  await tab.page.goto(site + '/markets');
  const marketDate = await overview(tab, 'old');
  step = 'preflight-old-funds';
  const date = await funds(tab.page);
  await tab.page.locator('.fund-rank-controls').getByText('概念', { exact: true }).click();
  for (const name of ['概念净流入榜', '概念净流出榜']) {
    const panel = tab.page.locator('.fund-rank-grid > section').filter({ hasText: name });
    await panel.getByText('前 12', { exact: true }).waitFor();
    check(await panel.getByRole('link').count() === 12, 'old-summary-count');
  }
  tab.clean();
  await tab.page.close();
  return { marketDate, date };
}

async function ranking(panel, expected, date) {
  const pager = panel.getByRole('group', { name: /榜分页/ });
  await pager.locator('[aria-live]').filter({ hasText: new RegExp('^' + expected + ' / ') }).waitFor();
  const total = Number((await panel.locator('header .market-muted').textContent()).match(/^共 (\d+) 条$/)?.[1]);
  check(total >= 13 && (await pager.locator('[aria-live]').textContent()) === expected + ' / ' + Math.ceil(total / 10), 'page-count');
  const hrefs = await panel.getByRole('link').evaluateAll(rows => rows.map(row => row.getAttribute('href')));
  check(hrefs.length === Math.min(10, total - (expected - 1) * 10), 'page-size');
  check(hrefs.every(href => /^\/markets\/sectors\/[\w.%-]+\?date=/.test(href) && href.endsWith('date=' + date)), 'detail-date');
  return { total, hrefs };
}


async function verifyNew(width) {
  interrupted();
  step = 'overview-' + width;
  const tab = await openGuest(width);
  const { page } = tab;
  await page.goto(site + '/markets');
  const marketDate = await overview(tab, 'current');
  step = 'funds-date-' + width;
  const date = await funds(page);
  const deep = site + '/markets/funds?date=' + date;
  const summary = page.locator('.fund-summary header').getByText(date + ' 收盘', { exact: true });
  const concept = page.locator('.fund-rank-controls').getByText('概念', { exact: true });
  const panels = page.locator('.fund-rank-grid > section');
  const a = panels.filter({ hasText: '概念净流入榜' });
  const b = panels.filter({ hasText: '概念净流出榜' });
  const next = panel => panel.getByRole('button', { name: '下一页', exact: true }).click();
  await dateInput(page).fill(date);
  await page.waitForURL(deep);
  await summary.waitFor();
  await concept.click();
  step = 'concept-first-' + width;
  const in1 = await ranking(a, 1, date), out1 = await ranking(b, 1, date);
  step = 'concept-inflow-' + width;
  await next(a);
  const in2 = await ranking(a, 2, date);
  check(JSON.stringify(out1) === JSON.stringify(await ranking(b, 1, date)), 'outflow-changed');
  step = 'concept-outflow-' + width;
  await next(b);
  const out2 = await ranking(b, 2, date);
  check(JSON.stringify(in2) === JSON.stringify(await ranking(a, 2, date)), 'inflow-changed');
  for (const [first, second] of [[in1, in2], [out1, out2]]) {
    check(first.total === second.total, 'total-changed');
    const combined = [...first.hrefs, ...second.hrefs];
    check(new Set(combined).size === combined.length, 'duplicate-rank');
  }
  check(page.url() === deep && await dateInput(page).inputValue() === date, 'pagination-date');
  step = 'sector-return-' + width;
  await a.getByRole('link').nth(2).click();
  await page.waitForURL(site + in2.hrefs[2]);
  const back = page.getByRole('link', { name: '返回资金流向', exact: true });
  await back.waitFor();
  check(await dateInput(page).inputValue() === date, 'sector-date');
  await back.click();
  await page.waitForURL(deep);
  await summary.waitFor();
  step = 'deep-refresh-' + width;
  await page.reload();
  await summary.waitFor();
  check(page.url() === deep && await dateInput(page).inputValue() === date, 'refresh-date');
  await concept.click();
  await ranking(a, 1, date);
  await ranking(b, 1, date);
  await verifyChunk(tab, 'current');
  interrupted();
  emit({ width, marketDate, date, inflowTotal: in1.total, outflowTotal: out1.total,
    independentPage2: true, rank13: true, sectorReturn: true, deepRefresh: true, result: 'pass' });
  await page.close();
}

try {
  check(dir && isAbsolute(dir) && lstatSync(dir).isDirectory(), 'signal-directory');
  check(['ready', 'go', 'abort'].every(name => !existsSync(signal(name))), 'stale-signals');
  armed = true;
  browser = await chromium.launch();
  step = 'hold-old-tab';
  const old = await openGuest(1280);
  await old.page.goto(site + '/learn');
  const link = old.page.getByRole('navigation', { name: '网站导航' }).getByRole('link', { name: '行情中心' });
  await link.click({ trial: true });
  check(!old.scripts.length, 'premature-market-chunk');
  old.clean();
  const baseline = await beforeSwitch();
  interrupted();
  old.clean();
  check(!old.scripts.length, 'premature-market-chunk');
  mark('ready');
  emit({ result: 'ready', browser: browser.version(), ...baseline, oldFunds: true, oldBreadth: true });
  step = 'wait-go';
  const deadline = Date.now() + 20 * 60 * 1000;
  while (!existsSync(signal('go'))) {
    interrupted();
    check(Date.now() < deadline, 'signal-timeout');
    await sleep(500);
  }
  interrupted();
  step = 'old-tab-chunk';
  check(!old.scripts.length, 'premature-market-chunk');
  await link.click();
  await overview(old, 'old');
  step = 'old-tab-refresh';
  await old.page.reload();
  await overview(old, 'current');
  await old.page.close();
  emit({ result: 'pass', oldTabChunk: 'old', afterRefresh: 'current' });
  for (const width of [656, 1280]) await verifyNew(width);
  emit({ result: 'pass', step: 'complete' });
} catch (err) {
  let marked = false;
  if (armed) {
    try {
      if (!existsSync(signal('abort'))) mark('abort');
      marked = true;
    } catch {}
  }
  emit({ result: 'fail', step, abort: marked, reason: err.reason ??
    (err.name === 'TimeoutError' ? 'timeout' : 'client-error'), location: err.stack?.split('\n')[1]?.slice(-95) });
  process.exitCode = 1;
} finally {
  await browser?.close();
}
