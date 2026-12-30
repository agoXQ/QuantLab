import assert from 'node:assert/strict';
import {resolve} from 'node:path';
import {pathToFileURL} from 'node:url';
const {check,tdx}=await import(pathToFileURL(resolve('scripts/research-fixture.browser.mjs')));
const rows=[
  ['MA(CLOSE,5) > MA(CLOSE,20)', 'FILTER','筛选',['MA','MA'],['CLOSE']],
  ['MA(CLOSE,5) > REF(CLOSE,1)', 'SIGNAL','信号',['MA','REF'],['CLOSE']],
  ['CLOSE > OPEN', 'SORT','排序',[],['CLOSE','OPEN']],
  ['WEEK(CLOSE)','VALUE','数值',['WEEK'],['CLOSE']],
  ['CLOSE','X_UNCLASSIFIED','未知类别',[],['CLOSE']],
  ['MA(CLOSE,)','VALUE','缺少周期',['MA'],['CLOSE']],
];
for(const library of [true,false])check(library?'34–36 library':'34–36 rule', async({p})=>{
  const errors=[];p.on('pageerror',e=>errors.push(e.message));
  let result;const requests=[];
  await p.route('**/*',r=>new URL(r.request().url()).origin===process.env.QUANTLAB_BROWSER_URL?r.fallback():r.abort());
  await p.route('**/api/v1/formulas/explain',r=>{
    requests.push(r.request().postDataJSON());
    return r.fulfill({json: {code:0,data:result}});
  });
  await p.goto(library?'/formulas':'/strategies/new');
  if(library)await p.getByRole('button',{name:/新建公式$/}).click();
  const container=library?p.getByRole('dialog',{name:'新建公式'}):p.locator('#rule-formula_text');
  const card=container.locator('.ant-card'), input=container.locator('.cm-content');
  for(const [formula,plan_type,label,names,variables] of rows){
    const valid = formula!=='MA(CLOSE,)';
    result={formula_profile:tdx,summary:'原始英文分类+误导调用计数', functions:names.map(name=>({name})),
      valid,plan_type,variables,...(!valid?{error:'缺少周期'}:{}),
      ...(formula==='WEEK(CLOSE)'?{timeframes:[{function:'WEEK',timeframe:'W',expression:'CLOSE'}]}:{})};
    await input.fill(formula);
    await card.waitFor({state:'hidden'});
    await container.getByRole('button',{name:library?'解释公式':'解释规则'}).click();
    const text=await card.innerText();
    assert.deepEqual(requests.at(-1),{formula,formula_profile:tdx});
    assert.equal(await input.innerText(),formula);
    assert.doesNotMatch(text,/调用|原始英文|FILTER|SIGNAL|SORT|VALUE/);
    if(!valid){assert.equal(text,'缺少周期');console.log(formula,text);continue}
    const unique=[...new Set(names)];
    assert.ok(text.includes('使用 '+unique.length+' 种函数'+(unique.length?'（'+unique.join('、')+'）':'')),text);
    assert.ok(text.includes(label));
    for(const v of variables)assert.ok(text.includes(v));
    if(names.length===2&&unique.length===1)assert.equal(text.match(/MA/g).length,1);
    if(formula==='WEEK(CLOSE)')assert.ok(text.includes('WEEK · W'));
    if(label==='未知类别'){
      await card.locator('summary').press('Enter');
      assert.equal(await card.locator('code').innerText(),plan_type);
    }
    console.log(formula,plan_type,'=>',text.replaceAll('\n',' '));
  }
  assert.equal(requests.length,rows.length);
  assert.deepEqual(errors,[]);
});
