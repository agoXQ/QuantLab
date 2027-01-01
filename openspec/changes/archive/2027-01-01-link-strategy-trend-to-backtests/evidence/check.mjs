import {createRequire} from 'node:module'
import {fileURLToPath} from 'node:url'
import assert from 'node:assert/strict'
const {chromium}=createRequire(process.cwd()+'/package.json')('playwright')
const out=fileURLToPath(new URL('.',import.meta.url))
const browser=await chromium.launch()
try{
const p=await browser.newPage({viewport:{width:1095,height:978},hasTouch:true})
const errors=[]
p.on('pageerror',e=>errors.push(e.message))
p.setDefaultTimeout(3000)
await p.goto(new URL('prototype.html',import.meta.url).href)
await p.waitForSelector('#chart path')
console.log(browser.version())
assert.equal(await p.locator('#body button').count(),0)
for(const width of [320,375,390,550,618,768,1095,1440]){
 await p.setViewportSize({width,height:width===1095?978:840})
 await p.waitForTimeout(110)
 for(const id of [269,231,243]){
 await p.locator('#r'+id+' button').first().click()
 const data=await p.locator('#chart').getAttribute('aria-label')
 assert.match(data,new RegExp('#'+id))
 if(id===269){assert.match(data,/-28.85%/);assert.match(data,/74.48%/);assert.match(data,/63 天收复前高/);assert.match(data,/-21.55%/)}
 assert.match(data,id===269?/沪深300 \+9.36%，超额 \+18.52 个百分点/:id===231?/超额 \+7.01 个百分点/:/超额 -77.87 个百分点/)
 assert.equal(await p.locator('#reference').count(),1)
 const result=await p.evaluate(()=>{
 const box=document.querySelector('#chart').getBoundingClientRect()
 const labels=[...document.querySelectorAll('.annotation')].map(el=>el.getBoundingClientRect())
 const overlap=labels.some((r,i)=>labels.slice(i+1).some(l=>l.x<r.right&&l.right>r.x&&l.y<r.bottom&&l.bottom>r.y))
 return [document.documentElement.scrollWidth-innerWidth,document.querySelector('table').scrollWidth-document.querySelector('section').clientWidth,labels.length,labels.filter(r=>r.x<box.x||r.right>box.right||r.y<box.y||r.bottom>box.bottom).length,overlap]})
 console.log(width,id,...result)
 assert(result[2]>=5);assert.deepEqual(result,[0,0,result[2],0,false])
 assert.match(data,id===269?/天收复前高/:/截至期末未收复/)
 assert.match(await p.locator('#totals').textContent(),id===269?/127.88/:id===231?/90.21/:/26.33/)
 if(id===269&&[375,618,1095].includes(width))await p.screenshot({path:out+'prototype-'+width+'.png',fullPage:true})
 const base=p.locator('#baseline')
 for(const mode of ['cash','off','market']){
  await base.selectOption(mode)
  assert.equal(await p.locator('#reference').count(),mode==='off'?0:1)
  assert.equal(await p.locator('tr.chosen').getAttribute('id'),'r'+id)
  assert(await p.evaluate(()=>document.documentElement.scrollWidth<=innerWidth))
  if(mode==='cash'){
   assert.match(await p.locator('#baseval').innerText(),/100.00 万/)
   if(id===269&&width===1095)await p.screenshot({path:out+'capital.png',fullPage:true})
  }
  if(mode==='off')assert.equal(await p.locator('#gap').textContent(),'')
 }
 if(id===243&&width===375)await p.screenshot({path:out+'mobile-loss.png',fullPage:true})
 if(id===269&&width===1095){
 await p.locator('#plot').hover({position:{x:327,y:110}})
 assert.match(await p.locator('#tip').innerText(),/沪深300/)
 await p.screenshot({path:out+'compare.png',fullPage:true})
 await p.locator('[data-note=fall] text').first().hover()
 assert.match(await p.locator('#tip').innerText(),/2026-09-17 收复前高/)
 await p.screenshot({path:out+'interval.png',fullPage:true})
 await p.mouse.move(0,0)
 }
 if(id===231&&width===1095) await p.screenshot({path:out+'linked.png',fullPage:true})
 }
 if(width===375){
 await p.locator('[data-note=fall] text').first().tap()
 assert.match(await p.locator('#tip').innerText(),/最大回撤/)
 await p.locator('[data-note=rise] text').tap()
 assert.match(await p.locator('#tip').innerText(),/最大涨幅/)
 await p.locator('[data-idx] text').filter({hasText:'最高'}).tap()
 assert.match(await p.locator('#tip').innerText(),/115.00/)
 await p.locator('#plot').press('Escape')
 }
}
await p.locator('#plot').press('ArrowRight');assert(await p.locator('#tip').isVisible())
await p.locator('#plot').press('Escape');assert(!(await p.locator('#tip').isVisible()))
await p.locator('#report').click();assert.match(await p.locator('#dialogText').textContent(),/243/);await p.keyboard.press('Escape')
await p.locator('#locate').click();assert.equal(await p.evaluate(()=>document.activeElement.dataset.job),'243')
await p.locator('#latest').click();assert.equal(await p.locator('tr.chosen').getAttribute('id'),'r269')
await p.locator('#fold').click();assert(!(await p.locator('#plot').isVisible()))
await p.locator('#r231 [data-job]').tap();assert(await p.locator('#plot').isVisible())
await p.locator('#r255 td').first().click();assert.equal(await p.locator('tr.chosen').getAttribute('id'),'r231')
await p.locator('#chart').tap();assert(await p.locator('#tip').isVisible())
assert.deepEqual(errors,[]);console.log("PASS")
}finally{await browser.close()}
