import assert from 'node:assert/strict';
const {check} = await import(process.cwd() + '/scripts/research-fixture.browser.mjs');

check('strategy-ac-01-06-07-08', async ({ p, btn, see }) => {
  p.setDefaultTimeout(10000);
  const gateway = process.env.QL_PICKER_GATEWAY;
  assert.match(gateway,/^http:\/\/127\.0\.0\.1:\d+$/);
  const batches = [], writes = [], bad = [];
  const name = p.getByLabel('组合名称');
  const search = p.locator('.box .ant-select').first().getByRole('combobox');
  const option = (part) => p.locator('.ant-select-item-option:visible').filter({hasText: part});
  const members = p.locator('.member');
  const weight = p.getByLabel('资金权重百分比');
  const save = () => btn('保存版本').click();
  let withdrawn = false;
  const flip = async visibility => {
    assert.equal((await p.request.post(gateway+'/fixture/'+visibility)).status(),204);
    withdrawn = visibility==='PRIVATE';
  };
  const versions = async () => {
    await p.locator('.member b').filter({hasText:'私有A'}).waitFor();
    await p.locator('.member b').filter({hasText:'公开C'}).waitFor();
    assert.equal(await members.count(),2);
    assert.deepEqual(await members.locator('.ant-select').allTextContents(),['1','2']);
    for (let i=0;i<2;i++) await members.nth(i).getByText('50%',{exact:true}).waitFor();
  };
  p.on('request', req=>{
    const {pathname} = new URL(req.url());
    if (pathname.startsWith('/api/v1/') && req.method()==='POST') writes.push(pathname);
  });
  await p.route(/\/api\/v1\/(?:research\/assets|strategies\/\d+|portfolios\/)/, async r=>{
    const u = new URL(r.request().url());
    const assets = u.pathname.endsWith('/research/assets');
    const rejectPrivate = withdrawn && ['/api/v1/strategies/2','/api/v1/strategies/2/versions'].includes(u.pathname);
    const now = performance.now();
    const response = await r.fetch({url:gateway+u.pathname+u.search});
    const end = performance.now();
    if (assets){
      const {data} = await response.json();
      batches.push({start:now,end,query:u.searchParams.get('q')||'',scope:u.searchParams.get('scope'),cursor:u.searchParams.get('cursor'),items:data.items});
    }
    if (rejectPrivate) assert.equal(response.status(),403);
    else if (response.status()>=400) bad.push([u.pathname,response.status()]);
    return r.fulfill({response});
  });
  const logTiming = (b,label) => console.log(label, JSON.stringify({
    requests:b.length, pages:b.map(x=>[x.scope,x.cursor,x.items.length,+(x.end-x.start).toFixed(1)]),
    elapsedMs:+(Math.max(...b.map(x=>x.end))-Math.min(...b.map(x=>x.start))).toFixed(1)
  }));
  await p.goto('/portfolios/new');
  await name.fill('均衡组合');
  await save();
  await see(/请至少选择两个不同单策略/);
  await search.click();
  await option('私有A').waitFor();
  assert.equal(await option('公开B').count(),1);
  assert.equal(await option(/未保存版本|已归档|他人私有/).count(),0);
  const first = batches.slice();
  logTiming(first,'AC01 initial [scope,cursor,rows,ms]');
  assert.equal(first.length,3);
  const c = first.find(x=>x.scope==='square'&&x.cursor==='100');
  assert.equal(c.items[0].name,'公开C');
  const choices=first.flatMap(x=>x.items);
  assert.equal(choices.filter(x=>x.name==='公开B').length,2);
  assert.ok(choices.some(x=>x.name==='未保存版本'&&!x.version_id));
  assert.ok(choices.every(x=>x.kind==='strategy'&&!['他人私有','已归档'].includes(x.name)));
  await search.fill('私有A');
  await option('私有A').waitFor();
  await search.press('Enter');
  await option('私有A').waitFor({state:'hidden'});
  await save();
  await see(/请至少选择两个不同单策略/);
  assert.equal(await members.count(),1);
  await search.click();
  await option('公开B').waitFor();
  assert.equal(await option('私有A').count(),0);
  await search.fill('公开C');
  await option('公开C').waitFor();
  const query = batches.filter(x=>x.query==='公开C');
  logTiming(query,'AC01 query [scope,cursor,rows,ms]');
  assert.deepEqual(query.map(x=>x.scope).sort(),['mine','square']);
  await search.press('Enter');
  await btn('资金分配').click();
  const set = async (i, v) => {
    await weight.nth(i).fill(String(v));
    await weight.nth(i).blur();
  };
  for (const [a,b] of [[0,100],[49,50],[51,50]]) {
    await set(0,a);
    await set(1,b);
    await save();
    await see('每项权重须大于零，合计须为 100%');
    assert.equal(await name.inputValue(),'均衡组合');
    assert.deepEqual([Number(await weight.first().inputValue()),Number(await weight.last().inputValue())],[a,b]);
  }
  assert.deepEqual(writes,[]);
  console.log('AC07 0/1 members, duplicate excluded, weights 0+100 49+50 51+50 rejected; writes=0');
  await btn('等权分配').click();
  await btn('组合调仓').click();
  await see('每月再平衡');
  await btn('组合风控').click();
  const draw = p.getByLabel('组合最大回撤');
  await draw.fill('10');
  await draw.blur();
  await flip('PRIVATE');
  await save();
  await see(/第 2 个成员.*重新选择/);
  assert.equal(await name.inputValue(),'均衡组合');
  assert.equal(Number(await draw.inputValue()),10);
  await btn('策略选择').click();
  await versions();
  await flip('PUBLIC');
  await members.last().getByRole('button',{name:/移\s*除/}).click();
  await search.fill('公开C');
  await option('公开C').waitFor();
  await search.press('Enter');
  await btn('等权分配').click();
  await versions();
  await save();
  await p.waitForURL(/\/portfolios\/\d+$/);
  const id = p.url().split('/').at(-1);
  await see(/当前配置 V1 · 未发布/);
  console.log('AC08 400 on lost access, name/weights/versions/drawdown retained; reselected C, saved V1');
  for (const copy of [false,true]) {
    if (copy) await p.goto('/portfolios/new?copy='+id+'&version=1');
    else await p.getByText(/编辑组合 V1/).first().click();
    await name.waitFor();
    assert.equal(await name.inputValue(),'均衡组合'+(copy?' · 副本':''));
    await versions();
    await btn('组合风控').click();
    assert.equal(Number(await draw.inputValue()),10);
    await see(/2 个子策略 · 每月再平衡/);
    await btn('策略选择').click();
    await search.click();
    await search.fill('公开B');
    await option('公开B').waitFor();
    await search.press('Enter');
    await p.locator('.member b').filter({hasText:'公开B'}).waitFor();
    assert.equal(await members.count(),3);
    // Selecting a member clears q and refetches both sources. Keep the page alive until telemetry reads finish.
    await p.waitForLoadState('networkidle');
    console.log('AC06',copy?'copy':'edit','A v1 50%, C v2 50%, monthly, drawdown 10%, add B ok');
  }
  assert.deepEqual(writes,['/api/v1/portfolios/versions','/api/v1/portfolios/versions']);
  assert.deepEqual(bad,[['/api/v1/portfolios/versions',400]]);
});
