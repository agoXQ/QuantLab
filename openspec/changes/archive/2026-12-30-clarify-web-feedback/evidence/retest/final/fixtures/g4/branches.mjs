import assert from "node:assert/strict";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";
const {check, tdx} = await import(pathToFileURL(resolve("scripts/research-fixture.browser.mjs")));
const base={id:41,user_id:71,version_id:12,strategy_id:7,status:"COMPLETED",progress:0.37,
  start_date:"2025-01-01", end_date:"2025-02-01", formula_profile:tdx};
const report={job_id:41,total_return:0,annual_return:0,max_drawdown:0,volatility:0,
  win_rate:0,sharpe_ratio:0,trade_count:1,equity_curve:[]};
const codes=[["CREATED","已创建"],["QUEUED","排队中"],["RUNNING","运行中"],["COMPLETED","已完成"],
  ["SUCCESS","已完成"],["FAILED","失败"],["CANCELLED","已取消"],["FUTURE","未知状态"],[null,"—"]];
const input=[
  ["entry:1","第 1 批建仓"], ["entry: 1","第 1 批建仓"], ["add:2","第 2 批加仓"], ["trim:1","第 1 批减仓"],
  ["entry","建仓"],["add","加仓"],["trim","减仓"],["exit","清仓"],["liquidate","强制清仓"],
  ["rebalance target=100","调仓（目标 100 股）"],["rotate_out","换股移出"],["trim:2 target=100","第 2 批减仓（目标 100 股）"],
  ["below_lot","不足一手"],["no_price","无报价"],["no_budget","无可用预算"],["budget_gap","超出预算"],
  ["已选：原因 1","已选：原因 1"],["my_pick","my_pick"],["memo: 1","memo: 1"],
  ["new_action:2 target=100","其他原因"],[null,"—"],["","—"],["entry:1 altered","entry:1 altered"],
];
const stateCodes=[["PENDING","待成交"],["FILLED","已成交"],["REJECTED","已拒绝"],
  ["CANCELED","已取消"],["CANCELLED","已取消"],["SUCCESS","未知状态"],[null,"—"]];
const direction=[["BUY","买入"],["SELL","卖出"],["SHADOW","未知方向"],[null,"—"]];
const orders=input.map(([reason],i)=>({id:i+1,stock_code:String(601001+i),side:direction[i%4][0],
  quantity:90,filled_qty:i===9?73:0,status:stateCodes[i===9?1:i%7][0],reason}));
