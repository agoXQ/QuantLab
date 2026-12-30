import { after, test } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'vite';
import { chromium } from 'playwright';
import { locatedPage, selectScope } from './scripts/stock-location-fixture.mjs';

const server = await createServer({ server: { host: '127.0.0.1', port: 5417 } });
await server.listen();
const browser = await chromium.launch();
after(async () => {
  await browser.close();
  await server.close();
});
const date = '2026-12-14';
const stock = (stock_code, stock_name, exchange = 'SZSE', industry = '') => ({
  stock_code,
  stock_name,
  exchange,
  industry,
});
const east = stock('600693', '东百集团', 'SSE', '百货零售');
const ying = stock('000620', '盈新发展');
const rong = stock('002493', '荣盛石化');
const wan = stock('002654', '万润科技');
const north = stock('920001', '示例北股', 'BSE');
const unknown = stock('600466', '600466', '');
const long = stock('600666', '长名称证券必须支持键盘和触控访问全部资料', 'SSE', '行业分类示例');
const all = [east, ying, rong, wan, stock('601015','陕西黑猫','SSE','煤炭'),stock('603306','华懋科技','SSE','汽车零部件'),stock('000695','滨海能源'),stock('002345','潮宏基'),stock('600232','金鹰股份','SSE'),stock('600604','市北高新','SSE'),stock('600395','盘江股份','SSE'),north];
let x = 42;
const rand=()=> ((x=x*16807%2147483647)/2147483647);
let last = 10.1;
const prices = Array.from({length:80},(_,i)=>{
 const open=last+rand()*.16-.08, close=open+rand()*.52-.238;
 last=close;
 return {open,close, high:Math.max(open,close)+rand()*.16, low:Math.min(open,close)-rand()*.16, volume:Math.floor((rand() + Math.abs(open-close)*3 +.2) * 10530000), amount:119000000}
});
const directory = '/markets/stocks';
const detail = '/markets/600693';
const user = { isAuthenticated: true, userId: 12, accessToken: 'fixture', refreshToken: 'fixture' };

