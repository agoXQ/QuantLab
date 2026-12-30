import assert from 'node:assert/strict';
const { check, tdx } = await import(process.env.FE + '/scripts/research-fixture.browser.mjs');
const ok = (r, data, meta = {}) => r.fulfill({ json: { code: 0, data, meta } });
const fail = (r,status=503) => r.fulfill({status, json: {code:status,message:'临时不可用'}});
const item = (id,name) => ({id,name,expression:'C > O',rule_type:'stock_select',formula_profile:tdx});
const search = p => p.getByPlaceholder('搜索公式名称、表达式');
const empty = p => p.locator('.hub .ant-empty');
const pollUI = p => p.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
const back = p => p.locator('.hub .ant-alert button');
const alert = p => p.locator('.hub .ant-alert');
const exact = (p, text) => p.getByText(text,{exact:true}).first().waitFor();
const deniedEmpty = async p => assert.equal(await p.getByText(/无匹配|没有匹配的|暂无训练记录|还没有公式|暂无公开公式或可用示例|仅概览/).count(),0);

const rows = (formula,name) => formula ?
  {items:[item(1,name)],total:1} :
  {items:[{result_id:'1', session_id:'1', security_name:name,symbol:'600000',profit_amount:-9,return_rate:-0.01,start_trade_date:'2026-01-07'}]};
const setAuth = (p,logout) => p.evaluate(exit=>{
  const key='quantlab-auth';
  const storage=JSON.parse(localStorage.getItem(key));
  Object.assign(storage.state, exit?{userId:null,isAuthenticated:false,accessToken:null,refreshToken:null}:
    {userId:72,isAuthenticated:true,accessToken:'fixture-second',refreshToken:'fixture-second'});
  const newValue=JSON.stringify(storage);
  localStorage.setItem(key,newValue);
  window.dispatchEvent(new StorageEvent('storage',{key,newValue}));
},logout);


for(const missing of ['examples','functions']){
  check('20 26 | cloud remains visible while '+missing+' fails, retry isolates source',async({p,btn,see})=>{
    const reads={examples:0,functions:0,remote:0};
    let failNow=true;
    await p.route('**/api/v1/formulas/library*',r=>{
      const params=new URL(r.request().url()).searchParams;
      reads.remote++;
      return ok(r,params.get('scope')==='public'?rows(true,'有效远端'):{items:[],total:0});
    });
    await p.addInitScript(row=>localStorage.setItem('ql-formula-drafts-71',JSON.stringify([row])),item('temp-1','有效暂存'));
    for(const source of ['examples','functions']){
      await p.route('**/api/v1/formulas/'+source+'*',r=>{
        reads[source]++;
        if(missing===source && failNow)return fail(r);
        return ok(r,source==='functions'?{formula_profile:tdx,functions:[]}:
          {items:[{...item(8,''),title:'有效示例'}]});
      });
    }
    await p.goto('/formulas');
    await see('有效暂存');
    await btn('选股').click();
    await search(p).fill('有效');
    await exact(p,'1 个公式');
    await see('本机暂存');
    assert.match(await p.locator('article.entry').innerText(),/有效暂存/);
    await btn('公式广场').click();
    await back(p).waitFor();
    await see('有效远端');
    assert.equal(await p.getByText('有效暂存').count(),0);
    assert.match(await alert(p).innerText(),missing==='examples'?/平台示例/:/函数目录/);
    await deniedEmpty(p);
    const before={...reads};
    failNow=false;
    await back(p).click();
    await exact(p,'2 个公式');
    await see('有效远端');
    await see('有效示例');
    assert.deepEqual(reads,{...before,[missing]:before[missing]+1});
    assert.equal(await search(p).inputValue(),'有效');
    assert.equal(await btn('选股').getAttribute('aria-pressed'),'true');
    console.log('20 26',missing,before,'=>',reads);
  });
}

for(const formula of [true,false]){
  check('27 | open '+(formula?'formula editor':'training details')+' cleared at account switch',async({p,see})=>{
    const path=formula?'/formulas':'/trainings';
    const api=formula?'**/api/v1/formulas/library*':'**/api/v1/trainings/records?*';
    await p.route(api,r=>ok(r,rows(formula,r.request().headers().authorization==='Bearer fixture-second'?'乙可见':'甲明细'),{total:1}));
    await p.route('**/api/v1/trainings/sessions/1/replay',r=>ok(r,{result:rows(false,'甲明细').items[0],bars:[]}));
    await p.goto(path);
    await see('甲明细');
    if(formula) await p.locator('article.entry .anticon-edit').click();
    else await p.getByRole('button',{name:/^详\s*情$/}).click();
    await p.getByRole('dialog',{name:formula?'编辑公式':/甲明细.*训练详情/}).waitFor();
    await setAuth(p,false);
    await see('乙可见');
    await pollUI(p);
    assert.equal(await p.getByRole('dialog').count(),0);
    assert.equal(await p.getByText('甲明细').count(),0);
    assert.equal(await p.locator('input[value="甲明细"]').count(),0);
    await deniedEmpty(p);
    console.log('27',path,'乙 has 1 authorized row, no old dialog');
  });
}
