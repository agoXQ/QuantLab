// Run from the reviewed FE build 6 directory. BASELINE=1 is for the known legacy defect only.
import assert from 'node:assert/strict'
import {createRequire} from 'node:module'
import {resolve} from 'node:path'
import {createHash} from 'node:crypto'
const {chromium}=createRequire(resolve('package.json'))('playwright')
const origin='https://quantlab.wang'
assert.equal(new URL(process.env.BASE_URL).href,origin+'/')
const baseline=process.env.BASELINE==='1'
const entry=baseline?'4bdda04e5ba810bdf9557139480984a0d0c7de593a4954b51bc32fe3326ec16b':'4034da7bafacca61699d70760a10d8daaad85db3a0bc71949ed2b0149b406909'
const pagePath='/markets/688001?date=2019-11-18'
const viewport={width:1366,height:768}
const errors=[],api=[],log=x=>console.log(JSON.stringify(x))
const browser=await chromium.launch()
try{
  const context=await browser.newContext({baseURL:origin,viewport,deviceScaleFactor:1,serviceWorkers:'block'})
  await context.routeWebSocket('**/*',ws=>{errors.push('blocked websocket');return ws.close()})
  await context.route('**/*',async route=>{
    const req=route.request(),url=new URL(req.url()),path=url.pathname
    try{
      assert.equal(url.origin,origin)
      assert.equal(req.method(),'GET')
      assert(!req.headers()['authorization'])
      if(req.isNavigationRequest())assert.equal(url.href,origin+pagePath)
      if(path.startsWith('/api/'))assert(path.startsWith('/api/v1/markets/'))
      const res=await route.fetch({maxRedirects:0,timeout:14000})
      assert.equal(res.status(),200)
      const type=res.headers()['content-type']||''
      if(req.isNavigationRequest()){
        assert.match(type,/text\/html/)
        const sha=createHash('sha256').update(await res.body()).digest('hex')
        log({baseline,pagePath,viewport,sha})
        assert.equal(sha,entry)
      }
      if(req.resourceType()==='script')assert.match(type,/javascript/)
      if(req.resourceType()==='stylesheet')assert.match(type,/text\/css/)
      if(path.startsWith('/api/')){
        const j=await res.json()
        assert.equal(j.code,0)
        const item={path,code:j.code}
        if(path.endsWith('/history')){
          const bars=j.data.items
          assert.equal(path,'/api/v1/markets/quotes/688001/history')
          assert.equal(j.data.chart_ready,true)
          assert.equal(bars.length,80)
          assert.equal(bars[0].trade_date,'2019-07-22')
          assert.equal(bars.at(-1).trade_date,'2019-11-18')
          Object.assign(item,{bars:bars.length,from:bars[0].trade_date,to:bars.at(-1).trade_date})
        }
        api.push(item)
      }
      await route.fulfill({response:res})
    }catch(e){errors.push([path,e.message]);await route.abort().catch(()=>{})}
  })
  const p=await context.newPage()
  p.setDefaultTimeout(16000)
  p.on('pageerror',e=>errors.push(e.message))
  p.on('console',m=>{if(m.type()==='error')errors.push(m.text().slice(0,160))})
  p.on('requestfailed',r=>errors.push([new URL(r.url()).pathname,r.failure()?.errorText]))
  await p.goto(pagePath)
  await p.locator('canvas').first().waitFor()
  await p.getByRole('button',{name:'4 张副图',exact:true}).click()
  await p.waitForFunction(()=>document.querySelectorAll('.ql-pane').length===4&&[...document.querySelectorAll('.tv-lightweight-charts tr')].filter(r=>r.getBoundingClientRect().height>=80).length===5)
  const frames=()=>p.evaluate(async()=>{for(let n=0;n<4;n++)await new Promise(requestAnimationFrame)})
  await frames()
  const chart=p.locator('.stock-quote-chart')
  const measure=()=>chart.evaluate(el=>{
    const region=el.getBoundingClientRect()
    const footer=el.querySelector('.stock-quote-footer').getBoundingClientRect()
    const pane=el.querySelector('.stock-chart-plot').getBoundingClientRect()
    const notes=[...el.querySelectorAll('.ql-note,.quote-pane-missing')].filter(n=>n.innerText.includes('历史不足')).map(n=>({cls:n.className,text:n.innerText}))
    return {chartBottom:region.bottom,plotTop:pane.top,footerBottom:footer.bottom,overflow:footer.bottom-region.bottom,scrollTop:el.scrollTop,remaining:el.scrollHeight-el.scrollTop-el.clientHeight,ma60missing:el.querySelector('.stock-quote-legend').innerText.includes('MA60 —'),notes}
  })
  await p.mouse.move(1,1)
  await chart.evaluate(el=>{el.scrollTop=el.scrollHeight})
  await frames()
  const before=await measure()
  log({before})
  assert(before.scrollTop>0 && Math.abs(before.remaining)<=1 && before.overflow<=1)
  assert(!before.ma60missing && before.notes.length===0)
  assert(api.some(x=>x.bars===80))
  const plot=await p.locator('.stock-chart-plot').boundingBox()
  const top=(await chart.boundingBox()).y
  await p.mouse.move(plot.x+100,top+80)
  await p.locator('.stock-quote-legend').filter({hasText:'MA60 —'}).waitFor()
  await chart.locator('.ql-note,.quote-pane-missing').filter({hasText:'历史不足'}).first().waitFor()
  const instant=await measure()
  await p.waitForTimeout(500)
  const settled=await measure()
  const shift=m=>m.footerBottom-before.footerBottom
  log({instant,settled,immediateShift:shift(instant),settledShift:shift(settled)})
  for(const m of [instant,settled]){
    assert(m.ma60missing)
    assert(m.notes.some(n=>n.cls===(baseline?'ql-note':'quote-pane-missing')))
    if(!baseline){
      assert(!m.notes.some(n=>n.cls==='ql-note'))
      assert(m.overflow<=1 && Math.abs(m.remaining)<=1 && Math.abs(shift(m))<=1)
      assert(m.footerBottom<=viewport.height+1)
    }
  }
  if(baseline)assert(settled.overflow>1 && shift(settled)>1,'legacy defect was not reproduced')
  await context.close()
  assert.deepEqual(errors,[])
  log({result:baseline?'REPRODUCED_LEGACY_OVERFLOW':'PASS',realHistory:true})
}finally{
  log({api,errors})
  await browser.close()
}


