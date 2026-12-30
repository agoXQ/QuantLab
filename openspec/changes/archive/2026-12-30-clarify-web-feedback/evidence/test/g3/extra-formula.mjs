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
async function watchEmpty(p) {
  await p.evaluate(()=>{
    window.unexpected = [];
    window.observer = new MutationObserver(() => {
      const text = document.querySelector('.hub .ant-empty')?.innerText;
      if (text) window.unexpected.push(text);
    });
    window.observer.observe(document.body,{childList:true,characterData:true,subtree:true});
  });
}

async function confirmDelete(p) {
  await p.getByRole('button', {name:'删除公式'}).click();
  await p.locator('.ant-popconfirm .ant-btn-primary').click();
}

check('17 18 | genuine empty, whitespace, single deletion, opening create exactly once',async({p,btn})=>{
  let deletes=0, posts=0;
  await p.route('**/api/v1/formulas/library*', r=>{
    if (r.request().method()==='POST') posts++;
    const scope = new URL(r.request().url()).searchParams.get('scope');
    const rows = scope==='mine'&&!deletes ? [item(1,'只此一条')]:[];
    return ok(r,{items:rows,total:rows.length});
  });
  await p.route('**/api/v1/formulas/library/1',r=>{
    assert.equal(r.request().method(),'DELETE');
    deletes++;
    return r.fulfill({status:204});
  });
  await p.goto('/formulas');
  await exact(p,'1 个公式');
  await search(p).fill('   ');
  await confirmDelete(p);
  await exact(p,'还没有公式');
  await exact(p,'0 个公式');
  assert.equal(await btn('清空筛选').count(),0);
  assert.equal(deletes,1);
  await p.getByRole('button',{name:/新建公式$/}).click();
  await p.getByRole('dialog',{name:'新建公式'}).waitFor();
  assert.equal(await p.getByRole('dialog').count(),1);
  assert.equal(posts,0);
  await p.keyboard.press('Escape');
  await p.getByRole('dialog').waitFor({state:'hidden'});
  await btn('公式广场').click();
  await exact(p,'暂无公开公式或可用示例');
  assert.equal(await btn('清空筛选').count(),0);
  assert.equal(await p.getByText('还没有公式').count(),0);
  console.log('17/18', {deletes,posts, empty:await empty(p).innerText()});
});

for (const [scope,title] of [['mine','我的公式'],['public','公式广场']]) {
  check('19 | '+title+' keyword, category and combined filters from page two',async({p,btn})=>{
    const calls=[];
    await p.route('**/api/v1/formulas/library*',r=>{
      const args=Object.fromEntries(new URL(r.request().url()).searchParams);
      calls.push(args);
      const rows=Array.from({length:6},(_,i)=>item(1+i,args.scope+'样本'+(i+1))).filter(f=>
        (!args.rule_type || f.rule_type===args.rule_type)&&f.name.includes(args.q||''));
      return ok(r,{total:rows.length,items:rows.slice(+args.offset,+args.offset+5)});
    });
    await p.goto('/formulas');
    await exact(p,'6 个公式');
    if(scope==='public') await btn(title).click();
    for (const [keyword,category] of [['查无','全部'],['','买入'],['查无','买入']]) {
      await exact(p,'6 个公式');
      await btn('下一页').first().click();
      await p.getByText(scope+'样本6').waitFor();
      if (category!=='全部') await btn(category).click();
      if (keyword) await search(p).fill(keyword);
      await exact(p,'没有匹配的公式');
      assert.equal(await search(p).inputValue(),keyword);
      assert.equal(await btn(category).getAttribute('aria-pressed'),'true');
      assert.equal(await btn(title).getAttribute('aria-selected'),'true');
      await exact(p,'0 个公式');
      const matching = calls.find(c=>c.scope===scope&&c.q===keyword&&(+c.offset===0)
        &&(c.rule_type||'')===(category==='全部'?'':'buy_rule'));
      assert.ok(matching);
      await btn('清空筛选').click();
      await exact(p,'6 个公式');
      await p.getByText(scope+'样本1').waitFor();
      assert.equal(await btn(title).getAttribute('aria-selected'),'true');
      assert.equal(await search(p).inputValue(),'');
      assert.equal(await btn('全部').getAttribute('aria-pressed'),'true');
      assert.ok(await btn('上一页').first().isDisabled());
      assert.equal(await p.locator('article.entry').count(),5);
      assert.equal(await btn('清空筛选').count(),0);
      console.log('19',matching,'=>',scope,'1/2, 6 total');
    }
  });
}

