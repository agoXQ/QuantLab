import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {resolve} from 'node:path';
import {pathToFileURL} from 'node:url';
const require=createRequire(resolve('package.json'));
const {check,tdx}=await import(pathToFileURL(resolve('scripts/research-fixture.browser.mjs')));
check('35 panel forgets previous statistics after profile change',async({p,btn,see})=>{
  const {outputFiles}=await require('esbuild').build({
    stdin:{resolveDir:process.cwd(),loader:'tsx',contents:`
      import {createRoot} from 'react-dom/client';
      import {useState} from 'react';
      import {QueryClient,QueryClientProvider} from '@tanstack/react-query';
      import {App} from 'antd';
      import Panel from './src/components/FormulaExplainPanel';
      function Harness(){
        const [profile,set]=useState('tdx_daily_v1');
        return <><button onClick={()=>set('quantlab_v1')}>切换口径</button><output>{profile}</output>
          <Panel formula="MA(CLOSE,5)" profile={profile}/></>
      }
      createRoot(document.getElementById('root')).render(<QueryClientProvider client={new QueryClient()}><App><Harness/></App></QueryClientProvider>);
    `},write:false,bundle:true,jsx:'automatic',format:'iife',define:{'process.env.NODE_ENV':'"production"'},
  });
  const calls=[],errors=[];
  p.on('pageerror',e=>{errors.push(e.message);console.log('page error',e.message)});
  await p.route('**/*', r=>{
    const path=new URL(r.request().url()).pathname;
    if(path==='/g4-panel')return r.fulfill({contentType:'text/html',body:'<meta charset="utf-8"><div id="root"></div>'});
    if(path==='/api/v1/formulas/explain'){
      const body=r.request().postDataJSON();
      calls.push(body.formula_profile);
      return r.fulfill({json:{code:0,data:{valid:true,formula_profile:body.formula_profile,functions:[{name:'MA'}],plan_type:'VALUE',variables:['CLOSE']}}});
    }
    return r.abort();
  });
  await p.goto('/g4-panel');
  await p.addScriptTag({content:outputFiles[0].text});
  await p.getByRole('button',{name:/解释公式/}).click();
  await see('使用 1 种函数');
  await btn('切换口径').click();
  await see('quantlab_v1');
  assert.equal(await p.getByText('使用 1 种函数').count(),0);
  assert.deepEqual(calls,[tdx]);
  await p.getByRole('button',{name:/解释公式/}).click();
  await see('使用 1 种函数');
  assert.deepEqual(calls,[tdx,'quantlab_v1']);
  assert.deepEqual(errors,[]);
  console.log('isolated real component: same expression, tdx_daily_v1 -> quantlab_v1 hides summary, explicit rerun restores it');
});
