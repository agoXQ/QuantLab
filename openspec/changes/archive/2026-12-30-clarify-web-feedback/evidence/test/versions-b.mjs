import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
const { check,tdx }=await import(pathToFileURL(process.cwd()+'/scripts/research-fixture.browser.mjs'));
const ok=(r,data)=>r.fulfill({json:{code:0,data}});
const entry=(id,version_no)=>({id,strategy_id:7,version_no,formula_text:'C>O',formula_profile:tdx});
const activeOptions='.ant-select-dropdown:visible:not(.ant-slide-up) .ant-select-item-option';
check('37+39 details, both histories, current filter and picker',async({p,state,see})=>{
  state.strategy={title:'vLab 原名 v1'};
  const args=[[1,'v1'],['v1','v1'],['V1','v1'],['vv1','v1'],['v12','v12'],['','版本 #42'],['value-A','value-A']];
  let history;
  await p.route('**/api/v1/trainings/records?*',r=>ok(r,{items:history}));
  for(const [raw,expected] of args){
    state.versions=[entry(42,raw)];
    state.jobs=[{id:901,version_id:42,status:'SUCCESS',strategy_id:7},{id:902,status:'FAILED',strategy_id:7}];
    history=[{result_id:801,source_version_id:42,security_name:'测试甲'},{result_id:802,security_name:'测试乙'}];
    await p.goto('/strategies/7');
    await p.getByRole('heading',{name:'vLab 原名 v1',exact:true}).waitFor();
    const ver=p.locator('tr').filter({has:p.getByRole('button',{name:'筛选',exact:true})});
    await ver.waitFor();
    assert.equal(await ver.locator('td').first().innerText(),expected);
    for(const [key,expect] of [[901,expected],[902,'—'],[801,expected],[802,'—']]){
      const hist=p.locator('tr[data-row-key="'+key+'"] td').nth(1);
      await hist.getByText(expect,{exact:true}).waitFor();
      assert.equal(await hist.innerText(),expect);
    }
    await ver.getByRole('button',{name:'筛选',exact:true}).click();
    await see('当前仅统计 '+expected);
    await p.locator('.ant-card').filter({hasText:'策略表现中心'}).locator('.ant-select').first().click();
    await p.locator(activeOptions).getByText(expected,{exact:true}).waitFor();
    assert.equal(await p.locator(activeOptions).count(),1);
    console.log(JSON.stringify(raw),'→',expected,'both histories; missing IDs → —; filter and option PASS');
  }
});
check('38 latest shortcut and chosen portfolio member ID',async({p,state,btn})=>{
  state.versions=[entry(24,'V2'),entry(12,'v1')];
  await p.goto('/strategies/7');
  await p.getByRole('button',{name:/用此策略回测$/}).click();
  await p.waitForURL('**/strategies/7/backtest?version_id=24');
  await p.locator('.ant-select').getByText('v2',{exact:true}).waitFor();
  let body;
  await p.route('**/api/v1/research/assets?*',r=>ok(r,{items:[
    {kind:'strategy',id:7,name:'vLab',version:'V2',version_id:24},
    {kind:'strategy',id:8,name:'策略乙',version:'v4',version_id:33}],next_cursor:''}));
  await p.route('**/api/v1/strategies/8',r=>ok(r,{strategy:{id:8,title:'策略乙'}}));
  await p.route('**/api/v1/strategies/8/versions',r=>ok(r,{items:[{id:33,strategy_id:8,version_no:'v4'}]}));
  await p.route('**/api/v1/portfolios/versions',r=>{body=r.request().postDataJSON();return ok(r,{portfolio_id:10,version:1})});
  await p.route('**/api/v1/portfolios/10',r=>ok(r,{portfolio:{id:10,owner_id:71,name:'组合',items:[]}}));
  await p.goto('/portfolios/new');
  await p.getByLabel('组合名称').fill('组合');
  for(const [i,name] of ['vLab · v2','策略乙 · v4'].entries()){
    await p.locator('.box .ant-select').first().click();
    await p.locator(activeOptions).getByText(name,{exact:true}).click();
    await p.locator('.member').nth(i).getByText(i?'v4':'v2',{exact:true}).waitFor();
    await p.locator('.ant-select-dropdown:visible').waitFor({state:'hidden'});
  }
  const version=p.locator('.member .ant-select').first();
  await version.click();
  await p.locator(activeOptions).getByText('v1',{exact:true}).click();
  await version.getByText('v1',{exact:true}).waitFor();
  await btn('等权分配').click();
  await btn('保存版本').click();
  await p.waitForURL('**/portfolios/10');
  assert.deepEqual(body.members.map(m=>[m.strategy_id,m.version_id,m.weight_units]),[[7,12,500000],[8,33,500000]]);
  console.log('shortcut v2 #24, manual v1 #12 and saved order',JSON.stringify(body.members));
});
