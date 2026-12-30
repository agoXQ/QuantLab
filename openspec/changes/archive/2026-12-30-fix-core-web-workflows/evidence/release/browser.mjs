// Run from the change evidence directory or via its absolute path. No login or stored browser state.
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { isAbsolute, join } from 'node:path';
import { createInterface } from 'node:readline';
import { pathToFileURL } from 'node:url';

const origin = 'https://quantlab.wang';
const rehearsal = process.argv[2] === '--rehearse-previous';
assert.deepEqual(process.argv.slice(2), rehearsal ? ['--rehearse-previous'] : [], 'unexpected arguments');
const root = process.env.QL_NODE_ROOT;
assert.ok(root && isAbsolute(root), 'QL_NODE_ROOT must be an absolute frontend directory');
const { chromium } = await import(pathToFileURL(join(root, 'node_modules/playwright/index.mjs')).href);
const digest = bytes => createHash('sha256').update(bytes).digest('hex');

function manifest(file, expected) {
  const bytes = readFileSync(new URL(file, import.meta.url));
  assert.equal(digest(bytes), expected, file);
  return new Map(bytes.toString().trimEnd().split('\n').map(line => ['/' + line.slice(66), line.slice(0, 64)]));
}
const previous = manifest(pathToFileURL(join(root, '..', 'QuantLab',
  'openspec/changes/archive/2026-12-30-redesign-stock-quote/evidence/r4/packages/merged.sha256')).href,
  '6ce8e9da2b491f81b4ca470b344557971f4a18fbe9d7eed8ce3c42bc20e70c73');
const current = manifest('./web.sha256', 'e1cbb6b242d95c8ed3e2ecee17b2c68cedfb4997b59d9fb5d7bf5b59ae956331');
const api = {
  strategies: '/api/v1/research/assets',
  community: '/api/v1/community/feed',
  etfs: '/api/v1/markets/etfs',
};
const mime = response => (response.headers()['content-type'] || '').split(';')[0].trim().toLowerCase();
const browser = await chromium.launch({ headless: true });
const errors = [];

async function tab(files) {
  const context = await browser.newContext({ baseURL: origin, serviceWorkers: 'block' });
  // Routing also disables the HTTP cache, so old lazy chunks must really be served after the switch.
  await context.route('**/*', route => {
    const request = route.request();
    const url = new URL(request.url());
    const publicRead = !url.pathname.startsWith('/api/') ||
      (Object.values(api).includes(url.pathname) &&
        (url.pathname !== api.strategies || url.searchParams.get('scope') === 'square'));
    if (url.origin === origin && request.method() === 'GET' && publicRead) return route.continue();
    errors.push('blocked ' + request.method() + ' ' + url.pathname);
    return route.abort();
  });
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  const assets = new Map();
  const pending = [];
  let documents = 0;
  page.on('pageerror', e => errors.push('page error ' + e.name));
  page.on('console', msg => {
    if (msg.type() === 'error') errors.push('console error at ' + new URL(page.url()).pathname);
  });
  page.on('requestfailed', req => errors.push('request failed ' + new URL(req.url()).pathname));
  page.on('response', response => {
    const path = new URL(response.url()).pathname;
    if (response.request().resourceType() === 'document') documents++;
    if (response.status() !== 200) errors.push(response.status() + ' ' + path);
    if (!/\.(js|css)$/.test(path)) return;
    pending.push((async () => {
      const type = mime(response);
      assert.match(type, path.endsWith('.css') ? /^text\/css$/ : /^(application|text)\/(java|ecma)script$/, path);
      assert.equal(digest(await response.body()), files.get(path), path);
      assets.set(path, type);
    })().catch(e => errors.push(path + ' ' + e.message)));
  });
  async function verify(label) {
    await page.waitForLoadState('networkidle');
    await Promise.all(pending);
    assert.deepEqual(errors, []);
    const entries = await page.locator('script[type=module][src],link[rel=stylesheet],link[rel=modulepreload]')
      .evaluateAll(nodes => nodes.map(n => new URL(n.src || n.href).pathname));
    const js = entries.find(path => /^\/assets\/index-.*\.js$/.test(path));
    const css = entries.find(path => /^\/assets\/index-.*\.css$/.test(path));
    assert.ok(js && css, 'missing entry JS or CSS');
    for (const path of entries) assert.ok(assets.has(path), 'unverified resource ' + path);
    console.log(label, js, assets.get(js), css, assets.get(css), 'verified assets', assets.size);
  }
  async function open(path, reload = false) {
    const response = reload ? await page.reload() : await page.goto(path);
    assert.equal(response.status(), 200, path);
    assert.equal(mime(response), 'text/html', path);
    assert.equal(digest(await response.body()), files.get('/index.html'), path + ' index.html');
  }
  return { page, assets, open, verify, documents: () => documents };
}

