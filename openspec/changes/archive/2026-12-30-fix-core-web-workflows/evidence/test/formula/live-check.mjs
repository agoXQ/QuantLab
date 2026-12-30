import {createRequire} from 'node:module';
import {spawn} from 'node:child_process';
import {createInterface} from 'node:readline';
import assert from 'node:assert/strict';

const {chromium} = createRequire(process.cwd()+'/package.json')('playwright');
const fixture = spawn('go',['run',process.env.FIXTURE],{cwd:process.env.BE,stdio:['pipe','pipe','inherit']});
const pending = [];
createInterface({input:fixture.stdout}).on('line',line=>pending.shift()(JSON.parse(line)));
function invoke(Method,URL,Body=''){
  return new Promise(resolve=>{
    pending.push(resolve);
    fixture.stdin.write(JSON.stringify({Method,URL,Body})+'\n');
  });
}

const browser=await chromium.launch();
try {
  const page=await browser.newPage({baseURL:process.env.QUANTLAB_BROWSER_URL,viewport:{width:1440,height:970}});
  page.setDefaultTimeout(9000);
  await page.addInitScript(()=>localStorage.setItem('quantlab-auth',JSON.stringify({
    state:{accessToken:'synthetic',refreshToken:'synthetic',userId:71,isAuthenticated:true},version:0
  })));
  const valid='CLOSE > MA(CLOSE,20)', invalid='CLOSE > MA(CLOSE,)', down='CLOSE < MA(CLOSE,20)';
  const runs=[],saves=[],writes=[];
  let gate;
  await page.route('**/api/v1/**',async route=>{
    const req=route.request();
    const {pathname,search}=new URL(req.url());
    const body=req.postDataJSON();
    if(pathname.startsWith('/api/v1/formulas/')) {
      if(pathname.endsWith('/screen')) {
        runs.push(body);
        if(gate) await gate.promise;
      }
      const resp=await invoke(req.method(),pathname+search,req.postData()||'');
      if(pathname.endsWith('/screen')) console.log('screen',body.formula,body.as_of_date,body.limit,body.universe_filter?.stock_codes||'all',resp.status,resp.json.items?.map(row=>row.stock_code)??resp.json.error);
      if(pathname.endsWith('/library')&&req.method()==='POST'){
        console.log('save',resp.status,body.expression);
        saves.push([body.expression,resp.status]);
      }
      return route.fulfill(resp);
    }
    if(req.method()!=='GET') writes.push(pathname);
    let data={items:[]};
    if(pathname.endsWith('/markets/calendar')) data.items=['2025-01-23','2025-01-24'].map(trade_date=>({trade_date,is_open:true}));
    if(pathname.endsWith('/strategies/7')) data={strategy:{id:7,title:'模拟策略',author_id:71}};
    if(pathname.endsWith('/strategies/versions/12'))data={version:{id:12,strategy_id:7,formula_text:valid,formula_profile:'tdx_daily_v1'}};
    if(pathname.endsWith('/strategies/versions/13'))data={version:{id:13,strategy_id:7,formula_text:down,formula_profile:'tdx_daily_v1'}};
    return route.fulfill({json:{code:0,data}});
  });
  const editor=page.locator('.cm-content').first(), run=page.getByLabel('开始选股',{exact:true});
  const add=page.getByText(/全部加入自选/), failure=page.locator('.ant-alert').filter({hasText:'选股失败'});
  const rows=page.locator('.screening-results tr[data-row-key]');
  const row=code=>page.getByText('合成'+code,{exact:true});
  const text=()=>page.locator('body').innerText();
  const check=async()=>{
    await rows.first().locator('input[type=checkbox]').check();
    await page.getByText('加入所选 1 只').waitFor();
  };
  async function execute(code){
    await run.click();
    await page.getByText('执行完成',{exact:true}).waitFor();
    await row(code).waitFor();
    assert.equal(await rows.count(),1);
    assert.ok(await add.isEnabled());
  }
  async function readonly(why,formula,date='2025-01-24'){
    await page.getByText('上次结果 · 只读',{exact:true}).waitFor();
    assert.ok(await add.isDisabled());
    assert.equal(await page.getByText(/加入所选|用此公式新建策略/).count(),0);
    assert.equal(await rows.locator('input[type=checkbox]').count(),0);
    assert.match(await text(),new RegExp('上次结果 · 只读.*'+date+'.*返回 1 只'));
    const details=page.locator('details').filter({hasText:'执行详情'});
    assert.equal(await details.locator('pre').textContent(),formula);
    console.log(why,'read-only; original date, count, formula verified; no selection, add or convert');
  }
  async function save(name){
    const before=runs.length;
    await page.getByRole('button',{name:'保存公式'}).click();
    await page.getByPlaceholder('例如：价量趋势').fill(name);
    await page.getByRole('dialog').getByRole('button',{name:/^保\s*存$/}).click();
    await page.getByRole('dialog').waitFor({state:'hidden'});
    assert.equal(runs.length,before);
    assert.ok((await text()).includes('选股公式已保存'));
  }
  await page.goto('/formulas/screener?stocks=600001,600002');
  await editor.fill(valid);
  await execute('600001');
  await check();
  await editor.fill(invalid);
  await readonly('20 formula',valid);
  await run.click();
  await failure.waitFor();
  assert.match(await failure.innerText(),/MA 缺少第二个参数.*MA\(CLOSE,20\).*第 1 行第 18 列/);
  assert.equal(await editor.innerText(),invalid);
  await readonly('16,21 failed rerun',valid);
  await save('未改原文');
  assert.match(await failure.innerText(),/缺少第二个参数/);
  assert.match(await run.innerText(),/重试/);
  console.log('19 unchanged save: failure and retry preserved, runs',runs.length);
  await editor.fill(down);
  await page.getByText('公式已修改，尚未重新选股',{exact:true}).waitFor();
  assert.equal(await failure.count(),0);
  await save('已修正');
  assert.ok((await text()).includes('公式已修改，尚未重新选股'));
  await readonly('18 corrected and saved',valid);
  assert.equal(runs.length,2);
  assert.deepEqual(saves.map(entry=>entry[0]),[invalid,down]);
  const stored=await invoke('GET','/api/v1/formulas/library?scope=mine&limit=20');
  assert.deepEqual(stored.json.items.map(item=>item.expression).sort(),[invalid,down].sort());
  console.log('18,19 memory library re-read: both expressions confirmed, no extra screen request');
  await execute('600002');
  assert.equal(await row('600001').count(),0);
  assert.equal(await failure.count(),0);
  await check();
  const date=page.getByLabel('选股交易日',{exact:true});
  await date.click();
  await page.locator('td[title="2025-01-23"]').first().click();
  await readonly('20 date',down);
  await execute('600002');
  assert.equal(runs.at(-1).as_of_date,'2025-01-23');
  await check();
  await page.getByLabel('股票代码列表').fill('600002');
  await readonly('20 pool',down,'2025-01-23');
  await execute('600002');
  assert.deepEqual(runs.at(-1).universe_filter.stock_codes,['600002']);
  await check();
  const limit=page.getByRole('spinbutton').first();
  await limit.fill('10');
  await limit.blur();
  await readonly('20 limit',down,'2025-01-23');
  await execute('600002');
  assert.equal(runs.at(-1).limit,10);
  await check();
  gate=Promise.withResolvers();
  const req=page.waitForRequest('**/formulas/screen');
  await run.click();
  const a=await req;
  await readonly('21 busy',down,'2025-01-23');
  await editor.fill(invalid);
  gate.resolve();
  gate=undefined;
  await (await a.response()).finished();
  await readonly('22 late response',down,'2025-01-23');
  await editor.fill('CLOSE > 1000');
  await run.click();
  await page.getByText(/本次返回 0 只/).first().waitFor();
  assert.equal(await rows.count(),0);
  assert.equal(await page.getByText(/上次结果|选股失败/).count(),0);
  console.log('23 zero hits replaced old rows');
  for(const [version,code] of [[12,'600001'],[13,'600002']]){
    await page.goto('/formulas/screener?strategy_id=7&version_id='+version);
    await page.getByText('使用策略版本选股').waitFor();
    assert.equal(await rows.count(),0);
    await execute(code);
    const track=page.getByRole('button',{name:'保存本次选股并跟踪'});
    assert.ok(await track.isEnabled());
    await check();
    await editor.fill('C>O');
    await readonly('20,21 source '+version,version===12?valid:down);
    assert.ok(await track.isDisabled());
  }
  assert.deepEqual(writes,[]);
  assert.equal(runs.length,10);
  console.log('PASS: independent candidate browser + formula-handler chain',runs.length,'screen requests',saves.length,'saves',writes.length,'other writes');
} finally {
  await browser.close();
  fixture.stdin.end();
}
