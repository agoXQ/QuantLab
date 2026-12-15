import test from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync, readdirSync} from 'node:fs'
const root = new URL('./',import.meta.url)
const catalog = JSON.parse(readFileSync(new URL('../../app/mcp/contracts/catalog.json',root)))
test('five independent skill evaluation suites with six unique scenarios each',()=>{
 const suites=readdirSync(root).filter(n=>n.startsWith('quantlab-'))
 assert.equal(suites.length,5)
 const ids=new Set()
 for(const suite of suites){
 const spec=JSON.parse(readFileSync(new URL(suite+'/evaluation.json',root)))
 assert.equal(spec.name,suite)
 assert.equal(spec.cases.length,6)
 for(const tool of spec.required_tools)assert.ok(catalog.tools[tool],tool)
 for(const type of ['正常','歧义','权限','故障'])assert.ok(spec.cases.some(c=>c.type===type))
 for(const c of spec.cases){
 assert.ok(!ids.has(c.id));ids.add(c.id)
 for (const field of ['input','expected','forbidden'])assert.ok(c[field].length>2)
 }
 }
 assert.equal(ids.size,30)
})
