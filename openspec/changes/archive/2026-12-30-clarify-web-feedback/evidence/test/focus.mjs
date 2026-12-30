import {pathToFileURL} from 'node:url';
import {fileURLToPath} from 'node:url';
import assert from 'node:assert/strict';
const {check}=await import(pathToFileURL(process.cwd()+'/scripts/research-fixture.browser.mjs'));
check('41–42 keyboard focus on 320px and 1366px',async({p,btn})=>{
  console.log('browser',p.context().browser().version());
  await p.addInitScript(()=>localStorage.removeItem('quantlab-auth'));
  for (const [width,height] of [[320,640],[1366,768]]) {
    await p.setViewportSize({width,height});
    await p.goto('/missing-quantlab-round-two');
    await btn('返回首页').waitFor();
    await p.evaluate(()=>document.fonts.ready);
    await p.keyboard.press('Tab');
    assert.ok(await btn('返回首页').evaluate(b=>b.matches(':focus-visible')));
    console.log(width,height,await btn('返回首页').evaluate(b=>getComputedStyle(b).outline));
    await p.screenshot({path:fileURLToPath(new URL('focus-'+width+'.png',import.meta.url))});
    await p.keyboard.press('Enter');
    await p.waitForURL(u=>u.pathname==='/');
    await p.locator('.public-shell').waitFor();
  }
});
