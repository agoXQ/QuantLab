import assert from 'node:assert/strict'
import {pathToFileURL} from 'node:url'
const dir=pathToFileURL(process.cwd()+'/src/features/research/')
const {diffText,normalize}=await import(new URL('formulaDiff.ts',dir))
const {compareVersions}=await import(new URL('strategyDiff.ts',dir))
let seed=714
function next(n){seed=seed*16807%2147483647;return seed%n}
const pool=['MA','CLOSE','AND','0.02','\r\n','A',' ','\t','<','(',')','-','≥','股','🌙','\n','+','B','>=','2','2']
const rand=()=>Array.from({length:next(55)},()=>pool[next(pool.length)]).join('')
const text=t=>t.map(x=>x.text).join('')
for(let i=0;i<3000;i++){
 const a=rand(),b=rand(),k=[0,4,90,250000][i%4],budget={cells:k}
 const d=diffText(a,b,budget)
 assert.equal(text(d.before),normalize(a))
 assert.equal(text(d.after),normalize(b))
 assert.equal(text(d.before.filter(x=>!x.changed)),text(d.after.filter(x=>!x.changed)))
 assert(budget.cells>=0&&budget.cells<=k)
 const v={id:31,formula_text:a},w={id:5,formula_text:b}
 const x=compareVersions(v,w,k),y=compareVersions(w,v,k)
 assert.deepEqual(x.groups[0].rows[0]?.before,y.groups[0].rows[0]?.after)
 assert.equal(x.changed,y.changed)
 assert.equal(x.counts.新增,y.counts.移除)
 assert.equal(Object.values(x.counts).reduce((a,b)=>a+b),8)
}
console.log('3000 seeded pairs passed: original text, common sequence, bounds, category counts and reversal')
