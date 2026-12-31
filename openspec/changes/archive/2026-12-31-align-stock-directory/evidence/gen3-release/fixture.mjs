import {createServer} from 'node:http'
import {existsSync,readFileSync} from 'node:fs'
import {spawn} from 'node:child_process'
import {locatedPage} from '/private/tmp/ql-asd3-QuantLab-FE-align-stock-directory-6be5dbe3-test-10/scripts/stock-location-fixture.mjs'
const old='/Users/agoxq/.devflow/test-runs/filter-1231-01/FE4-build/dist'
const recent='/private/tmp/ql-asd3-QuantLab-FE-align-stock-directory-6be5dbe3-build-11/dist'
let activate=false
const rows=Array.from({length:100},(_,i)=>{let exchange=['SSE','SZSE','BSE'][i%3], stock_code=String([600001,2001,920001][i%3]+i).padStart(6,'0'); return {stock_name:'股'+i,stock_code,exchange}})
const server=createServer((req,res)=>{
const {pathname:path,searchParams:q}=new URL(req.url,'http://localhost')
if(path.startsWith('/api/')){
 let data={items:[],total:0};
 if(path.endsWith('/securities')){
 let filtered=rows.filter(s=>(!q.has('exchange')||q.get('exchange')===s.exchange)&&s.stock_code.includes(q.get('keyword')||''))
 const page=Number(q.get('page')),size=Number(q.get('page_size'))
 data=q.has('anchor_code')?locatedPage(filtered,q):{page,page_size:size,items:filtered.slice((page-1)*size,page*size),total:filtered.length}
 if(q.has('exchange'))data.applied_exchange=q.get('exchange')
 } else if(path.includes('/securities/')) data={security:rows.find(r=>r.stock_code===path.split('/').pop())}
 else if(path.endsWith('/bars')) data={items:Array.from({length:80},(_,i)=>({trade_date:new Date(Date.parse('2026-12-14')-86400000*(79-i)).toISOString().slice(0,10),stock_code:q.get('stock_code'),volume:10000,amount:100000,open:10,close:11,low:9,high:12}))}
 res.writeHead(200,{'content-type':'application/json'})
 return res.end(JSON.stringify({code:0,data}))
}
let file=path.startsWith('/assets/')||path.endsWith('.jpg')?path:'/index.html'
let p=activate&&existsSync(recent+file)?recent+file:old+file
if(!existsSync(p)){res.writeHead(404);return res.end()}
res.writeHead(200,{'content-type':file.endsWith('js')?'application/javascript':file.endsWith('css')?'text/css':file.endsWith('jpg')?'image/jpeg':'text/html'})
res.end(readFileSync(p))
})
server.listen(0,'127.0.0.1',()=>{
const p=spawn(process.execPath,['/Users/agoxq/Documents/Project/QuantLab/openspec/changes/align-stock-directory/evidence/gen3-release/browser.mjs'],{env:{...process.env,BASE:'http://127.0.0.1:'+server.address().port},stdio:['pipe','pipe','inherit']});
p.stdout.on('data',s=>{process.stdout.write(s);if(s.toString().includes('READY')){activate=true;p.stdin.end('CHECK\n')}})
p.on('exit',c=>{process.exitCode=c;server.close()})
})
