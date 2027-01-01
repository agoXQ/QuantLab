const {chromium}=require("playwright"),assert=require("node:assert/strict");
(async()=>{
 const b=await chromium.launch();
 try{
 const p=await b.newPage({baseURL:"https://quantlab.wang"});
 const errors=[];p.on("pageerror",e=>errors.push(e.name));
 p.on("response",r=>{if(new URL(r.url()).pathname.startsWith("/assets/")&&(!r.ok()||!/(javascript|text\/css|font|image)/.test(r.headers()["content-type"])))errors.push(r.status())});
 await p.goto("/backtests");await p.locator('input[type=password]').first().waitFor({timeout:12000});
 const prev=await p.evaluate(()=>performance.timeOrigin);
 console.log("READY");
 for await(const input of process.stdin){break}
 await p.evaluate(()=>{history.pushState({},'','/forward/arena');window.dispatchEvent(new PopStateEvent('popstate'))});
 const heading=p.locator('.fw strong.fw-name').filter({hasText:'策略竞技场'});
 await heading.waitFor({timeout:14000});assert.equal(await p.evaluate(()=>performance.timeOrigin),prev);
 await p.reload();await heading.waitFor({timeout:12000});
 assert.deepEqual(errors,[]);console.log("old tab lazy route, reload, JS/CSS MIME and guest check passed")
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
