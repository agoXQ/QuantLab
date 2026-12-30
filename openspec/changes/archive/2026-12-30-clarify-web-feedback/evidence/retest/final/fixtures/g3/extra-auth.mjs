import assert from 'node:assert/strict';
const { check, tdx } = await import(process.env.FE + '/scripts/research-fixture.browser.mjs');
const ok = (r, data, meta = {}) => r.fulfill({ json: { code: 0, data, meta } });
const fail = (r,status=503) => r.fulfill({status, json: {code:status,message:'临时不可用'}});
const item = (id,name) => ({id,name,expression:'C > O',rule_type:'stock_select',formula_profile:tdx});
const search = p => p.getByPlaceholder('搜索公式名称、表达式');
const empty = p => p.locator('.hub .ant-empty');
const pollUI = p => p.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
const back = p => p.locator('.hub .ant-alert button');
const alert = p => p.locator('.hub .ant-alert');
const exact = (p, text) => p.getByText(text,{exact:true}).first().waitFor();
const deniedEmpty = async p => assert.equal(await p.getByText(/无匹配|没有匹配的|暂无训练记录|还没有公式|暂无公开公式或可用示例|仅概览/).count(),0);

const rows = (formula,name) => formula ?
  {items:[item(1,name)],total:1} :
  {items:[{result_id:'1', session_id:'1', security_name:name,symbol:'600000',profit_amount:-9,return_rate:-0.01,start_trade_date:'2026-01-07'}]};
const setAuth = (p,logout) => p.evaluate(exit=>{
  const key='quantlab-auth';
  const storage=JSON.parse(localStorage.getItem(key));
  Object.assign(storage.state, exit?{userId:null,isAuthenticated:false,accessToken:null,refreshToken:null}:
    {userId:72,isAuthenticated:true,accessToken:'fixture-second',refreshToken:'fixture-second'});
  const newValue=JSON.stringify(storage);
  localStorage.setItem(key,newValue);
  window.dispatchEvent(new StorageEvent('storage',{key,newValue}));
},logout);

for (const formula of [true,false]) {
  const path=formula?'/formulas':'/trainings';
  const api=formula?'**/api/v1/formulas/library*':'**/api/v1/trainings/records?*';
  const denied=formula?'登录已失效或无权访问公式库':'无权查看训练记录';
  for(const mode of ['logout','switch','403']) {
    check('27 | '+path+' '+mode+' while pending',async({p,see})=>{
      const gate=Promise.withResolvers(), done=Promise.withResolvers();
      let initial=true,reads=0;
      if(formula){
        await p.addInitScript(row=>localStorage.setItem('ql-formula-drafts-71',JSON.stringify([row])),item('temp-1','甲暂存'));
      }
      await p.route(api,async r=>{
        reads++;
        const switched=r.request().headers().authorization==='Bearer fixture-second';
        if(initial){
          initial=false;
          await gate.promise;
          if(mode==='403') await fail(r,403);
          else await ok(r,rows(formula,'甲迟到'),{total:1}).catch(()=>{});
          done.resolve();
          return;
        }
        if(mode==='403' && !switched) return fail(r,403);
        return ok(r,rows(formula,switched?'乙可见':'甲原记录'),{total:1});
      });
      await p.goto(path);
      await see(formula?'加载中':'正在加载训练记录');
      if(formula) await see('甲暂存');
      if(mode!=='403'){
        await setAuth(p,mode==='logout');
        if (mode==='logout') {
          await p.waitForURL('**/login?*');
          assert.equal(new URL(p.url()).searchParams.get('next'),path);
        } else {
          await see('乙可见');
        }
      }
      gate.resolve();
      await done.promise;
      if(mode==='403'){
        await see(denied);
        await deniedEmpty(p);
        assert.equal(await p.getByText(/甲暂存|甲迟到|甲原记录/).count(),0);
        await setAuth(p,false);
        await see('乙可见');
      }
      await pollUI(p);
      await deniedEmpty(p);
      assert.equal(await p.getByText(/甲暂存|甲迟到|甲原记录/).count(),0);
      if(mode!=='logout') {
        await see('乙可见');
        await see(formula?'1 个公式':'共 1 条训练记录');
      }
      console.log('27',path,mode,{reads,visible:mode==='logout'?'login':'乙',privateRows:0});
    });
  }
}