check('20 21 26 | remove only row on filtered third page, withhold corrected page and observe no empty flash',async({p,btn})=>{
  let deleted=0, calls=[];
  const gate=Promise.withResolvers(), pending=Promise.withResolvers();
  await p.route('**/api/v1/formulas/library*',async r=>{
    const args=Object.fromEntries(new URL(r.request().url()).searchParams);
    calls.push(args);
    const rows=Array.from({length:11-deleted},(_,i)=>item(1+i,'回切第'+(i+1)+'行'));
    if (deleted && +args.offset===5) {
      pending.resolve();
      await gate.promise;
    }
    return ok(r,{total:rows.length,items:rows.slice(+args.offset,+args.offset+5)});
  });
  await p.route('**/api/v1/formulas/library/11',r=>{
    assert.equal(r.request().method(),'DELETE');
    deleted++;
    return r.fulfill({status:204});
  });
  await p.goto('/formulas');
  await btn('选股').click();
  await search(p).fill('回切');
  await exact(p,'11 个公式');
  await btn('下一页').first().click();
  await p.getByText('回切第6行').waitFor();
  await btn('下一页').first().click();
  await p.getByText('回切第11行').waitFor();
  await watchEmpty(p);
  await confirmDelete(p);
  await Promise.race([pending.promise,new Promise((_, reject)=>setTimeout(()=>reject(Error('no corrected page')),4500))]);
  await pollUI(p);
  assert.equal(await empty(p).count(),0);
  gate.resolve();
  await exact(p,'10 个公式');
  await p.getByText('回切第6行').waitFor();
  assert.equal(await btn('选股').getAttribute('aria-pressed'),'true');
  assert.equal(await search(p).inputValue(),'回切');
  assert.equal(deleted,1);
  assert.equal(await p.locator('.pager span').first().innerText(),'2 / 2');
  assert.deepEqual(calls.slice(-2).map(c=>[c.offset,c.rule_type,c.q]),[['10','stock_select','回切'],['5','stock_select','回切']]);
  assert.deepEqual(await p.evaluate(()=>window.unexpected),[]);
  console.log('21',{deleted,tail:calls.slice(-2),page:'2/2',emptyFlashes:0});
});

check('20 25 26 | public outage keeps matching examples, retry only that source, canceled response never wins',async({p,btn,see})=>{
  const calls=[];
  let broken=true, samples=0, functions=0;
  const gate=Promise.withResolvers(), stopped=Promise.withResolvers();
  await p.route('**/api/v1/formulas/examples',r=>{
    samples++;
    return ok(r,{items:[{...item(5,''),title:'科技示例'}]});
  });
  await p.route('**/api/v1/formulas/functions*',r=>{
    functions++;
    return ok(r,{formula_profile:tdx,functions:[]});
  });
  await p.route('**/api/v1/formulas/library*',async r=>{
    const args=Object.fromEntries(new URL(r.request().url()).searchParams);
    calls.push(args);
    if(args.scope==='mine'||args.q==='不存在') return ok(r,{items:[],total:0});
    if (args.q==='慢') {
      await gate.promise;
      await ok(r,{items:[],total:0}).catch(()=>{});
      stopped.resolve();
      return;
    }
    if (args.q==='科技' && broken) return fail(r);
    return ok(r,{total:1,items:[item(6,'科技广场')]});
  });
  await p.goto('/formulas');
  await btn('公式广场').click();
  await btn('选股').click();
  await search(p).fill('科技');
  await back(p).waitFor();
  assert.match(await alert(p).innerText(),/公开公式加载失败/);
  await see('科技示例');
  await deniedEmpty(p);
  const before=[samples,functions,calls.length];
  broken=false;
  await back(p).click();
  await exact(p,'2 个公式');
  await see('科技广场');
  assert.deepEqual([samples,functions,calls.length-1],before);
  assert.deepEqual(calls.at(-1),calls.at(-2));
  assert.equal(await search(p).inputValue(),'科技');
  await search(p).fill('不存在');
  await exact(p,'没有匹配的公式');
  const slow = p.waitForRequest(r=>new URL(r.url()).searchParams.get('q')==='慢');
  await search(p).fill('慢'); await slow;
  await see('加载中');
  await deniedEmpty(p);
  await search(p).fill('广场');
  await exact(p,'1 个公式');
  await see('科技广场');
  gate.resolve();
  await stopped.promise;
  await pollUI(p);
  await exact(p,'1 个公式');
  await deniedEmpty(p);
  assert.equal(await p.locator('article.entry').count(),1);
  assert.match(await p.locator('article.entry').innerText(),/科技广场/);
  console.log('20 25 26',{samples,functions,urls:calls.slice(-5),stable:await p.locator('article.entry h3').innerText()});
});