async function setup(t, url, opts = {}) {
  const p = await browser.newPage({
    baseURL: server.resolvedUrls.local[0],
    viewport: opts.viewport || { width: 1366, height: 768 },
    hasTouch: !!opts.viewport,
  });
  const state = { calls: [], errors: [], rows: all, ...opts };
  p.setDefaultTimeout(6000);
  p.on('pageerror', (e) => state.errors.push(e.message));
  t.after(async () => {
    if (process.env.SHOTS && !t.passed)
      await p.screenshot({ path: process.env.SHOTS + '/directory-' + t.name.split(' ')[0] + '.png' });
    await p.close();
    assert.deepEqual(state.errors, []);
  });
  await p.addInitScript(
    ({ guest, auth }) => {
      if (guest)
        localStorage.setItem(
          'quantlab-watchlists',
          JSON.stringify({ version: 0, state: { lists: { guest }, imported: {} } }),
        );
      if (auth) localStorage.setItem('quantlab-auth', JSON.stringify({ version: 0, state: auth }));
    },
    { guest: opts.guest, auth: opts.auth },
  );
  await p.route('**/api/v1/**', async (route) => {
    const { pathname, searchParams: q } = new URL(route.request().url());
    const send = (data) => route.fulfill({ json: { code: 0, data } });
    const fail = () => route.fulfill({ status: 503, json: { code: 50006, message: 'fixture' } });
    if (pathname.endsWith('/securities')) {
      state.calls.push(Object.fromEntries(q));
      if (state.live)
        return route.fulfill({ response: await route.fetch({ url: state.live + pathname + '?' + q }) });
      const exchange = q.get('exchange');
      const keyword = q.get('keyword') || '';
      const matches = state.rows.filter(
        (s) =>
          (!exchange || s.exchange === exchange) &&
          [s.stock_code, s.stock_name].some((v) => v.includes(keyword)),
      );
      const size = Number(q.get('page_size'));
      const page = Number(q.get('page'));
      if (state.block) await state.block;
      if (state.fail) return fail();
      const slice = q.has('anchor_code')
        ? locatedPage(matches, q)
        : page
          ? {
              page,
              page_size: size,
              total: matches.length,
              items: matches.slice((page - 1) * size, page * size),
            }
          : { items: matches };
      return send(exchange && !state.unconfirmed ? { ...slice, applied_exchange: exchange } : slice);
    }
    if (pathname.endsWith('/watchlist')) {
      const rows = state.account ?? [];
      if (state.waitAccount) await state.waitAccount;
      if (state.failAccount) return fail();
      return send({ items: rows });
    }
    if (pathname.includes('/securities/')) {
      const code = pathname.split('/').at(-1);
      return send({ security: state.rows.find((s) => s.stock_code === code) });
    }
    if (pathname.endsWith('/bars')) {
      if (state.failBars) return fail();
      return send({
        items: state.emptyBars
          ? []
          : Array.from({ length: 80 }, (_, i) => ({
              stock_code: q.get('stock_code'),
              trade_date: new Date(Date.parse(date) - (79 - i) * 86400000).toISOString().slice(0, 10),
              ...prices[i],
            })),
      });
    }
    return send({ items: [], total: 0 });
  });
  const button = (name) => p.getByRole('button', { name, exact: true });
  const side = p.locator('.stock-sidebar');
  const search = p.getByLabel('搜索股票', { exact: true });
  const choose = (name) => selectScope(p, name);
  await p.goto(url, { timeout: 30000 });
  await p.locator('.stock-board,.market-center').first().waitFor({ timeout: 20000 });
  return { p, state, button, side, search, choose };
}
async function entered(p, path) {
  await p.locator('.stock-links a,.stock-quote').first().waitFor();
  const url = new URL(p.url());
  assert.equal(url.pathname + url.search, path);
}


for (const width of [618,1366]) test('window '+width, async t=>{
  const {p,side,button,choose,search,state}=await setup(t, '/markets/funds?date='+date,{viewport:{width,height:width===618?665:768},guest:[east,wan,north],auth:user,account:[east,wan,north]});
  const shot=async name=>{await p.mouse.move(width-2,10);await p.waitForTimeout(430);await p.screenshot({path:'./shots/'+name+'-'+width+'.png'});};
  const ts=Date.now();
  await p.getByRole('link',{name:'所有股票'}).click();
  await entered(p,detail+'?date='+date);
  await p.locator('.ql-pane').first().waitFor();
  await p.getByLabel('全部股票 1/12').waitFor();
  console.log(width,'to quote ms',Date.now()-ts,'calls',state.calls);
  if(width>960) await side.locator('.stock-links li').first().waitFor();
  await shot('daily');
  if(width<960) await button('股票列表').click();
  await side.locator('.stock-links li').first().waitFor();
  await shot('list');
  await side.locator('.ant-select').click();
  await p.locator('.ant-select-item-option-content').first().waitFor();
  await shot('scope');
  await p.locator('.ant-select-item-option-content').getByText('深交所',{exact:true}).click();
  await search.fill('002');
  await p.getByLabel('深交所 0/3').waitFor();
  assert.equal(new URL(p.url()).pathname, detail);
  await shot('filter');
  await side.getByText('万润科技').click();
  await p.waitForURL('**/markets/002654?date='+date);
  await p.getByLabel('深交所 2/3').waitFor();
  assert.equal(new URL(p.url()).search,'?date='+date);
  assert.equal(await p.locator('.stock-board-back').getAttribute('href'), '/markets/funds?date='+date);
  await button('下一只').click();
  await p.waitForURL('**/markets/002345?date='+date);
  await p.getByLabel('深交所 3/3').waitFor();
  assert.ok(await button('下一只').isDisabled());
  assert.equal(state.errors.length,0);
  console.log('switch',state.calls);
});