async function publicPage(t, path, endpoint, heading, navigate) {
  const [response] = await Promise.all([
    t.page.waitForResponse(r => new URL(r.url()).pathname === endpoint), navigate(),
  ]);
  assert.equal(response.status(), 200, endpoint);
  const result = await response.json();
  assert.equal(result.code, 0, endpoint);
  assert.ok(result.data, endpoint);
  await t.page.getByRole('heading', { name: heading, exact: true }).first().waitFor();
  assert.equal(new URL(t.page.url()).pathname, path.split('?')[0]);
  if (endpoint === api.strategies) {
    const requestedKind = new URL(path, origin).searchParams.get('kind') || 'all';
    assert.equal(new URL(response.url()).searchParams.get('kind'), requestedKind);
    assert.deepEqual(result.data.warnings || [], []);
    await t.page.locator('article.entry, .hub .ant-empty').first().waitFor();
  } else if (endpoint === api.community) {
    await t.page.getByRole('button', { name: '登录后发布' }).waitFor();
    await t.page.locator('.ant-list-item, .ant-empty').first().waitFor();
  } else {
    await t.page.getByRole('heading', { name: 'ETF 产品对比' }).waitFor();
    await t.page.locator('.ant-table-row, .ant-table-placeholder').first().waitFor();
  }
}

async function run() {
  if (rehearsal) console.log('REHEARSAL ONLY: previous release, no switch');
  const old = await tab(previous);
  await old.open('/welcome');
  await old.page.getByRole('heading', { name: '练交易，验证策略' }).waitFor();
  await old.verify('before /welcome');
  const seen = new Set(old.assets.keys());
  if (!rehearsal) {
    const input = createInterface({ input: process.stdin, terminal: false });
    try {
      console.log('READY');
      const line = await input[Symbol.asyncIterator]().next();
      assert.ok(!line.done && line.value.trim() === 'SWITCHED', 'expected SWITCHED on stdin');
    } finally {
      input.close();
    }
  }

  const nav = old.page.getByRole('navigation', { name: '网站导航' });
  await publicPage(old, '/strategies', api.strategies, '策略研究',
    () => nav.getByRole('link', { name: '策略广场' }).click());
  await old.verify('old tab /strategies');
  const lazy = [...old.assets.keys()].find(path =>
    /^\/assets\/StrategyList-.*\.js$/.test(path) && !seen.has(path) && !current.has(path));
  assert.ok(lazy, 'no old-only lazy strategy bundle fetched on navigation');
  assert.equal(old.documents(), 1, 'old document was replaced');
  console.log('verified old lazy chunk', lazy, old.assets.get(lazy));

  const fresh = await tab(rehearsal ? previous : current);
  for (const [path, endpoint, heading] of [
    ['/strategies?tab=square&kind=strategy', api.strategies, '策略研究'],
    ['/strategies?tab=square&kind=portfolio', api.strategies, '策略研究'],
    ['/community', api.community, '社区'],
    ['/markets/etfs', api.etfs, 'ETF 雷达'],
  ]) {
    for (const reload of [false, true]) {
      await publicPage(fresh, path, endpoint, heading, () => fresh.open(path, reload));
      await fresh.verify((reload ? 'refresh ' : 'direct ') + path);
    }
  }
  for (const target of ['/portfolios/new', '/strategies/new']) {
    await fresh.open(target);
    await fresh.page.waitForURL(url => url.pathname === '/login' && url.searchParams.get('next') === target);
    await fresh.page.locator('input[type=password]').first().waitFor();
    await fresh.verify('guest login redirect ' + target);
  }
  assert.deepEqual(errors, []);
}

try {
  await run();
  console.log(rehearsal ? 'REHEARSAL COMPLETE: previous release only; no deployment verified' :
    'PASS anonymous browser checks');
} catch (e) {
  console.error('FAIL', e.message, errors);
  process.exitCode = 1;
} finally {
  await browser.close();
}
