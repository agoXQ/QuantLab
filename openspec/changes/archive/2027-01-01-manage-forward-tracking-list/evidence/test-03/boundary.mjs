test('真实窄屏详情、竞技场、键盘、跨断点保持表单',async t=>{
 const p=await fixture(t,'/forward')
 p.setDefaultTimeout(10000)
 let writes=0
 p.on('request',r=>{if(r.method()==='POST'&&r.url().includes('/forward/'))writes++})
 const check=async(screen)=>{
  const size=await p.evaluate(()=>[innerWidth,document.documentElement.scrollWidth])
  console.log(screen,...size)
  assert(size[1]<=size[0]+1)
 }
 await p.setViewportSize({width:320,height:760})
 const row=p.locator('.fw-row').first()
 const toggle=row.locator('button.fw-toggle')
 await toggle.focus()
 await p.keyboard.press('Enter')
 await row.getByRole('button',{name:'停止跟踪'}).waitFor()
 await check('expanded')
 for(const width of [944,1300,360]){
  await p.setViewportSize({width,height:780})
  await p.waitForTimeout(320)
  assert(await toggle.evaluate(e=>e===document.activeElement && e.getAttribute('aria-expanded')==='true'))
 }
 await row.locator('.fw-row-main').focus()
 await p.keyboard.press('Enter')
 await p.getByRole('link',{name:'返回列表'}).waitFor()
 await p.waitForTimeout(450)
 await check('detail')
 await p.goto('/forward/arena')
 await p.getByRole('link',{name:'报名 春季挑战'}).waitFor()
 await p.setViewportSize({width:320,height:780})
 await p.waitForTimeout(420)
 await check('arena')
 await p.getByRole('link',{name:'报名 春季挑战'}).click()
 const version=p.getByLabel('策略版本'),nick=p.getByLabel('参赛昵称')
 await p.getByLabel('我的策略').selectOption('1')
 await version.selectOption('2')
 await nick.fill('测试用户')
 for (const width of [1450,375,320]){
  await p.setViewportSize({width,height:810})
  await p.waitForTimeout(420)
  assert.equal(await version.inputValue(),'2')
  assert.equal(await nick.inputValue(),'测试用户')
  assert.equal(await p.getByLabel('赛季',{exact:true}).inputValue(),'1')
  assert(await nick.evaluate(e=>document.activeElement===e))
  await check('register')
 }
 assert.equal(writes,0)
})
test('竞赛排期待定、仅历史、已截止均无可报名链接',async t=>{
 const p=await fixture(t,'/forward/arena')
 for(const data of [{schedule_state:'pending',items:[]},{schedule_state:'ready',items:seasons.map(x=>({...x,phase:'finished',can_register:false}))}]){
 await p.route('**/api/v1/forward/seasons',r=>r.fulfill({json:{code:0,data:{...data,server_time:new Date().toISOString()}}}))
 await p.reload()
 await p.getByText('暂无开放报名').waitFor()
 assert.equal(await p.locator('a[href*="new?season="]').count(),0)
 if(!data.items.length)await p.getByText(/正在等待交易日历补齐/).waitFor()
 else assert.equal(await p.getByRole('button',{name:'查看榜单'}).count(),2)
 }
})
test('同策略多户，未结算与 0 收益、等待补数及大额金额',async t=>{
 const p=await fixture(t,'/forward')
 const accounts=['active','scheduled','active'].map((status,i)=>({
 status,account_id:String(31-i),strategy_id:'18',mode:i?'private':'contest',title:'同一策略'.repeat(10),version_no:'v1',season_title:'独立挑战赛',
 blocked_reason:i===2?'缺数':null,settlement:i===1?null:{...settlement,equity:'999999999999.99',return_rate:i?'0.01':'0',daily_pnl:'-123456789.02'}}))
 await p.route('**/api/v1/forward/accounts?*',r=>r.fulfill({json:{code:0,data:{items:accounts,counts:{tracking:3,stopped:0},quota:{used:3,limit:10}}}}))
 await p.reload()
 const rows=p.locator('.fw-row')
 await rows.first().waitFor()
 assert.equal(await rows.count(),3)
 assert.match(await rows.nth(0).innerText(),/0\.00%/)
 assert.match(await rows.nth(1).innerText(),/尚未结算/)
 assert.match(await rows.nth(2).innerText(),/等待补数/)
 assert.match(await rows.nth(2).innerText(),/2026-12-21/)
 for(const width of [320,375,575,843,1120,1366]){
 await p.setViewportSize({width,height:820})
 await p.waitForTimeout(310)
 const metrics=await rows.first().evaluate(el=>[document.documentElement.scrollWidth-innerWidth,el.scrollWidth-el.clientWidth])
 console.log('large',width,...metrics)
 assert(Math.max(...metrics)<=1)
 }
})