const event={job_id:41,trade_date:"2025-01-02",submitted_orders:orders,
  matched_orders:[{...orders[1],stock_code:'609999',status:'FILLED'}],
  buy_signals:[{stock_code:'620001',action:'BUY',reason:'entry:1'}],
  sell_signals:[{stock_code:'620002',action:'SELL',reason:'trim:1'}],
  ranking_signals:[{stock_code:'620003',action:'PAUSE',reason:'no_price'},{stock_code:'620004'}],
  trades:direction.map(([side],i)=>({stock_code:String(630001+i),side,quantity:71+i,price:8})),
};
const ok=(r,data)=>r.fulfill({json:{code:0,data}});
async function setup({p,state}) {
  const errors=[], writes=[];
  p.on('pageerror',e=>errors.push(e.message));
  p.on('request',r=>{if(r.url().includes('/api/v1/backtests')&&r.method()!=='GET')writes.push(r.method())});
  await p.route('**/*',r=>new URL(r.request().url()).origin===process.env.QUANTLAB_BROWSER_URL?r.fallback():r.abort());
  state.strategy={current_version_id:12};
  state.versions=[{id:12,strategy_id:7,formula_text:'C>O',formula_profile:tdx}];
  const job={...base};state.jobs=[job];
  await p.route('**/api/v1/backtests/41',r=>ok(r,{job,config:{}}));
  await p.route('**/api/v1/backtests/41/report',r=>ok(r,{report,has_report:true}));
  await p.route('**/api/v1/backtests/41/orders*',r=>ok(r,{items:orders}));
  await p.route('**/api/v1/backtests/41/trades*',r=>ok(r,{items:[{id:1,order_id:10,stock_code:orders[9].stock_code,quantity:73,price:8,commission:2,trade_time:1715159400}]}));
  await p.route('**/api/v1/backtests/41/explanations*',r=>ok(r,{items:[event]}));
  return {job,done:()=>{assert.deepEqual(errors,[]);assert.deepEqual(writes,[])}};
}
async function raw(scope,title,value){
  const control=scope.locator('details').filter({hasText:value}).first();
  assert.equal(await control.locator('summary').innerText(),title);
  await control.locator('summary').press('Enter');
  await control.locator('code').waitFor();
  assert.equal(await control.locator('code').innerText(),value);
}
check("28-30 job details and permissions",async x=>{
  const {p}=x;const {job,done}=await setup(x);
  for(const [code,label] of codes){
    Object.assign(job,{status:code,error_code:code==='FAILED'?'FORMULA_RUNTIME_ERROR':'',diagnostic_id:'D123',retryable:true});
    await p.goto('/backtests/41');
    const tag=p.locator('.responsive-toolbar .ant-tag').first();
    assert.equal((await tag.innerText()).trim(),label);
    const canCancel=['RUNNING','QUEUED'].includes(code),canRetry=['FAILED','CANCELLED'].includes(code);
    assert.equal(await p.getByRole('button',{name:'取消任务'}).count(),Number(canCancel));
    assert.equal(await p.getByRole('button',{name:'重试任务'}).count(),Number(canRetry));
    const body=await p.locator('body').innerText();
    if(canCancel) assert.match(body,/37%/);
    if(code==='FAILED') {assert.match(body,/D123/);assert.match(body,/请修正公式后重新预检/)}
    if(code==='CANCELLED')assert.match(body,/回测已取消/);
    if(code==='SUCCESS')assert.doesNotMatch(body,/等待执行/);
    if(code==='FUTURE')await raw(tag,'未知状态',code);
    if(code==='FUTURE'||!code)assert.doesNotMatch(await tag.getAttribute('class'),/green|success|red/);
    console.log('job',code,label,'cancel',canCancel,'retry',canRetry,canCancel?'37%':'');
  }
  done();
});
check('28-30 history, workspace, strategy summary', async x=>{
  const {p,state,btn}=x;const {done}=await setup(x);
  state.jobs=codes.map(([status],i)=>({...base,id:41+i,status,name:'样本'+i}));
  await p.goto('/strategies/7/edit');
  await btn('历史回测').click();
  for(const [i,[code,label]] of codes.entries()){
    const row=p.locator('.wb-scroll tr').filter({hasText:'查看 #'+(41+i)}).first();
    assert.equal((await row.locator('td').nth(3).innerText()).trim(),label);
    if(code==='FUTURE')await raw(row,'未知状态',code);
  }
  console.log('history',codes.map(c=>c[1]));
  await p.route('**/api/v1/research/assets*',r=>ok(r,{items:codes.map(([status],i)=>({
    id:i+1,kind:'strategy',version_id:12,version:'1',name:'样本'+i,published:true,updated_at:1700000000,
    summary:{status,has_report:false}})),total:codes.length,next_cursor:''}));
  await p.goto('/strategies?tab=mine');
  for(const [i,[code,label]] of codes.entries()){
    const item=p.locator('article.entry').filter({hasText:'样本'+i}).first();
    const text=await item.innerText();
    assert.ok(text.includes(code==='COMPLETED'?'暂无报告':label),text);
  }
  console.log('strategy summary statuses and no-report fallback verified');
  state.jobs=state.jobs.slice(4,6);
  await p.goto('/workspace');
  for(const [id,label] of [[45,'已完成'],[46,'失败']]){
    const row=p.locator('.study-row[href="/backtests/'+id+'"]');
    const text=await row.innerText();assert.ok(text.includes(label),text);
    console.log('workspace',id,text.replaceAll('\n',' '));
  }
  done();
});
check('29-33 exact order fields, signals and fills in both views',async x=>{
  const {p,btn}=x;const {done}=await setup(x);
  const tab=(name)=>p.getByRole('tab',{name});
  await p.goto('/backtests/41');
  await tab(/交易记录.*1/).waitFor();
  const trade=p.locator('tr').filter({hasText:orders[9].stock_code}).first();
  assert.equal((await trade.locator('td').nth(2).innerText()).trim(),'73');
  assert.doesNotMatch(await trade.innerText(),/买入|卖出|已成交|调仓/);
  console.log('trade has 73 shares, no inferred side');
  await tab(/订单流水.*23/).click();
  const detail=p.locator('.ant-tabs-tabpane-active');
  const fullRow=detail.locator('tr').filter({hasText:orders[9].stock_code}).first();
  const columns=await fullRow.locator('td').allInnerTexts();
  assert.equal(columns[3],'90');assert.equal(columns[6],'73');assert.equal(columns[8],input[9][1]);
  console.log('quantity/filled/target',columns[3],columns[6],columns[8]);
  for(const [i,[code,label]] of stateCodes.entries()){
    const row=detail.locator('tr').filter({hasText:orders[i].stock_code}).first();
    const tags=(await row.locator('.ant-tag').allInnerTexts()).map(s=>s.trim());
    assert.deepEqual(tags,[direction[i%4][1],label]);
    if(i===2) await raw(row,'未知方向','SHADOW');
    if(i===5) await raw(row,'未知状态','SUCCESS');
    if(i===6) assert.equal(await row.locator('.ant-tag-green,.ant-tag-red').count(),0);
    console.log('order tag',orders[i].side,code,tags);
  }
  await tab(/解释日志.*1/).click();
  await p.locator('.ant-table-row-expand-icon:visible').first().click();
  const expanded=p.locator('.ant-table-expanded-row:visible').first();
  const verifyLog=async (scope,isEditor)=>{
    const text=(await scope.innerText()).replace(/\s+/g,' ');
    for(const term of ['620001 买入','620002 卖出','620003 未知方向','620004 —','630001 买入 71 股','630002 卖出 72 股','630003 未知方向','630004 — 74 股'])
      assert.ok(text.includes(term),term+' missing in '+text.slice(0,480));
    await raw(scope,'未知方向','PAUSE');
    if(!isEditor)assert.match(text,/609999 卖出 90 .*已成交/);
    for (const [i,[source,label]] of input.entries()){
      const row=scope.locator(isEditor?'td > div':'tr.ant-table-row').filter({hasText:orders[i].stock_code}).first();
      const shown=(await row.innerText()).replace(/\s+/g,' ').trim();
      const expected=stateCodes[i===9?1:i%7][1];
      assert.ok(shown.includes(direction[i%4][1]),shown);
      assert.ok(shown.includes(expected),shown);
      assert.ok(shown.endsWith(label),shown+' != '+label);
      if(label==='其他原因')await raw(row,label,source);
      if(!isEditor)console.log('reason',JSON.stringify(source),'->',label);
    }
    console.log(isEditor?'editor':'detail','BUY SELL missing and unknown directions, 4 signals, 4 fills, 23 order reasons verified');
  };
  await verifyLog(expanded,false);
  await p.goto('/strategies/7/edit');
  await btn('历史回测').click();
  await btn('查看 #41').click();
  await btn('成交').click();
  const editor=p.locator('.wb-results .wb-scroll').first();
  await editor.getByText(orders[9].stock_code).waitFor();
  assert.equal(await editor.getByText('73',{exact:true}).count(),1);
  assert.doesNotMatch(await editor.innerText(),/买入|卖出|调仓/);
  await btn('订单').click();
  await editor.getByText('调仓（目标 100 股）',{exact:true}).waitFor();
  for(const [i,[source,label]] of input.entries()){
    const row=editor.locator('tr').filter({hasText:orders[i].stock_code}).first();
    const cells=await row.locator('td').allInnerTexts();
    assert.deepEqual(cells.map(v=>v.trim()),[orders[i].stock_code,direction[i%4][1],'90',stateCodes[i===9?1:i%7][1],label]);
    if(i===5)await raw(row,'未知状态','SUCCESS');
    if(label==='其他原因')await raw(row,label,source);
  }
  await btn('决策日志').click();
  await editor.getByText('2025-01-02',{exact:true}).waitFor();
  await verifyLog(editor,true);
  done();
});
