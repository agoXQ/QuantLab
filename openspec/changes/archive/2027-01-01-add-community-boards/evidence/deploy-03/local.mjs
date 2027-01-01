import {createRequire} from 'node:module'
import assert from 'node:assert/strict'
import {createHash} from 'node:crypto'
import fs from 'node:fs'
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright')
const {preview}=createRequire(process.cwd()+'/package.json')('vite'); const server=await preview({preview:{host:'127.0.0.1',port:5236,strictPort:true}}); const site='http://127.0.0.1:5236'
const browser=await chromium.launch()
const ctx=await browser.newContext({baseURL:site})
const old=await browser.newPage({baseURL:'https://quantlab.wang'})
const errors=[]
old.on('pageerror',()=>errors.push('old page'))
const digest=b=>createHash('sha256').update(b).digest('hex')
const signal=msg=>process.stdout.write(msg+'\n')
const manifest=JSON.parse(fs.readFileSync(new URL('f-files.json',import.meta.url)))
try{
  if (!process.env.NEW_ONLY){
    const response=await old.goto('/login',{waitUntil:'domcontentloaded'})
    assert.equal(digest(await response.body()),'2867c341be47d56445c9a6e478da281d2a36bdcb024ae023c9bc113043b52ab4')
    await old.locator('input[type=password]').first().waitFor({timeout:15000})
    signal('OLD_READY')
    await new Promise(resolve=>process.stdin.once('data',resolve))
    await old.evaluate(()=>{history.pushState({},'', '/forward/arena');window.dispatchEvent(new PopStateEvent('popstate'))})
    await old.locator('.fw strong.fw-name').filter({hasText:'策略竞技场'}).waitFor({timeout:15000})
    signal('Old tab lazy route PASS')
  }
  const page=await ctx.newPage()
const date = '2027-01-01';
let mine = null,
  deleted = false,
  votes = 0,
  deletes = 0,
  checks = 0,
  midnight = false,
  expired = false,
  layout = false;
const records = [1, 2, 3].map((id) => ({
  content: {
    id,
    author_id: id === 2 ? 2 : 1,
    author: { name: '小陈' },
    created_at: 1798761600,
    content_type: id === 3 ? 'formula' : 'stock_prediction',
    title: id === 3 ? '趋势研判' : '博思软件（300525）· 未来 5 个交易日看涨',
    summary: id === 3 ? 'CLOSE>MA(CLOSE,5)' : '我在 2027-01-01 的走势投票中选择了看涨。',
    tags: id === 3 ? ['均线'] : [],
    formula: id === 3 ? { can_screen: true, can_train: true, rule_type: 'stock_select' } : undefined,
  },
}));
const poll = (content_id) => ({
  content_id,
  available: true,
  code: '300525',
  name: '博思软件',
  vote_date: date,
  reason: layout ? '' : '留意成交量',
  author_direction: 'up',
  poll: {
    state: expired ? 'closed' : 'open',
    server_time: date + (midnight ? 'T23:59:58' : 'T18:00:00') + '+08:00',
    closes_at: '2027-01-02T00:00:00+08:00',
    mine,
    up_tenths: mine ? 333 : 500,
    down_tenths: mine ? 667 : 500,
  },
});
await page.route('**/api/v1/**', (r) => {
  const req = r.request(),
    { pathname: p, searchParams: s } = new URL(req.url());
  const ids = (s.get('ids') || '').split(',').map(Number);
  let data = { items: [] };
  if (p.endsWith('/feed'))
    data.items = records.filter(
      ({ content: c }) =>
        (!deleted || c.id !== 1) &&
        (s.get('scope') !== 'mine' || c.author_id === 1) &&
        (s.get('board') !== 'formula' || c.id === 3),
    );
  if (layout && p.endsWith('/feed')) {
    data.items = [
      {
        content: {
          id: 4,
          created_at: 1798761600,
          content_type: 'training',
          title: '训练复盘 · 测试股票',
          author: { name: '小陈' },
          summary: '区间：2025-01-01 → 2025-04-01\n收益：12%\n最大回撤：8%',
        },
      },
      records[0],
      { content: { ...records[2].content, summary: 'CLOSE > MA(CLOSE,10)\nAND VOL > 0' } },
      {
        content: {
          id: 5,
          created_at: 1798761600,
          content_type: 'post',
          title: '今天的行情怎么看？',
          author: { name: '小李' },
        },
      },
    ];
  }
  if (p.endsWith('/reactions'))
    data.items = ids.map((content_id) => ({
      content_id,
      available: true,
      liked: false,
      favorited: false,
      like_count: 0,
      favorite_count: 0,
    }));
  if(p.endsWith('/300525/history')){
    assert.equal(s.get('to'),date)
    data={chart_ready:true,items:Array.from({length:60},(_,i)=>{const a=10+i*.03+Math.sin(i/5)*.9;const b=a+Math.cos(i*7.4)*.21;return {code:'300525',trade_date:new Date(Date.UTC(2026,11,31-(59-i))).toISOString().slice(0,10),open:a.toFixed(2)*1,close:b.toFixed(2)*1,low:+(Math.min(a,b)-.14).toFixed(2),high:+(Math.max(a,b)+.17).toFixed(2),volume:1200+i*15}})}
  }
  if (p.endsWith('/prediction-polls')) data.items = ids.map(poll);
  if (p.endsWith('/vote')) {
    votes++;
    mine = req.postDataJSON().direction;
    data = poll(1);
  }
  if (req.method() === 'DELETE') {
    deleted = true;
    deletes++;
    return r.abort();
  }
  if (p.endsWith('deletion-state')) {
    checks++;
    data = { content_id: 1, deleted };
  }
  return r.fulfill({ json: { code: 0, data, meta: { has_more: false } } });
});
  page.setDefaultTimeout(16000)
  page.on('pageerror',()=>errors.push('runtime'))
  page.on('response',r=>{if(r.url().includes('/assets/')&&r.status()>=400)errors.push('static')})
  for(const width of [1280,360]){
    await page.setViewportSize({width,height:840})
    for(const open of [()=>page.goto('/community?board=stock'),()=>page.reload()]){
      const r=await open()
      assert.equal(r.status(),200)
      assert.equal(digest(await r.body()),manifest['dist/index.html'])
      assert.equal(new URL(page.url()).searchParams.get('board'),'stock')
      const nav=page.locator('.community-board nav')
      await nav.getByText('个股预测',{exact:true}).waitFor()
      assert.equal(await nav.locator('a').count(),6)
      await page.locator('[data-post],.community-board .ant-empty').first().waitFor()
      if (await page.locator('[data-post]').count()){
        const first=page.locator('[data-post]').first()
        await first.locator('strong').first().waitFor()
        assert.doesNotMatch(await first.innerText(),/用户\s*#\d+/)
        const ratio=first.locator('.daily-ratios')
        await ratio.waitFor()
        signal('Confirmed stock board and ratio '+width)
        assert.doesNotMatch(await ratio.innerText(),/\d+\s*票/)
        await first.locator('h3 button').click()
        const dialog=page.getByRole('dialog')
        await dialog.locator('.daily-ratios').waitFor()
        await dialog.locator('canvas, [role=alert]').first().waitFor()
        signal('Chart '+width+' '+(await dialog.locator('canvas').count()?'canvas':'market notice'))
        await page.keyboard.press('Escape')
        await dialog.waitFor({state:'hidden'})
      }
    }
    {
      const nav=page.locator('.community-board nav')
      await nav.getByText('公式讨论',{exact:true}).click()
      await page.waitForURL('**/community?board=formula')
      await page.locator('[data-post],.community-board .ant-empty').first().waitFor()
      signal('Board deep link, author, proportion, modal, formula navigation '+width+' PASS')
    }
  }
  assert.deepEqual(errors,[])
  signal('Community browser PASS')
} finally {await browser.close();process.stdin.pause();await server.close()}
