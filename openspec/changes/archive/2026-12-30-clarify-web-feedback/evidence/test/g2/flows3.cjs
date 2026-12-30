// Run from the exported test1 root, with local Vite. All business endpoints are synthetic.
const { chromium } = require(process.cwd() + '/node_modules/playwright');
const assert = require('node:assert/strict');
const origin = process.env.TRAINING_URL;
assert.equal(origin, 'http://127.0.0.1:5317');
const test = require('node:test');
let browser;
test.before(async () => { browser = await chromium.launch(); });
test.after(async () => browser?.close());

async function sessionFixture(t, config = {}) {
  const { day = 1, closed = false, mode, width = 656, height = 665, pane = 'atr' } = config;
  const p = await browser.newPage({ viewport: { width, height }, hasTouch: true });
  p.setDefaultTimeout(6000);
  const errors = [], calls = [], writes = [], history = [];
  p.on('pageerror', e => errors.push(e.message));
  t.after(async () => {
    console.log(t.name, JSON.stringify({writes, history, checks:calls.filter(c=>c==='1').length, errors}));
    await p.close();
    assert.deepEqual(errors, []);
  });
  await p.addInitScript(which => {
    localStorage.setItem('quantlab-auth', JSON.stringify({
      version:0,state:{accessToken:'fixture',userId:1,isAuthenticated:true}
    }));
    localStorage.setItem('ql.training.panes.v2', JSON.stringify(['volume', which]));
  }, pane);
  const start = 149, idx = start + day - 1;
  const bars = Array.from({length:idx+1}, (_,i) => ({
    bar_index:i,open:10,close:10+Math.sin(i/3)*0.3,high:10.5,low:9.5,
    volume:i%2?3000:4000,partial:false,
  }));
  Object.assign(bars.at(-1), {close:closed ? 10.40 : 10,partial:!closed});
  const session = {
    session_id:'1', display_name:'随机盲练', blind_mode:true, current_cash:50000,
    current_asset:102000, initial_asset:100000, status:'RUNNING',
    current_stage:closed ? 2 : 1, bar_count:30, current_bar_index:idx, revealed_bars:bars,
    fee_config:{buy_commission_rate:0.0003,min_commission:5},
    position:{total_quantity:5300,frozen_quantity:100,available_quantity:5000,
      avg_cost_price:9.8,market_value:52000,today_buy_quantity:200},orders:[],trades:[],
  };
  let result;
  const finish = bankrupt => {
    session.status = bankrupt ? 7 : 'COMPLETED';
    result = { session_id:'1',symbol:'TEST',initial_asset:100000,final_asset:bankrupt ? 0 : 102000,
      profit_amount:bankrupt ? -100000 : 2000, return_rate:bankrupt ? -1 : 0.02, trade_count:1,
      bankrupt_after_completed:bankrupt };
  };
  const gate = Promise.withResolvers();
  t.after(gate.resolve);
  await p.route('**/*', async r => {
    const req = r.request(), url = new URL(req.url());
    if(url.origin !== origin) return r.abort();
    if(!url.pathname.startsWith('/api/')) return r.continue();
    if (!url.pathname.startsWith('/api/v1/trainings/')) return r.fulfill({json:{code:0,data:{items:[]}}});
    const action = url.pathname.split('/').pop();
    calls.push(action);
    if(req.method() !== 'GET') writes.push(action);
    const ok = data => r.fulfill({json:{code:0,data}});
    const readCount = calls.filter(c=>c==='1').length;
    const advanceCount = calls.filter(c=>c==='advance').length;
    if(action === 'bars') return ok({bars:[],has_more:false});
    if(action === 'chart-context') return ok({rows:[],version:'test'});
    if(action === 'orders'){
      if(mode==='unknown')return r.abort('timedout');
      const order = {...req.postDataJSON(),order_id:'56',status:mode==='reject'?'REJECTED':'PENDING'};
      if(mode==='reject')order.reject_reason='样例委托额度不足';
      session.orders.push(order);
      return ok({session,order});
    }
    if(action === 'cancel'){
      assert.match(url.pathname,/\/orders\/56\/cancel$/);
      session.orders[0].status='CANCELLED_ORDER';
      return ok({session,order:session.orders[0]});
    }
    if(action === '1' && readCount===1 && ['updated','unchanged','unknown'].includes(mode))
      return r.fulfill({status:503,json:{message:'测试核对失败'}});
    if(action === 'advance'){
      if(mode==='limit' || mode==='stage-gate')await gate.promise;
      if(advanceCount===1 && ['retry','unchanged'].includes(mode))return r.abort('timedout');
      if(mode==='bankrupt')finish(true);
      else if(session.current_stage===1){
        session.current_stage='CLOSE_STAGE';
        Object.assign(bars.at(-1),{partial:false,close:10.4});
      } else if(session.current_bar_index-start===29) finish(false);
      else {
        session.current_stage='OPEN_STAGE';
        session.current_bar_index++;
        bars.push({bar_index:session.current_bar_index,open:11.25,close:11.25,high:11.25,low:11.25,partial:true});
      }
      if(mode==='updated')return r.abort('timedout');
    }
    if(action==='complete')finish(false);
    return ok({items:[],session:result && action==='active-session'?null:session,account:{},batch_id:'1',
      training_start_bar_index:start,bars,orders:session.orders,trades:session.trades,result});
  });
  const btn = name => p.getByRole('button',{name}).first();
  const status=p.locator('.tw-foot [role=status]');
  const expectPhase=async (now,next,quote)=>{
    const text='当前 '+now+' · 下一步 '+next+' · 买入已计费用';
    await p.getByText(text,{exact:true}).waitFor();
    assert.equal(await status.innerText(),text);
    if(quote)await p.waitForFunction(price => document.querySelector('.tw-quote-values').innerText.includes(price),quote);
    history.push({now,next,quote:(await p.locator('.tw-quote-values').innerText()).split('\n')[0]});
  };
  if(mode==='layout')await p.route('**/TrainingKLineChart.tsx*', async route=>{
    const response=await route.fetch();
    const body=(await response.text())
      .replace('chartRef.current = chart;', 'chartRef.current = globalThis.mainChart = chart;')
      .replace('subChartRef.current = subChart;', 'subChartRef.current = globalThis.subChart = subChart;');
    await route.fulfill({response,body});
  });
  await p.goto(origin+'/trainings',{timeout:30000});
  await p.getByText('继续上次训练',{exact:true}).first().click();
  await status.waitFor();
  await p.locator('.tw-canvas canvas').first().waitFor();
  await p.mouse.move(1,1);
  await expectPhase('第 '+day+' 天'+(closed?'收盘':'开盘'),closed?'第 '+(day+1)+' 天开盘':'今日收盘',closed?'10.40':'10.00');
  return {p,btn,status,writes,history,calls,gate,session,expectPhase};
}

