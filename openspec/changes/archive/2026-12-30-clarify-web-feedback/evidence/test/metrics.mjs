import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
const { check, tdx } = await import(pathToFileURL(process.cwd()+'/scripts/research-fixture.browser.mjs'));
const ok=(r,data)=>r.fulfill({json:{code:0,data}});
const grey='rgb(139, 148, 158)';
const color=loc=>loc.evaluate(e=>getComputedStyle(e).color);
const wait=async(loc,s)=>{await loc.getByText(s,{exact:true}).first().waitFor();};
check('01–03 / 07–08 independent ranking data', async ({p})=>{
  const ids=[1,2,3,4,6], names=['收益','夏普','胜率','回撤','综合'], seen=[];
  const values=[0.146,0,undefined,null,'0.14'], expected=['14.60%','0.00%','0.00%','—','—'];
  await p.route('**/api/v1/rankings?*',r=>{
    const pars=new URL(r.request().url()).searchParams;
    const type=+pars.get('type'),period=+pars.get('period');
    seen.push([type,period]);
    return ok(r,{items:values.map((v,i)=>({rank:i+1,strategy_id:100+i,strategy_name:'样本'+type+'-'+i,
      score:85.4-i,total_return:i?-0.05:0.092,max_drawdown:period===1?.04:v}))});
  });
  await p.route('**/api/v1/rankings/trainings?*',r=>ok(r,{items:[...values,0].map((v,i)=>({
    rank:i+1,user_id:i+1,username:'训练'+i,training_count:i===5?0:2,max_drawdown:v,
    total_profit:36,avg_return_rate:.012,best_single_profit:i===0?-5:v
  }))}));
  await p.goto('/rankings');
  const rows=p.locator('tbody tr.ant-table-row');
  const cell=(i,j)=>rows.nth(i).locator('td').nth(j);
  for (const [i,n] of names.entries()) {
    await p.locator('.ant-segmented').getByText(n,{exact:true}).click();
    await wait(rows.first(),'样本'+ids[i]+'-0');
    const title=await p.locator('thead th').nth(3).innerText();
    assert.equal(title,(n==='回撤'?'回撤控制':n)+'评分');
    assert.equal(await cell(0,3).innerText(),'85.4');
    assert.equal(await cell(0,4).innerText(),'+9.20%');
    assert.equal(await color(cell(0,4).getByText('+9.20%')),'rgb(22, 199, 132)');
    const actual=await rows.evaluateAll(rs=>rs.map(r=>[r.cells[0].innerText,r.cells[6].innerText]));
    assert.deepEqual(actual,expected.map((x,j)=>[String(j+1),x]));
    for(const j of [0,1,2]) assert.equal(await color(cell(j,6).locator('span').first()),grey);
    console.log(title,seen.at(-1),'rank/drawdown',JSON.stringify(actual));
  }
  assert.deepEqual(seen,ids.map(x=>[x,6]));
  await p.getByText('日榜',{exact:true}).click();
  await wait(rows.first(),'4.00%');
  assert.deepEqual(seen.at(-1),[6,1]);
  await p.locator('thead').getByText('累计收益',{exact:true}).click();
  assert.equal(await cell(0,0).innerText(),'2');
  await p.getByText('训练排行',{exact:true}).click();
  await wait(rows.first(),'训练0');
  const actual=await rows.evaluateAll(rs=>rs.map(r=>[3,4,6,7].map(i=>r.cells[i].innerText)));
  assert.deepEqual(actual,[...expected,'0.00%'].map((d,i)=>['+36.00','+1.20%',d,['-5.00','0.00','0.00','—','—','—'][i]]));
  for (const j of [0,1,2,5]) assert.equal(await color(cell(j,6).locator('span').first()),grey);
  for (const j of [1,2]) assert.equal(await color(cell(j,7).locator('span').first()),grey);
  console.log('training amount,rate,drawdown,best',JSON.stringify(actual));
});
check('04–06 personal money, rate, dates, missing account', async ({p})=>{
  let records=[];
  await p.route('**/api/v1/trainings/overview?*',r=>ok(r,{summary:{
    best_record:records[0],worst_record:records[1],sample_count:records.length}}));
  const cards=p.locator('.training-highlights');
  for (const [nums,labels] of [[[-5,-20],['-5.00','-20.00']],[[8,3],['+8.00','+3.00']],[[0,-.004],['0.00','0.00']],[[],['—','—']]]) {
    records=nums.map((n,i)=>({security_name:['品种甲','品种乙'][i],profit_amount:n,return_rate:n/1000,
      start_trade_date:'2026-12-0'+(i+1),end_trade_date:'2026-12-1'+(i+1)}));
    if(!records.length)await p.addInitScript(()=>{const key='quantlab-auth';const data=JSON.parse(localStorage.getItem(key)||'{"state":{}}');data.state.userId=72;localStorage.setItem(key,JSON.stringify(data))});
    if(!records.length)await p.route('**/api/v1/users/me',r=>ok(r,{user:{id:72,username:'empty'}}));
    const response=p.waitForResponse('**/api/v1/trainings/overview?*');
    await p.goto('/trainings'); await response;
    if(records.length)await wait(cards,'品种甲');
    else await cards.getByText('—',{exact:true}).first().waitFor();
    for(const [i,l] of labels.entries()){
      const dd=cards.locator('dd').nth(i);
      if(!records.length){assert.equal(await dd.innerText(),l);continue;}
      const v=records[i];await wait(dd,v.security_name);await wait(dd,v.start_trade_date);await wait(dd,v.end_trade_date);
      const cash=dd.getByText(l,{exact:true});
      const tone=l==='0.00'?grey:l.startsWith('+')?'rgb(22, 199, 132)':'rgb(234, 57, 67)';
      assert.equal(await color(cash),tone);
      const pct=Number((nums[i]/10).toFixed(2));await wait(dd,(pct>0?'+':'')+pct.toFixed(2)+'%');
    }
    console.log('highlights',JSON.stringify(await cards.locator('dd').allInnerTexts()));
  }
});
