// 仅用于 PRD 视觉评审，操作在本地样例 DOM，不写入产品。
export async function render(p, summaries) {
 await p.addStyleTag({content:`
 .strategy-detail .workspace {--pad:13px}
 .strategy-detail .workspace .lower {align-items:stretch}
 .strategy-detail .workspace .lower .title {height:44px;padding-inline:var(--pad);gap:8px}
 .strategy-detail .workspace .lower .studio {padding-inline:var(--pad)}
 .strategy-detail .workspace .records :is(td,th):first-child {padding-left:var(--pad)}
 .strategy-detail .workspace .records :is(td,th):last-child {padding-right:var(--pad)}
 .strategy-detail .workspace .records :is(td,th) {padding-block:7px}
 .strategy-detail .workspace .records table {white-space:normal}
 .strategy-detail .workspace .records .ret {text-align:right;font-variant-numeric:tabular-nums}
 .strategy-detail .workspace .records .range {white-space:nowrap}
 @container(min-width:1000px) and (max-width:1140px) {
 .strategy-detail .workspace .records :is(td,th){padding-inline:4px}
 .strategy-detail .workspace .records .range {font-size:12px}
 }
 .strategy-detail .workspace .records .i0 {background:#163535}
 .strategy-detail .workspace .records thead th {height:45px}
 .strategy-detail .workspace .records .foot {padding:11px 13px;font-size:12px;color:#a0b4c7;border-top:1px solid #2d3947}
 .strategy-detail .workspace .trend {margin-top:14px;overflow:hidden}
 .trend .title span {color:#9cacbf;font-size:12px}
 .trend .title strong {color:#3edcbd;font-weight:500;font-size:13px;margin-left:auto}
 .trend .spark {padding:10px 16px 12px}
 .trend svg {width:100%;height:126px;display:block}
 .trend .dates {display:flex;justify-content:space-between;color:#96a8bc;font-size:12px}
 .trend .expand {display:none}
 @container(max-width:999px) {
 .strategy-detail .workspace .records :is(td,th) {padding-block:4px}
 .strategy-detail .workspace .records .foot {display:none}
 .strategy-detail .workspace .records thead th {height:30px}
 .strategy-detail .workspace .trend {margin-top:10px}
 .trend .spark {display:none}
 .trend .expand {display:inline}
 }
 @container(max-width:550px) {
 .strategy-detail .workspace {--pad:10px}
 .strategy-detail .workspace .records :is(td,th){padding-inline:3px;font-size:12px}
 .strategy-detail .workspace .lower .title {gap:6px}
 .trend .title .period {display:none}
 }
 `})
 await p.evaluate(rows=>{
 const root=document.querySelector('.workspace'), records=root.querySelector('.records')
 const add=(tr,tag,text,color)=>{
   const x=document.createElement(tag);x.textContent=text;x.className="ret"
   if(color)x.style.color=color
   tr.insertBefore(x,tr.children[3])
 }
 add(records.querySelector('thead tr'),'th','累计收益')
 records.querySelectorAll('tbody tr').forEach((r,i)=>{
  const ret=rows[i].total_return
  add(r,'td',ret==null?'—':(ret*100).toFixed(2)+'%',ret==null?'#8094aa':ret>0?'#44dcb0':'#ff858d')
  r.classList.add('i'+i)
 })
 records.insertAdjacentHTML('beforeend','<div class="foot">回测区间各不相同，收益未年化。</div>')
 const pts=rows[0].spark,min=Math.min(...pts),max=Math.max(...pts)
 const points=pts.map((n,i)=>[i*1000/(pts.length-1),112-98*(n-min)/(max-min)])
 const line='M'+points.map(a=>a.join(',')).join('L')
 root.insertAdjacentHTML('beforeend','<section class="trend"><div class="title"><h3>资产走势</h3><span class="context">v1</span><span>最近完成 · #269</span><span class="period">2025-12-26 至 2026-12-25　·　采样数据</span><strong>查看报告 ↗</strong><span class="expand">⌄</span></div><div class="spark"><svg preserveAspectRatio="none" viewBox="0 0 1000 126"><defs><linearGradient id="area" x1="0" x2="0" y1="0" y2="1"><stop stop-color="#32d7b2" stop-opacity=".23"/><stop offset="1" stop-color="#32d7b2" stop-opacity="0"/></linearGradient></defs><path d="M0 15H1000 M0 48H1000 M0 81H1000 M0 114H1000" stroke="#2a4051" stroke-dasharray="4 6"/><path d="'+line+' L1000 126H0Z" fill="url(#area)"/><path d="'+line+'" stroke="#42dfbd" stroke-width="2.4" vector-effect="non-scaling-stroke" fill="none"/></svg><div class="dates"><span>区间起点</span><span>资产走势示意 · 非逐日净值</span><span>区间末段</span></div></div></section>')
 },summaries)
}