for(const withOrder of [false,true])test('09-10 '+(withOrder?'order':'observe')+' from close',async t=>{
  const {p,btn,writes,gate,expectPhase}=await sessionFixture(t,{closed:true,mode:'stage-gate'});
  await btn('自定义委托').click();
  await p.getByText(/当前 第 1 天收盘.*现价.*下一步 第 2 天开盘/).waitFor();
  await p.keyboard.press('Escape');
  await btn(withOrder?/半仓买入/:'观望至次日开盘').click();
  await p.getByText('正在同步训练状态…').waitFor();
  assert.ok(!(await p.locator('.tw-quote-values').innerText()).includes('11.25'));
  assert.match(await p.locator('.tw-quote-values').innerText(),/10\.40/);
  gate.resolve();
  await expectPhase('第 2 天开盘','今日收盘','11.25');
  assert.deepEqual(writes,withOrder?['orders','advance']:['advance']);
});

for(const mode of ['last','early','bankrupt'])test('11 '+mode+' goes to results',async t=>{
  const {p,btn,writes,expectPhase}=await sessionFixture(t,{day:mode==='last'?30:1,mode});
  if(mode==='early'){
    await btn('结束训练').click();
    await btn('结束并复盘').click();
  } else {
    await btn('观望至今日收盘').click();
    if(mode==='last'){
      await expectPhase('第 30 天收盘','本局结算','10.40');
      assert.equal(await p.getByText(/第 31 天/).count(),0);
      await btn('结束并结算').click();
    }
  }
  await p.getByText('本局训练结果',{exact:true}).waitFor();
  if(mode==='bankrupt')await p.getByText('本局结束后账户破产',{exact:true}).waitFor();
  assert.equal(await p.locator('.tw').count(),0);
  assert.equal(await p.getByText(/第 31 天/).count(),0);
  assert.deepEqual(writes,mode==='last'?['advance','advance']:mode==='early'?['complete']:['advance']);
});

