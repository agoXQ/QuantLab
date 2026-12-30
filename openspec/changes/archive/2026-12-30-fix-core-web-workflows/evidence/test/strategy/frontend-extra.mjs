import assert from 'node:assert/strict';
const {check,edit,tdx,screen}=await import(process.cwd()+'/scripts/research-fixture.browser.mjs');
const candidate=(id,name,version_id)=>({id,name,kind:'strategy',version_id,version:'v'+version_id});
const success=(r,data)=>r.fulfill({json:{code:0,data}});
const formula=p=>p.locator('#rule-formula_text .cm-content');
const overview=p=>p.locator('.st-overview').first().locator('button span');
const noSave=calls=>assert.deepEqual(calls.filter(x=>x.method==='POST'&&/\/(?:strategies|versions|backtests|publish)$/.test(x.path)),[]);

check('AC01/02 paused, empty, wrong kind and existing input',async({p,see})=>{
  let release;
  const held = new Promise(resolve=>release=resolve);
  const sources=[];
  await p.route('**/api/v1/research/assets?*',async r=>{
    sources.push(new URL(r.request().url()).searchParams.get('scope'));
    await held;
    await success(r,{items:[candidate(8,'无版本',0),{...candidate(7,'组合本身',1),kind:'portfolio'}],next_cursor:''});
  });
  await p.goto('/portfolios/new');
  const name=p.getByLabel('组合名称');
  await name.fill('保留这个名称');
  await p.locator('.box .ant-select').first().click();
  try{await see('正在加载候选…')} finally{release()}
  await see('尚无可用版本，请先保存单策略或选用已公开策略');
  assert.deepEqual(sources.sort(),['mine','square']);
  assert.equal(await p.locator('.ant-select-item-option:visible').count(),0);
  assert.equal(await name.inputValue(),'保留这个名称');
});

check('AC03/04 clear query, failed source, reselect C, preserve A v1 and 37%',async({p,btn,see})=>{
  let retried=false;
  await p.route('**/api/v1/research/assets?*',async r=>{
    const u=new URL(r.request().url());
    const q=u.searchParams.get('q');
    const mine=u.searchParams.get('scope')==='mine';
    if(q==='公开C'&&!mine&&!retried) {
      retried=true;
      return r.fulfill({status:503,json:{message:'模拟故障'}});
    }
    const a=candidate(1,'本人A',retried?3:1);
    const items=mine?[a,candidate(2,'本人B',1)]:[candidate(3,'公开C',2)];
    await success(r,{items:items.filter(x=>!q||x.name.includes(q)),next_cursor:''});
  });
  await p.route('**/api/v1/strategies/*',r=>{
    const id=Number(r.request().url().split('/').at(-1));
    return success(r,{strategy:{id,title:id===1?'本人A':'公开C'}});
  });
  await p.route('**/api/v1/strategies/*/versions',r=>success(r,{items:[1,2,3].map(id=>({id,version_no:'v'+id}))}));
  await p.goto('/portfolios/new');
  const name=p.getByLabel('组合名称');
  await name.fill('重试保护');
  const picker=p.locator('.box .ant-select').first().getByRole('combobox');
  const option=name=>p.locator('.ant-select-item-option:visible').filter({hasText:name});
  await picker.click();
  await option('本人A').click();
  await btn('资金分配').click();
  await p.getByLabel('资金权重百分比').fill('37');
  await btn('策略选择').click();
  await picker.fill('无匹配');
  await see('未找到匹配策略');
  await picker.fill('');
  await option('本人B').waitFor();
  assert.equal(await option('本人A').count(),0);
  await picker.fill('公开C');
  await see('候选未加载完整');
  assert.equal(await p.getByText('未找到匹配策略').count(),0);
  await btn('重试加载候选').click();
  await picker.click();
  await option('公开C').waitFor();
  assert.equal(await picker.inputValue(),'公开C');
  await picker.press('Enter');
  await p.locator('.member b').filter({hasText:'公开C'}).waitFor();
  assert.equal(await name.inputValue(),'重试保护');
  const members=p.locator('.member');
  assert.equal(await members.count(),2);
  assert.deepEqual(await members.locator('.ant-select').allTextContents(),['v1','v2']);
  await members.first().getByText('37%').waitFor();
});

