// Run with the two loopback Go fixtures. Uses the real component, client,
// gateway and RPC, without requiring a logged-in browser or a production URL.
import { createServer } from 'vite';
import { resolve } from 'node:path';
const { chromium } = await import(process.env.PLAYWRIGHT_PATH || 'playwright');
const codes =
  '600000,600004,600006,600007,600008,600009,600010,600011,600012,600015,600016,600017,600018,600019,600020,600021,600022,600023,600025,600026,600027,600028,600029,600030,600031,600032,600033,600035,600036,600037'.split(
    ',',
  );
const server = await createServer({
  configFile: false,
  logLevel: 'error',
  resolve: { alias: { '@': resolve('src') } },
  esbuild: { jsx: 'automatic' },
  server: { host: '127.0.0.1', port: 56552, strictPort: true, proxy: { '/api': 'http://127.0.0.1:56551' } },
  plugins: [
    {
      name: 'pattern-fixture',
      resolveId(id) {
        if (id === '/bench.jsx') return resolve('bench.jsx');
      },
      load(id) {
        if (id === resolve('bench.jsx'))
          return `
      import {createRoot} from 'react-dom/client';
      import {QueryClient, QueryClientProvider} from '@tanstack/react-query';
      import PatternScreen from './src/components/PatternScreen';
      const root = createRoot(document.querySelector('#root'));
      window.choose = code => root.render(<QueryClientProvider client={new QueryClient()}>
        <PatternScreen key={code} code={code} codes={['000001','000002','000333','000651','600519','601318','600036','600030','600900','688017']} />
      </QueryClientProvider>);
      window.choose('688017');`;
      },
      configureServer(s) {
        s.middlewares.use((req, res, next) => {
          if (req.url !== '/bench') return next();
          res.setHeader('content-type', 'text/html; charset=utf-8');
          res.end('<div id="root"></div><script type="module" src="/bench.jsx"></script>');
        });
      },
    },
  ],
});
await server.listen();
const browser = await chromium.launch({ headless: true });
const page = await browser.newPage({ viewport: { width: 1440, height: 960 } });
page.setDefaultTimeout(10000);
page.on('pageerror', (e) => console.error(e));
page.on('response', (r) => {
  if (!r.ok()) console.error(r.status(), r.url());
});
const samples = { preview: [], all: [], watchlist: [] };
try {
  await page.goto('http://127.0.0.1:56552/bench');
  await page.getByRole('button', { name: '形态选股' }).waitFor();
  const {default:assert}=await import('node:assert/strict');

  await page.getByRole('button',{name:'形态选股'}).click();
  await page.getByLabel('起始交易日').waitFor();
  for(const n of [9,10,60,61,30]){
    await page.getByLabel('起始交易日').selectOption(String(120-n));
    assert.equal(await page.getByRole('button',{name:'开始匹配'}).isDisabled(), n<10||n>60);
  }
  await page.getByRole('button',{name:'开始匹配'}).click();
  const buttons=page.locator('.ps-list button');
  await buttons.nth(1).click();
  assert.equal(await buttons.count(),50);
  const selected=await buttons.nth(1).innerText();
  const [tab]=await Promise.all([page.waitForEvent('popup'),page.getByText('新窗口查看个股',{exact:false}).click()]);
  await tab.close();await page.bringToFront();
  assert.equal(await buttons.nth(1).getAttribute('aria-pressed'),'true');
  assert.equal(await buttons.nth(1).innerText(),selected);
  console.log('PASS 9/10/60/61 bars, top 50, comparison state after return');
  const endpoint='http://127.0.0.1:56551/api/v1/markets/';
  const p={stock_code:'688017',end:'2026-12-24',sample:false};
  const v=(await (await page.request.get(endpoint+'pattern-bars',{params:p})).json()).data;
  assert.equal(v.reference.bars.at(-1).date,'2026-12-24');
  assert.equal(v.as_of,'2026-12-25');
  const q={preview:p,revision:v.revision,start:v.reference.bars.at(-30).date,end:p.end,weights:{shape:40,candle:20,volume:20,ma:10,amplitude:10},min_score:85,universe:'all'};
  const post=change=>page.request.post(endpoint+'pattern-screen',{data:{...q,...change}});
  const a=(await (await post({})).json()).data;
  assert.equal(a.scanned,a.valid+Object.values(a.excluded).reduce((a,b)=>a+b,0));
  console.log("historical hits",a.hits,"returned",a.items.length);assert.equal(a.items.length,Math.min(a.hits,50));assert(a.hits>0);
  for(const [i,item] of a.items.entries()){
    assert.equal(item.bars.at(-1).date,'2026-12-25');assert.notEqual(item.code,'688017');
    if(i){const prev=a.items[i-1];assert(prev.total>item.total||(prev.total===item.total&&prev.code<item.code))}
  }
  for(const change of [{universe:'watchlist',guest_codes:[]},{revision:'old'},{min_score:101},{weights:{shape:0}}]) assert.equal((await post(change)).status(),400);
  assert.equal((await page.request.get(endpoint+'pattern-bars?stock_code=688815')).status(),400);
  console.log('PASS cutoff 2026-12-24 vs 2026-12-25, rankings, conservation, empty list, stale revision, invalid score/weights, insufficient history');
}finally{await browser.close();await server.close()}