test('13-14 limit, duplicate click and cancellation',async t=>{
  const {p,btn,gate,writes,status,session,expectPhase}=await sessionFixture(t,{mode:'limit'});
  await btn('自定义委托').click();
  await p.getByLabel('委托类型',{exact:true}).selectOption('LIMIT');
  await p.getByLabel('委托价',{exact:true}).fill('9');
  await p.getByLabel('手数',{exact:true}).fill('1');
  await btn(/^买入$/).evaluate(el=>{el.click();el.click()});
  await p.getByText('正在同步训练状态…').waitFor();
  assert.ok(await btn('自定义委托').isDisabled());
  assert.ok(await btn(/半仓买入/).isDisabled());
  assert.equal(session.orders.length,1);
  assert.equal(session.orders[0].order_type,'LIMIT');
  gate.resolve();
  await expectPhase('第 1 天收盘','第 2 天开盘','10.40');
  const before=await status.innerText();
  assert.deepEqual(writes,['orders','advance']);
  await btn(/委托与成交.*1 待成交/).click();
  await p.getByText('待成交',{exact:true}).waitFor();
  assert.equal(await p.getByText('已成交',{exact:true}).count(),0);
  await btn('撤单').click();
  await p.getByText('已撤单',{exact:true}).waitFor();
  await p.keyboard.press('Escape');
  assert.deepEqual(writes,['orders','advance','cancel']);
  assert.equal(await status.innerText(),before);
  assert.ok(await btn('观望至次日开盘').isEnabled());
});

test('14 rejected order stays in phase',async t=>{
  const {p,btn,status,writes}=await sessionFixture(t,{mode:'reject'});
  const before=await status.innerText();
  await btn(/半仓买入/).click();
  await p.getByText('样例委托额度不足',{exact:true}).waitFor();
  assert.deepEqual(writes,['orders']);
  assert.equal(await status.innerText(),before);
  assert.equal(await p.getByText('已成交',{exact:true}).count(),0);
  assert.ok(await btn('观望至今日收盘').isEnabled());
});

for(const mode of ['retry','updated','unchanged','unknown'])test('15-16 recovery '+mode,async t=>{
  const {p,btn,writes,status,calls,expectPhase}=await sessionFixture(t,{mode});
  await btn(/半仓买入/).click();
  const firstWrites=mode==='unknown'?['orders']:['orders','advance'];
  if(mode!=='retry'){
    await btn('刷新状态').waitFor();
    assert.equal(await status.innerText(),'状态未确认，请刷新后核对委托');
    assert.ok(await btn(/半仓买入/).isDisabled());
    assert.ok(await btn('自定义委托').isDisabled());
    assert.equal(await btn('继续推进').count(),0);
    assert.deepEqual(writes,firstWrites);
    await btn('刷新状态').click();
    await p.waitForFunction(()=>!document.querySelector('.tw-next').disabled);
  }
  if(mode==='retry') await btn('继续推进').waitFor();
  assert.deepEqual(writes,firstWrites);
  assert.equal(calls.filter(c=>c==='1').length,mode==='retry'?1:2);
  if(mode==='unknown'){
    await expectPhase('第 1 天开盘','今日收盘','10.00');
    assert.equal(await btn('继续推进').count(),0);
    return;
  }
  if(mode!=='updated'){
    await btn('继续推进').waitFor();
    assert.ok(await btn(/半仓买入/).isDisabled());
    assert.equal(await status.innerText(),'委托已提交，仅需推进阶段');
    await btn('继续推进').click();
  }
  await expectPhase('第 1 天收盘','第 2 天开盘','10.40');
  assert.deepEqual(writes,mode==='updated'?firstWrites:[...firstWrites,'advance']);
  assert.equal(await btn('继续推进').count(),0);
});

