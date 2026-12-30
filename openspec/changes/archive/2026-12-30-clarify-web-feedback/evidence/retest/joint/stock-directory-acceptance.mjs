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



test('legacy exact keyword, clear and switch within guest list',async t=>{
 const {p,side,search,state}=await setup(t,'/markets?view=watchlist&q=东百&date='+date,{guest:[ying,east]});
 await entered(p,detail+'?date='+date);
 await side.getByText("东百集团").waitFor();
 assert.equal(await search.inputValue(),'东百');
 assert.equal(await side.locator('.stock-links li').count(),1);
 await search.fill('');
 await side.getByText("盈新发展").waitFor();
 assert.equal(await side.locator('.stock-links li').count(),2);
 await side.getByText("盈新发展").click();
 await p.waitForURL('**/markets/000620?date='+date);
 await p.getByRole("heading",{name:"盈新发展"}).waitFor();
 assert.equal(state.calls.length,0);
});
test('overview directly opens K, page 2 using Enter, one browser back',async t=>{
 const {p,side,button}=await setup(t,'/markets',{auth:user});
 await p.getByRole('link',{name:'所有股票'}).click();
 await entered(p,detail);
 await p.locator('.ql-pane').first().waitFor();
 await p.getByLabel('全部股票 1/12').waitFor();
 assert.equal(await p.getByRole('heading',{name:'所有股票'}).count(),0);
 await side.getByText('东百集团').waitFor();
 await button('下一页').click();
 await side.getByText('盘江股份').waitFor();
 assert.equal(new URL(p.url()).pathname,detail);
 await side.locator('.stock-links a').filter({hasText:'盘江股份'}).press('Enter');
 await p.waitForURL('**/markets/600395');
 await p.getByLabel('全部股票 11/12').waitFor();
 assert.equal(await side.locator('button[aria-current]').innerText(),'2');
 await p.goBack();
 await p.waitForURL('**/markets');
});
for (const [width,height] of [[320,568],[390,844],[618,665]]) test('select, reopen, cancel and restore focus '+width,async t=>{
 const {p,side,button}=await setup(t,directory,{viewport:{width,height},auth:user});
 await entered(p,detail);
 await p.locator('.ql-pane').first().waitFor();
 await button('股票列表').tap();
 await side.getByText("盈新发展").tap();
 await p.waitForURL('**/markets/000620');
 await side.waitFor({state:'hidden'});
 await button('股票列表').tap();
 await side.getByText("盈新发展").waitFor();
 await p.keyboard.press('Escape');
 await p.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='股票列表');
 assert.equal(new URL(p.url()).pathname,'/markets/000620');
 assert.ok(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
});
