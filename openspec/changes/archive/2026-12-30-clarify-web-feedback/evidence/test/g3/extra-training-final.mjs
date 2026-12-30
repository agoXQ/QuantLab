import assert from 'node:assert/strict';
const { check, tdx } = await import(process.env.FE + '/scripts/research-fixture.browser.mjs');
const ok = (r, data, meta = {}) => r.fulfill({ json: { code: 0, data, meta } });
const fail = (r,status=503) => r.fulfill({status, json: {code:status,message:'临时不可用'}});
const item = (id,name) => ({id,name,expression:'C > O',rule_type:'stock_select',formula_profile:tdx});
const exact = (p, text) => p.getByText(text,{exact:true}).first().waitFor();
const noEmpty = async p => assert.equal(await p.getByText(/没有匹配的训练记录|暂无训练记录|仅概览/).count(),0);
const emptyText = '暂无训练记录，完成训练后可在这里复盘';
const filteredText = '没有匹配的训练记录';
const sample = (security_name,i=1) => ({
  result_id:'r'+i,session_id:String(i),security_name,symbol:'600000',
  profit_amount:-42,return_rate:-0.0042,start_trade_date:'2026-01-05',is_win:false
});
async function setup(p,reply,overview=false) {
  const queries=[];
  await p.route('**/api/v1/trainings/overview*',r=>ok(r,{recent_records:overview?[sample('仅概览')]:[]}));
  await p.route('**/api/v1/trainings/records?*',async r=>{
    const q=Object.fromEntries(new URL(r.request().url()).searchParams);
    queries.push(q);
    const data=await reply(q);
    if(typeof data==='number') return fail(r,data);
    return ok(r,{items:data.items},{total:data.total??data.items.length});
  });
  await p.goto('/trainings');
  const symbol=p.getByPlaceholder('如 600000',{exact:true});
  const form=p.locator('form').filter({has:symbol});
  const submit=()=>form.getByRole('button',{name:/查\s*询/}).click();
  const reset=()=>form.getByRole('button',{name:/重\s*置/}).click();
  return {queries,symbol,form,submit,reset};
}

check('22 24 | zero unfiltered, whitespace not submitted, create training opportunities',async({p,btn,see})=>{
  let posts=0;
  await p.route('**/api/v1/trainings',r=>{
    assert.equal(r.request().method(),'POST');
    posts++;
    return ok(r,{batch_id:'g3-fixture',opportunities:[]});
  });
  const {queries,symbol,submit}=await setup(p,()=>({items:[]}));
  await exact(p,emptyText);
  assert.equal(await btn('清空筛选').count(),0);
  await symbol.fill('abc');
  await exact(p,emptyText);
  assert.equal(queries.length,1);
  await submit();
  await exact(p,filteredText);
  assert.equal(queries.at(-1).symbol,'ABC');
  await symbol.fill('  ');
  await exact(p,filteredText);
  assert.equal(queries.length,2);
  await submit();
  await exact(p,emptyText);
  assert.ok(!queries.slice(2).some(q=>q.symbol||q.only_win));
  assert.ok(await p.getByRole('button',{name:/快速开始/}).isEnabled());
  await btn('自定义设置').click();
  await p.getByRole('button',{name:/查找可练习的行情/}).click();
  await see('训练机会已生成');
  assert.equal(posts,1);
  console.log('22 24',queries,'POST /trainings',posts);
});

check('23 24 | reset each filter from page 2 to 1, accurate total and outcome',async({p,see})=>{
  await p.clock.setFixedTime(new Date('2025-02-15T08:00:00Z'));
  const {queries,form,symbol,submit,reset}=await setup(p,q=>{
    if (q.symbol||q.start_date||q.end_date||q.only_win||q.source_strategy_id) return {items:[]};
    return q.page==='1' ? {items:Array.from({length:8},(_,i)=>sample('亏损样本'+(i+1),i+1)),total:9}
      : {items:[sample('亏损样本9',9)],total:9};
  },true);
  const win=async()=>{
    await form.locator('.ant-select').click();
    await p.locator('.ant-select-item-option').filter({hasText:'盈利'}).click();
  };
  const dates=async()=>{
    const range=form.locator('.ant-picker-input input');
    await range.first().click();
    await p.locator('td.ant-picker-cell-in-view[title="2025-02-02"]:visible').first().click();
    await p.locator('td.ant-picker-cell-in-view[title="2025-02-10"]:visible').first().click();
  };
  for(const [apply,expected] of [
    [win,{only_win:'true'}],
    [()=>symbol.fill(' abc '),{symbol:'ABC'}],
    [()=>form.getByRole('spinbutton').fill('7'),{source_strategy_id:'7'}],
    [dates,{start_date:'2025-02-02',end_date:'2025-02-10'}],
  ]){
    await see('共 9 条训练记录');
    await see('亏损样本1');
    await p.locator('.ant-pagination-item-2').click();
    await see('亏损样本9');
    const n=queries.length;
    await apply();
    assert.equal(queries.length,n);
    await see('亏损样本9');
    await submit();
    await exact(p,filteredText);
    assert.deepEqual(queries.at(-1),{page:'1',page_size:'8',...expected});
    assert.equal(await p.getByText(/仅概览|亏损样本/).count(),0);
    await reset();
    await see('亏损样本1');
    await see('共 9 条训练记录');
    await p.locator('.ant-pagination-item-active.ant-pagination-item-1').waitFor();
    assert.equal(await symbol.inputValue(),'');
    assert.equal(await form.getByRole('spinbutton').inputValue(),'');
    assert.equal(await form.locator('.ant-picker-input input').first().inputValue(),'');
    assert.match(await form.locator('.ant-select').innerText(),/全部/);
    console.log('23',expected,'=> page1, 9 records');
  }
});

check('25 26 | stale empty hidden, slow empty loses to new result, retry preserves submitted query',async({p,see})=>{
  const gate=Promise.withResolvers();
  let failed=true;
  const {symbol,submit,queries}=await setup(p,async q=>{
    if(q.symbol==='SLOW') await gate.promise;
    if(q.symbol==='FAST') return {items:[sample('当前选中')],total:1};
    if(q.symbol==='FAIL') return failed ? 503 : {items:[sample('本次恢复')],total:1};
    return {items:[]};
  },true);
  await exact(p,emptyText);
  await symbol.fill('slow');
  await submit();
  await see('正在加载训练记录');
  await noEmpty(p);
  await symbol.fill('fast');
  await submit();
  await see('当前选中');
  await see('共 1 条训练记录');
  const late=p.waitForResponse(r=>r.url().includes('symbol=SLOW'));
  gate.resolve();
  await late;
  await p.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
  await see('当前选中');
  await see('共 1 条训练记录');
  await noEmpty(p);
  await symbol.fill('fail');
  await submit();
  await see('训练记录加载失败');
  await noEmpty(p);
  await symbol.fill('unsubmitted');
  failed=false;
  const n=queries.length;
  await p.getByRole('button',{name:/重\s*试/}).click();
  await see('本次恢复');
  assert.equal(queries.length,n+1);
  assert.equal(queries.at(-1).symbol,'FAIL');
  assert.equal(await symbol.inputValue(),'unsubmitted');
  await noEmpty(p);
  console.log('25 26',queries);
});