for(const [width,height] of [[656,665],[390,844],[1366,768]])for(const closed of [false,true]) {
  for(const pane of ['atr','macd'])test('12 '+width+' '+(closed?'close':'open')+' '+pane,async t=>{
    const {p,writes}=await sessionFixture(t,{mode:'layout',width,height,closed,pane});
    await p.evaluate(async()=>{
      await document.fonts.ready;
      for(let i=0;i<12;i++)await new Promise(requestAnimationFrame);
    });
    const m=await p.evaluate(()=>{
      const {mainChart:main,subChart:sub}=globalThis;
      const rect = el=>el.getBoundingClientRect();
      const canvas = rect(document.querySelector('.tw-canvas'));
      const root=document.querySelector('.tw');
      const headers=document.querySelectorAll('.tw-canvas .ql-pane');
      const chart=rect(main.panes()[0].getHTMLElement());
      const axes=main.timeScale().height();
      const panes=sub.panes().map((pane,i)=>{
        const row=rect(pane.getHTMLElement()), h=rect(headers[i]);
        const margins=pane.priceScale('right').options().scaleMargins;
        return {net:row.bottom-margins.bottom*row.height-Math.max(h.bottom,row.top+margins.top*row.height),bottom:row.bottom};
      });
      const controls=[...document.querySelectorAll('.tw-quick button,.tw-side .tw-pair button')];
      const info=[...document.querySelectorAll('.tw-foot [role=status],.tw-limits,.tw-header > b,.tw-header > .tw-tag,.tw-pnl,.tw-account>div:nth-child(3),.tw-account>div:nth-child(4)')];
      function visible(el){
        const r=rect(el);
        return r.left>=-1 && r.top>=-1 && r.right<=innerWidth+1 && r.bottom<=innerHeight+1 &&
          r.height>0 && r.width>0 && el.scrollWidth<=el.clientWidth+1 && el.scrollHeight<=el.clientHeight+1 &&
          el.contains(document.elementFromPoint(r.left+r.width/2,r.top+r.height/2));
      }
      return {
        controls:controls.length,info:info.length, hidden:[...controls,...info].filter(el=>!visible(el)).map(el=>el.className||el.innerText),
        limit:document.querySelector('.tw-limits').innerText,
        foot:rect(document.querySelector('.tw-foot')).bottom, body:root.scrollHeight-root.clientHeight,
        overflow:root.scrollWidth-root.clientWidth, canvas:canvas.height, y:canvas.top, bottom:canvas.bottom,
        main:chart.height, axis:axes, panes
      };
    });
    console.log(t.name,JSON.stringify(m));
    if(pane==='atr')await p.screenshot({path:__dirname+'/final-phase-'+width+'-'+(closed?'close':'open')+'.png'});
    assert.equal(m.controls,6);
    assert.equal(m.info,7);
    assert.deepEqual(m.hidden,[]);
    assert.match(m.limit,/200 股次日可卖.*冻结 100 股/);
    assert.equal(m.body,0);
    assert.equal(m.overflow,0);
    assert.ok(m.foot<=height+1 && m.canvas>=452 && m.y>=0 && m.bottom<=height+1);
    assert.ok(m.main>=190 && m.axis>0 && m.panes.length===2 && m.panes.every(s=>s.net>=80 && s.bottom<=height+1));
    assert.deepEqual(writes,[]);
  });
}
