import {createRequire} from 'node:module';const {chromium}=createRequire(process.cwd()+'/package.json')('playwright');
import assert from 'node:assert/strict';
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1095, height: 978 } });
const url = process.env.COMMUNITY_BASE_URL || 'http://127.0.0.1:5198';
assert.match(url, /^http:\/\/127\.0\.0\.1:\d+$/);
await page.addInitScript(() =>
  localStorage.setItem(
    'quantlab-auth',
    JSON.stringify({ state: { userId: 1, accessToken: 'fixture', isAuthenticated: true }, version: 0 }),
  ),
);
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
  if (p.endsWith('/formula-source')) data={content_id:3,name:'原帖',expression:'CLOSE>MA(CLOSE,5)',formula_profile:'quantlab_v1',rule_type:'stock_select',revision:'rev1',can_screen:true,can_train:true};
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
page.setDefaultTimeout(6000);
let writes=0;page.on('request',r=>{if(r.method()==='POST'&&/screen|trainings|formulas/.test(r.url()))writes++});
try {
 await page.goto(url+'/community?board=formula');
 const card=page.locator('[data-post="3"]');
 for(const label of ['公式选股','K 线训练']){
  await card.getByText(label,{exact:true}).click();
  await page.getByText('社区公式 · 原帖',{exact:true}).first().waitFor();
  if (label==='公式选股'){
   await page.getByText('复制为可编辑草稿').click();
   await page.getByRole('dialog').getByRole('button',{name:/取.*消/}).click();
   await page.getByText('复制为可编辑草稿').waitFor();
  }
  await page.getByText('返回社区',{exact:true}).first().click();
  await card.waitFor();
  assert.match(page.url(),/board=formula/);
  assert.equal(writes,0);
  console.log(label,'return to formula board, no writes');
 }
}finally{await browser.close()}
