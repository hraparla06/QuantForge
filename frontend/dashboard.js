const pane = document.querySelector('#panel'), notice = document.querySelector('#notice')
const views = ['portfolio', 'simulations', 'backtests', 'research', 'engine']
let data, activeJob, timer, operation=0
const fmt = n => typeof n==='number' ? n.toLocaleString(undefined,{maximumFractionDigits:4}) : 'Unavailable'
const usd = n => typeof n==='number' ? '$'+(n/100).toFixed(2) : 'Unavailable'
const percent = n => typeof n==='number' ? (100*n).toFixed(2)+'%' : 'Unavailable'
function el(tag, text, parent=pane) { const node=document.createElement(tag); if(text!=null)node.textContent=text;parent.append(node);return node }
function card(grid, label, value) { const item=el('div',null,grid);item.className='card';el('span',label,item);el('strong',value,item).className='value' }
function cards(items) { const grid=el('div');grid.className='grid';for(const [key,value] of items)card(grid,key,value) }
function table(headers,rows) {
 const box=el('div');box.className='scroll';const t=el('table',null,box)
 const head=el('tr',null,el('thead',null,t));for(const h of headers)el('th',h,head).scope='col'
 const body=el('tbody',null,t)
 for(const row of rows){const tr=el('tr',null,body);for(const value of row)el('td',value,tr)}
 if(!rows.length)el('p','No records',box)
}
async function get(url, options) {
 const response=await fetch(url,options)
 if(!response.ok){ const error=await response.json().catch(()=>({}));throw Error(error.code ?? 'HTTP '+response.status)}
 return response.json()
}
function source(url,parent) {
 try { const parsed=new URL(url);if(parsed.protocol!=='https:')return
 const link=el('a',parsed.hostname,parent);link.href=parsed.href;link.target='_blank';link.rel='noopener noreferrer' }catch{}
}
function portfolio(){
 const p=data.portfolio.projection
 cards([['Cash',usd(p.state.accounts.cash)],['Book basis',usd(p.state.accounts.equity_cost_basis)],['Reconciled journal',p.version+' entries']])
 table(['Instrument','Shares','Book basis'],Object.entries(p.state.positions).map(([key,value])=>[key,fmt(value.quantity/1000000),usd(value.basis)]))
 el('h2','Journal');table(['Event','Kind','Postings'],data.portfolio.journal.map(row=>[row.external_id,row.entry.event.kind,fmt(row.entry.postings.length)]))
}
function chart(curves){
 const canvas=el('canvas');canvas.width=960;canvas.height=208;canvas.setAttribute('aria-label','Portfolio and benchmark equity curves');canvas.setAttribute('role','img')
 const context=canvas.getContext('2d'), values=curves.flat(), lo=Math.min(...values), range=Math.max(1,Math.max(...values)-lo)
 if(!values.length)return
 for(const [index,curve] of curves.entries()){
  context.beginPath();context.strokeStyle=['#79e6be','#9bb6ff'][index];context.lineWidth=3
  curve.forEach((value,i)=>{const x=15+930*i/Math.max(1,curve.length-1),y=194-180*(value-lo)/range;i?context.lineTo(x,y):context.moveTo(x,y)})
  context.stroke()
 }
}
function backtests(){
 const b=data.backtest
 cards([['Portfolio return',percent(b.total_return)],['Benchmark return',percent(b.benchmark_total_return)],['Maximum drawdown',percent(b.max_drawdown)]])
 el('p','Equity curve · Portfolio (green), benchmark (blue)')
 chart([b.portfolio.curve.map(row=>row.equity_cents),b.benchmark.curve.map(row=>row.equity_cents)])
 const stale=b.portfolio.curve.filter(row=>row.stale?.length);if(stale.length)el('p','Stale marks in '+stale.length+' sessions')
 el('h2','Fills');table(['Session','Instrument','Side','Quantity','Price'],b.portfolio.fills.map(row=>[row.session,row.asset,row.side,fmt(row.quantity_micros/1000000),usd(row.price_cents)]))
}
function research(){
 for(const report of data.research){
  const section=el('article');section.className='card';el('h2',report.instrument+' · '+report.as_of,section)
  el('p','Provider: '+report.provider.used+(report.provider.fallback?' (model unavailable)':''),section)
  for(const event of report.events){el('blockquote',event.citation.quote,section);source(event.citation.url,section)}
  if(!report.events.length)el('p','No verified evidence',section)
 }
 cards([['Scenario Δ VaR',percent(data.scenario.delta_var)],['Scenario Δ expected shortfall',percent(data.scenario.delta_es)]])
}
function simulations(){
 const result=data.scenario
 cards([['Paths',fmt(result.paths)],['Horizon',result.horizon_steps+' steps'],['Baseline VaR',percent(result.baseline.summary.var)],['Stressed VaR',percent(result.scenario.summary.var)]])
 const form=el('form'), label=el('label','Simulation request JSON',form),file=el('input',null,label);file.type='file';file.accept='.json'
 const launch=el('button','Submit simulation',form);launch.type='submit'
 const cancel=el('button','Cancel active job',form);cancel.type='button';cancel.disabled=!activeJob
 const status=el('p','Submissions require the local PostgreSQL runtime and worker.',form);status.setAttribute('role','status')
 const show=async (job,token)=>{
  if(token!==operation)return
  activeJob=job.id;cancel.disabled=['succeeded','failed','cancelled'].includes(job.status)
  status.textContent=job.status+(job.failure?' · '+job.failure:'')
  if(job.status==='succeeded'){
   const run=await get('/api/v1/runs/'+encodeURIComponent(job.run_id))
   if(token===operation)status.textContent+=' · VaR '+percent(run.result?.var)+' · ES '+percent(run.result?.es)
  }else if(!cancel.disabled)timer=setTimeout(async()=>{try{await show(await get('/api/v1/jobs/'+encodeURIComponent(job.id)),token)}catch(e){if(token===operation)status.textContent=e.message}},1500)
 }
 form.onsubmit=async e=>{
  e.preventDefault();if(!file.files[0]){status.textContent='Select a JSON input file.';return}
  if(file.files[0].size>65536){status.textContent='Input exceeds 64 KiB.';return}
  clearTimeout(timer);const token=++operation;launch.disabled=true;status.textContent='Submitting…'
  try{await show(await get('/api/v1/simulations',{method:'POST',headers:{'Content-Type':'application/json','Idempotency-Key':crypto.randomUUID()},body:await file.files[0].text()}),token)}
  catch(error){if(token===operation)status.textContent='Submission unavailable: '+error.message}finally{launch.disabled=false}
 }
 cancel.onclick=async()=>{clearTimeout(timer);const token=++operation;try{await show(await get('/api/v1/jobs/'+encodeURIComponent(activeJob)+'/cancel',{method:'POST'}),token)}catch(error){if(token===operation)status.textContent=error.message}}
 if(activeJob){const token=++operation;get('/api/v1/jobs/'+encodeURIComponent(activeJob)).then(job=>show(job,token)).catch(e=>{if(token===operation)status.textContent=e.message})}
}
function engine(){
 table(['Fixture','Median elapsed'],Object.entries(data.benchmark).map(([name,row])=>[name.replaceAll('_',' '),fmt(row.median_ms)+' ms']))
 if(activeJob)el('p','Last job '+activeJob)
}
const title={portfolio:'Portfolio',simulations:'Risk simulations',backtests:'Historical backtests',research:'Evidence research',engine:'Engine benchmarks'}
function render(){
 clearTimeout(timer);++operation
 const route=views.includes(location.hash.slice(1))?location.hash.slice(1):'portfolio'
 for(const link of document.querySelectorAll('nav a')){if(link.hash==='#'+route)link.setAttribute('aria-current','page');else link.removeAttribute('aria-current')}
 pane.replaceChildren();el('h1',title[route])
 if(data)({portfolio,simulations,backtests,research,engine})[route]()
}
window.addEventListener('hashchange',render)
get('/dashboard-data.json').then(result=>{data=result;notice.textContent='Synthetic fixture reports · Generated locally';render()})
 .catch(error=>{notice.textContent='Reports unavailable: '+error.message;render()})