check('AC09/10/12/13 blank, apply, edit, clear, whitespace and invalid',async({p,btn,see,calls,state})=>{
  await p.goto(edit);
  await p.locator('#title').fill('选股验收');
  const editor=formula(p), apply=btn('使用此公式'), ov=overview(p);
  await see('示例，尚未应用');
  await ov.first().filter({hasText:'请填写选股公式'}).waitFor();
  const others=(await ov.allTextContents()).slice(1);
  assert.equal(others.length,6);
  await btn('买入').click();
  await btn('策略回测').click();
  await see(/可手写、从公式库引用或使用示例/);
  await apply.click();
  await ov.first().filter({hasText:'MA(CLOSE,20)'}).waitFor();
  assert.equal(await p.getByText(/可手写、从公式库引用或使用示例/).count(),0);
  const valid='CLOSE > MA(CLOSE,30) AND VOL > MA(VOL,5)';
  await editor.fill(valid);
  await btn('买入').click();
  await btn('选股').click();
  assert.equal(await editor.innerText(),valid);
  assert.deepEqual((await ov.allTextContents()).slice(1),others);
  for(const whitespace of ['','   ']){
    await editor.fill(whitespace);
    await apply.waitFor();
    await ov.first().filter({hasText:'请填写选股公式'}).waitFor();
    await btn('策略回测').click();
    await see(/可手写、从公式库引用或使用示例/);
    assert.equal(await btn('运行回测').count(),0);
    await apply.click();
  }
  state.invalid=true;
  const invalid='CLOSE > MA(CLOSE,)';
  await editor.fill(invalid);
  await btn('保存版本').first().click();
  await see(/错误表达式/);
  assert.equal(await editor.innerText(),invalid);
  assert.ok(calls.some(x=>x.path==='/formulas/validate'&&x.body.formula===invalid));
  assert.equal(await btn('选股').getAttribute('aria-pressed'),'true');
  noSave(calls);
});

check('AC14 edit saved version pending and loaded, preserve manual input',async({p,btn,state,calls})=>{
  const body='CLOSE > 83';
  state.strategy={current_version_id:12};
  state.versions=[{id:12,strategy_id:7,formula_text:body,formula_profile:tdx}];
  let release,entered;
  const wait=new Promise(resolve=>release=resolve);
  const called=new Promise(resolve=>entered=resolve);
  await p.route('**/api/v1/strategies/7/versions',async r=>{entered();await wait;await r.fallback()});
  await p.goto('/strategies/7/edit');
  await called;
  const apply=btn('使用此公式');
  try{assert.equal(await apply.count(),0)}finally{release()}
  const editor=formula(p);
  await editor.filter({hasText:body}).waitFor();
  assert.equal(await apply.count(),0);
  await editor.fill('CLOSE > 62');
  assert.equal(await apply.count(),0);
  assert.equal(await editor.innerText(),'CLOSE > 62');
  noSave(calls);
});

check('AC14 from screener, retain expression and profile',async({p,btn,see,state,calls})=>{
  await p.goto(screen);
  await btn('开始选股').click();
  await see('样本0');
  const source=calls.find(x=>x.path==='/formulas/screen').body;
  await btn('用此公式新建策略').click();
  await p.waitForURL('**/strategies/new*');
  await formula(p).waitFor();
  assert.equal(await formula(p).innerText(),source.formula);
  assert.equal(await btn('使用此公式').count(),0);
  await p.locator('#title').fill('来源保留');
  await btn('保存版本').first().click();
  await p.waitForURL('**/7/edit*');
  assert.equal(state.versions[0].formula_text,source.formula);
  assert.equal(state.versions[0].formula_profile,source.formula_profile);
});

check('AC15 ranking-only seed, save explicit sample and original ranking',async({p,btn,state})=>{
  const ranking='VOL / MA(VOL,5)';
  await p.route('**/api/v1/formulas/library?*',r=>success(r,{items:[{id:1,name:'交易量排序',rule_type:'ranking_rule',formula_profile:tdx,expression:ranking}],total:1}));
  await p.goto('/formulas');
  await btn('用于新策略').click();
  await p.locator('#title').fill('保留排序');
  await btn('选股').click();
  await formula(p).locator('.cm-placeholder').filter({hasText:'请输入选股公式'}).waitFor();
  await overview(p).first().filter({hasText:'请填写选股公式'}).waitFor();
  await btn('使用此公式').click();
  await btn('保存版本').first().click();
  await p.waitForURL('**/7/edit*');
  assert.equal(state.versions[0].ranking_rule,ranking);
  assert.equal(state.versions[0].formula_text.replace(/\s+/g,''),'CLOSE>MA(CLOSE,20)ANDVOL>MA(VOL,5)');
  assert.equal(state.versions[0].formula_profile,tdx);
});
check('AC07 reject imported duplicate strategy in two versions',async({p,btn,see,count})=>{
  await p.route('**/api/v1/research/assets?*',r=>success(r,{items:[],next_cursor:''}));
  await p.route('**/api/v1/portfolios/20',r=>success(r,{portfolio:{owner_id:71,draft_version:1}}));
  await p.route('**/api/v1/portfolios/20/versions/1',r=>success(r,{
    portfolio_id:20,version:1,name:'重复方案',rebalance:'monthly',drawdown_units:100000,
    members:[1,2].map(version_id=>({strategy_id:1,version_id,weight_units:500000}))
  }));
  await p.route('**/api/v1/strategies/1',r=>success(r,{strategy:{id:1,title:'本人A'}}));
  await p.route('**/api/v1/strategies/1/versions',r=>success(r,{items:[1,2].map(id=>({id,version_no:'v'+id}))}));
  await p.goto('/portfolios/20/edit');
  await p.locator('.member').last().getByText('v2',{exact:true}).waitFor();
  await btn('保存版本').click();
  await see('请至少选择两个不同单策略，并为每项绑定版本');
  assert.equal(await p.getByLabel('组合名称').inputValue(),'重复方案');
  assert.deepEqual(await p.locator('.member .ant-select').allTextContents(),['v1','v2']);
  assert.equal(count('/versions'),0);
});

