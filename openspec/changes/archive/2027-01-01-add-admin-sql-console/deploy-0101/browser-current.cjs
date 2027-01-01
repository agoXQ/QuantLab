const { chromium }=require('playwright'), fs=require('node:fs'), assert=require('node:assert/strict'), crypto=require('node:crypto');
const log=process.argv[2];
(async()=>{
let b=await chromium.launch();
try {
 const c=await b.newContext({baseURL:"https://quantlab.wang",serviceWorkers:"block"}),old=await c.newPage(), errors=[];
 function monitor(p){p.on('pageerror',()=>errors.push('runtime'));p.on('response',r=>{if(r.status()>=400&&['script','stylesheet'].includes(r.request().resourceType()))errors.push('asset '+r.status())})}
 monitor(old);
 const r=await old.goto('/',{waitUntil:'networkidle'});assert.equal(r.status(),200);
 const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
 assert.equal(sha(await r.body()),'687abf9c622400af0e5c2f1bdab2fdf3c8f6411f6b050ac922ef2a77070e5c37');
 const entry=old.getByText('查看示例回测',{exact:true}).first();await entry.waitFor();
 console.log('prior tab loaded',new Date().toISOString());
 const until=Date.now()+1500000;
 while(Date.now()<until){
   const text=fs.readFileSync(log,'utf8');
   if(text.split('\n').includes('RELEASE_CHECKED'))break;
   if(text.split('\n').some(line=>line!=='2026-12-30T22:36:05+08:00 STOP line=11' && line.includes('STOP'))||text.includes('remote stopped'))throw Error('release stopped');
   await new Promise(r=>setTimeout(r,4000))
 }
 assert(fs.readFileSync(log,'utf8').split('\n').includes('RELEASE_CHECKED'));
 await entry.click();await old.waitForURL('**/learn/backtest');await old.waitForLoadState('networkidle');
 await old.waitForFunction(()=>document.body.innerText.length>100);console.log('prior tab lazy-load OK');
 const p=await c.newPage();monitor(p);
 const newhash=sha(fs.readFileSync('dist/index.html'));
 for (let path of ['/admin/sql','/admin/monitor']) {
   const u=await p.goto(path);assert.equal(sha(await u.body()),newhash)
   await p.waitForURL(u=>u.pathname==='/login'&&u.searchParams.get('next')===path);await p.locator('input[type=password]').first().waitFor()
   await p.reload();await p.locator('input[type=password]').first().waitFor();console.log(path,'guest redirect and refresh OK')
 }
 for (let name of fs.readdirSync('dist/assets').filter(x=>/^ConsolePage-.*\.(js|css)$/.test(x))){
   let r=await c.request.get('/assets/'+name);assert.equal(r.status(),200);
   assert.match(r.headers()['content-type'],name.endsWith('.js')?/javascript/:/css/); assert.equal(sha(await r.body()),sha(fs.readFileSync('dist/assets/'+name)));console.log('SQL chunk OK',name)
 }
 assert.deepEqual(errors,[]);console.log('PASS',newhash)
}finally{await b.close()}
})().catch(e=>{console.error(e.name,e.message.slice(0,180));process.exitCode=1});
