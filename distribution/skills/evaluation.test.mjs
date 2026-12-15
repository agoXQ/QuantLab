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
for (const suffix of ['generation','optimization']) {
 test('formula '+suffix+' delivers runbook and checked example',()=>{
  const dir=new URL('quantlab-formula-'+suffix+'/',root)
  const files=readdirSync(dir)
  assert.ok(files.includes('SKILL.md'),'missing runbook')
  const guide=readFileSync(new URL('SKILL.md',dir),'utf8')
  assert.ok(guide.startsWith('---\nname: quantlab-formula-'+suffix+'\n'))
  const cases=JSON.parse(readFileSync(new URL('evaluation.json',dir)))
  for(const tool of cases.required_tools)assert.ok(guide.includes(tool),tool)
  const examples=readFileSync(new URL('examples/window.md',dir),'utf8')
  const steps=readFileSync(new URL('references/validation.md',dir),'utf8')
  assert.match(steps,/semantics_verified/)
  if(suffix==='generation'){
    assert.match(guide,/两轮/)
    assert.match(examples,/REF\(HHV\(HIGH,60\),1\)/)
    for(const phrase of ['相等','不足','名单'])assert.ok(examples.includes(phrase))
  }else{
    const [base,candidate]=examples.split('\n').filter(x=>x.startsWith('CLOSE'))
    assert.equal(base.replace('20','30'),candidate)
    assert.match(guide,/分别.*formula_check/)
    assert.match(guide,/等价.*提速/)
  }
 })
}
test('strategy generation covers consent and receipt recovery',()=>{
 const dir=new URL('quantlab-strategy-generation/',root)
 assert.ok(readdirSync(dir).includes('SKILL.md'),'missing strategy runbook')
 const guide=readFileSync(new URL('SKILL.md',dir),'utf8')
 const scenarios=JSON.parse(readFileSync(new URL('evaluation.json',dir)))
 assert.ok(guide.startsWith('---\nname: '+scenarios.name+'\n'))
 for(const word of [...scenarios.required_tools,'strategy_save','operation_get','operation_id','version_id','BASE_CHANGED','拒绝','草稿','合并','选股','排序','买入','卖出','仓位','调仓','风险'])assert.ok(guide.includes(word),word)
 const cases=readFileSync(new URL('examples.md',dir),'utf8')
 for(const c of scenarios.cases)assert.ok(cases.includes(c.input),c.id)
})
test('analysis requires scoped evidence and covers all frozen cases',()=>{
 const dir=new URL('quantlab-backtest-analysis/',root)
 assert.ok(readdirSync(dir).includes('SKILL.md'),'missing analysis runbook')
 const guide=readFileSync(new URL('SKILL.md',dir),'utf8')
 const spec=JSON.parse(readFileSync(new URL('evaluation.json',dir)))
 assert.ok(guide.startsWith('---\nname: '+spec.name+'\n'))
 for(const word of [...spec.required_tools,'REPORT_PENDING','job_id','峰值','谷底','恢复','事实','假设','证据缺口','年度','next_cursor'])assert.ok(guide.includes(word),word)
 const examples=readFileSync(new URL('examples.md',dir),'utf8')
 for(const c of spec.cases)assert.ok(examples.includes(c.input),c.id)
})
test('single candidate respects budget and original strategy',()=>{
 const dir=new URL('quantlab-strategy-optimization/',root)
 const spec=JSON.parse(readFileSync(new URL('evaluation.json',dir)))
 assert.ok(readdirSync(dir).includes('SKILL.md'),'missing single candidate guide')
 const guide=readFileSync(new URL('SKILL.md',dir),'utf8')
 assert.ok(guide.startsWith('---\nname: '+spec.name+'\n'))
 for(const word of [...spec.required_tools,'operation_get','operation_id','backtest_run','strategy_preview','strategy_save','副本','不可比','未达标','下降3个百分点','样本内','两次','停止','忽略'])assert.ok(guide.includes(word),word)
 const examples=readFileSync(new URL('examples.md',dir),'utf8')
 for(const c of spec.cases) assert.ok(examples.includes(c.input),c.id)
})

test('strategy workflows require a single decision and explicit web fallback',()=>{
 for(const suite of ['generation','optimization']){
 const dir='quantlab-strategy-'+suite+'/'
 const guide=readFileSync(new URL(dir+'SKILL.md',root),'utf8')
 for(const word of ['客户端对话框','confirm_url','取消','超时','operation_get'])assert.ok(guide.includes(word),word)
 const spec=JSON.parse(readFileSync(new URL(dir+'evaluation.json',root)))
 assert.equal(spec.version,2)
 assert.ok(spec.cases.some(c=>c.expected.includes('对话框')))
 }
})
