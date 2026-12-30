import React,{useState} from 'react';
import {Button,Card,Drawer,Space,Modal,Form,Input,Tooltip,Segmented,Tag,message,Empty} from 'antd';
import {amount,money} from './formatAmounts.js';
import {SnapshotDrawer,Rules} from './BillReconciliation.jsx';
import {ledgerTotal,movement} from './ledgerAmounts.js';
import {USD} from './LedgerCells.jsx';
import {sessionJson} from './sessionFetch.js';

const sum=(rows,key)=>rows.length && rows.every(r=>r[key]!=null)?rows.reduce((a,r)=>a+Math.round(r[key]*100),0)/100:null;
const dollars=(v,b)=>v==null?null:Math.round(Number(v)/Number(b.fxRate)*100)/100;
const diff=(a,b)=>a==null||b==null?null:Math.round((a-b)*100)/100;
const states={pending_dispatch:'待下发',pending_invoice:'待发票',pending_payment:'待付款',paid:'已付款'};
const format=(v,usd=false)=>v==null?'—':usd?money(v):amount(v);
const cell=(title,key,usd=false)=>[title,r=>format(r[key],usd),key,usd];
const account=['GAM 账号',r=><Tooltip title={r.b.gamAccountName+' · 1 USD = '+r.b.fxRate+' '+r.b.currency}><b>{r.b.networkCode}</b></Tooltip>];
const channel=['渠道',r=><Tooltip title={r.name}>{r.name}</Tooltip>];

const rateFormat=new Intl.NumberFormat('en-US',{maximumFractionDigits:8});
function BillRates({bills}){
 const grouped=new Map();
 for(const b of bills){
  const rate=Number(b.fxRate);
  if(!b.currency||!Number.isFinite(rate)||rate<=0)continue;
  const key=[b.currency,rate,b.fxDate].join('/');
  if(!grouped.has(key))grouped.set(key,{rate,currency:b.currency,date:b.fxDate,codes:[]});
  grouped.get(key).codes.push(b.networkCode);
 }
 if(!grouped.size)return <span className="bill-rate">结算汇率待出账</span>;
 return <div className="bill-rates">{[...grouped].map(([key,{rate,currency,date,codes}])=>
  <span key={key} className="bill-rate">
   {codes.length===bills.length?'结算汇率':codes.join('、')}
   <strong>1 USD = {rateFormat.format(rate)} {currency}</strong>
   <span>{date?'ECB · '+date:'手动录入'}</span>
  </span>)}</div>;
}

function Grid({columns,rows}){
 return <table className="settlement-grid"><thead><tr>{columns.map(([t])=><th key={t}>{t}</th>)}</tr></thead>
 <tbody>{rows.map(r=><tr key={r.id}>{columns.map(([t,f])=><td key={t}>{f(r)}</td>)}</tr>)}</tbody>
 <tfoot><tr>{columns.map(([t,,k,usd],i)=><td key={t}>{i===0?'合计':k?format(sum(rows,k),usd):''}</td>)}</tr></tfoot></table>
}

export default function SettlementSheet({bills,channels,month,reload,recon,loading,openStatement,openSource,children}){
 const [focus,setFocus]=useState(null),[snapshot,setSnapshot]=useState(null),[rules,setRules]=useState(false);
 const networks=new Map();
 for(const b of bills)networks.set(String(b.networkCode),{code:b.networkCode,b,parts:[]});
 for(const row of recon.accounts||[]){
   const key=String(row.networkCode);
   if(!networks.has(key))networks.set(key,{code:key,parts:[]});
   networks.get(key).parts.push(row);
 }
 const lines=[...networks.values()].map(r=>{
   const {b,parts}=r, s=b?.paymentStatement;
   const ledger=ledgerTotal(parts);
   const {first,current,net}=movement(ledger);
   const convert=v=>v==null||!b?null:Number(v)/Number(b.fxRate);
   return {...r,ledger,first,current,net,gross:convert(s?.gross),loss:convert(s?.monthly),
     after:convert(s?diff(s.gross,s.monthly):null),up:convert(b?.afterDeduction?.upstream),
     due:convert(b?.afterDeduction?.channel),retained:convert(b?.afterDeduction?.retained)};
 });
 const selected=lines.find(r=>r.code===focus);
 const totals=Object.fromEntries(['first','current','net','gross','loss','after','up','due','retained'].map(k=>[k,lines.every(r=>r[k]!=null)?lines.reduce((n,r)=>n+r[k],0):null]));
 const editDeduction=b=>!recon.locked&&b&&<Button type="link" size="small" disabled={loading} onClick={()=>openStatement(b)}>{b.paymentStatement?'编辑核减':'录入核减'}</Button>;

 const [entry,setEntry]=useState(null),[busy,setBusy]=useState(false),[local,setLocal]=useState(false);
 const [form]=Form.useForm();
 const edit=(b,channelId,label)=>{
  const prev=b.cash?.[channelId];
  form.resetFields();form.setFieldsValue({amount:prev?.amount,memo:prev?.memo});
  setEntry({b,channelId,label});
 };
 const save=async values=>{
  setBusy(true);
  try{
   await sessionJson('/api/admin/billing/'+entry.b.id+'/cash',{method:'PUT',body:JSON.stringify({month,channelId:entry.channelId,amount:String(values.amount),memo:values.memo.trim()})});
   setEntry(null);message.success('已保存收付款记录');await reload();
  }catch{message.error('保存失败，请核对账期和金额后重试');}finally{setBusy(false)}
 };
 const cashButton=(r,id,label,v)=><Button size="small" type="link" onClick={()=>edit(r.b,id,label)}>{v==null?'待确认':format(v,id!==0)}</Button>;
 const values=r=>['first','net','current','gross','loss','after','up','due','retained'].map(k=><td key={k} className={'recon-'+k}>
   <USD value={r[k]===0?0:r[k]} strong={k==='due'||k==='after'} signed={k==='net'}/></td>);
 const b=selected?.b;
 const currency=b?.currency;
 const group=b?[b]:[];
 const rows=group.flatMap(b=>(b.allocation||[]).map(x=>{
  const wf=channels.find(r=>r.channelId===x.channelId);
  const paid=x.unassigned?0:b.cash?.[x.channelId]?.amount;
  const us=dollars(x.upstream,b),due=dollars(x.due,b);
  return {...x,id:b.id+'-'+x.channelId,b,usd:dollars(x.net,b),us,dueUSD:due,paid,
    retained:diff(us,paid??due),pending:Math.max(0,diff(due,paid??0)),state:states[wf?.status]||'待核对'};
 }));
 const accounts=group.map(b=>{
  const s=b.paymentStatement,net=s?diff(s.gross,s.monthly):null,received=b.cash?.[0]?.amount;
  const outstanding=diff(net,received);
  const lines=rows.filter(x=>x.b===b);
  return {id:b.id,b,gross:s?.gross,loss:s?.monthly,net,usd:dollars(net,b),received,
   outstanding:outstanding==null?null:Math.max(0,outstanding),over:outstanding==null?null:Math.max(0,-outstanding),
   due:sum(lines,'dueUSD'),retained:sum(lines,'retained')};
 });
 const base=[account,channel],percent=['渠道比例',r=>r.unassigned?'—':Number(Number(r.share).toFixed(2))+'%'];
 const s=b?.paymentStatement;
 const detail=accounts[0];
 const original=v=>v==null?'—':currency+' '+amount(v);
 const pct=v=>s&&Number(s.gross)>0?' · '+Number((Number(v)*100/Number(s.gross)).toFixed(4))+'%':'';
 const data=movement(selected?.ledger);
 return <><Card className="close-ledger" title={<div className="bill-title-rate"><span>月度对账 · {month}（USD）</span><BillRates bills={bills}/></div>} extra={<Button type="link" size="small" onClick={()=>setRules(true)}>计算口径</Button>}>
 {lines.length?<table aria-label="月度对账" className="close-grid">
 <thead><tr><th rowSpan={2}>GAM 账号</th><th colSpan={3}>日表快照</th><th colSpan={3}>付款单</th><th colSpan={3}>核减后分成</th><th rowSpan={2}>操作</th></tr>
 <tr>{['首次留存','净变动','有效流水','核减前','整月核减','净收入','我方应收','渠道应付','我方留存'].map(t=><th key={t}>{t}</th>)}</tr></thead>
 <tbody>{lines.map(r=><tr key={r.code}>
 <td><Tooltip title={r.b?.gamAccountName||r.parts[0]?.account}><strong>{r.code}</strong></Tooltip></td>{values(r)}
 <td><div className="close-links">
 <button onClick={()=>setFocus(r.code)}>明细</button>
 {r.parts.length>0&&<button onClick={()=>r.parts.length===1?setSnapshot(r.parts[0]):setFocus(r.code)}>查看快照</button>}
 {editDeduction(r.b)}
 </div></td></tr>)}</tbody>
 <tfoot><tr><td>合计</td>{values(totals)}<td>{lines.length} 个账号</td></tr></tfoot></table>:<Empty description="该账期暂无账单或快照"/>}
 <div className="cash-note">净变动按首次留存与有效流水比较，不重复计入整月核减。明细中可查原币、渠道分摊和实际收付款。跨月调整计入顶部汇总。</div>
 {children}
 </Card>
 {rules&&<Rules close={()=>setRules(false)}/>}
 {selected&&<Drawer title={month+' · '+selected.code+' 对账明细'} width="min(1200px,96vw)" open onClose={()=>setFocus(null)}
 extra={<Space>{editDeduction(b)}{b?.hasSource&&<Button onClick={()=>openSource(b)}>查看月报域名</Button>}</Space>}>
 <div className="close-data">
 {b&&<>{[['账户状态',({active:'正常',removed:'已移除',disabled:'停用'}[b.accountStatus]||b.accountStatus||'待核对')],['账单汇率','1 USD = '+b.fxRate+' '+currency],['汇率日期',b.fxDate||'手动录入，未记录取价日'],['上游比例',Number(b.upstreamPercent)+'%'],
 ['月报流水',original(b.gross)],['付款单收入',original(s?.gross)],['付款单减月报',original(diff(s?.gross,b.gross))],['2–9 日核减（参考）',original(s?.early)+pct(s?.early)],
 ['整月核减',original(s?.monthly)+pct(s?.monthly)],['核减后净额',original(detail.net)],['Google 已付',cashButton(detail,0,'Google 已付 · '+currency,detail.received)],['未结算 / 超额',format(detail.outstanding)+' / '+format(detail.over)],
 ['核减前上游',original(b.upstream)],['核减后上游',original(b.afterDeduction?.upstream)],['渠道应付',original(b.afterDeduction?.channel)],['应计留存',original(b.afterDeduction?.retained)]].map(([k,v])=><div key={k}><span>{k}</span><strong>{v}</strong></div>)}</>}
 {selected.ledger&&[['快照回升',data.gain],['快照回退',data.loss],['有效流水减月报',diff(data.current,b?.grossUsd)],['关账后变动',recon.locked?diff(selected.ledger.observed,data.current):null]].map(([k,v])=><div key={k}><span>{k}</span><USD value={v} signed/></div>)}
 </div>
 {selected.parts.map(part=><Button key={part.account} type="link" onClick={()=>setSnapshot(part)}>查看快照 · {part.account}（{part.days-part.baselineOnly}/{part.days} 条可比）</Button>)}
 {b&&<><div className="allocation-heading"><strong>渠道分摊</strong><Segmented value={local} onChange={setLocal} options={[{label:'美元收付',value:false},{label:currency+' 分摊',value:true}]}/></div>
 {rows.length?<Grid rows={rows} columns={local?[...base,cell('核减前','gross'),cell('核减额','deduction'),cell('净额','net'),cell('净额 USD','usd',true),['上游比例',r=>Number(r.b.upstreamPercent)+'%'],cell('结算给我们','upstream'),percent,cell('结算给渠道','due')]:
 [...base,cell('净额 USD','usd',true),cell('我方应收','us',true),percent,cell('应付渠道','dueUSD',true),
 ['实际付款',r=>r.unassigned?'—':cashButton(r,r.channelId,r.name+' · USD',r.paid),'paid',true],cell('待付上限','pending',true),cell('我方留存','retained',true),
 ['下发状态',r=>r.unassigned?'待核对':<Tag>{r.state}</Tag>]]}/>:<Empty description="付款单录入后显示渠道分摊"/>}
 <div className="cash-note">{accounts.some(a=>a.net==null)&&'付款单未齐，分摊仅含已核对账号。'}点击蓝色金额或「待确认」录入累计收付款。未确认付款时，留存暂按应付计算，待付按全额列示。跨月调整见渠道下发。</div>
 </>}
 </Drawer>}
 {snapshot&&<SnapshotDrawer month={month} target={snapshot} close={()=>setSnapshot(null)}/>}
 <Modal open={!!entry} title={month+' · '+(entry?.b.networkCode||'')+' · '+(entry?.label||'')} onCancel={()=>setEntry(null)} onOk={()=>form.submit()} confirmLoading={busy} okText="保存记录" forceRender>
 <Form layout="vertical" form={form} onFinish={save}>
 <Form.Item label="累计实付金额（覆盖原记录）" name="amount" rules={[{required:true,pattern:/^\d{1,12}(\.\d{1,2})?$/,message:'请填写非负金额，最多两位小数'}]}><Input/></Form.Item>
 <Form.Item label="凭证号或核对说明" name="memo" rules={[{required:true,whitespace:true}]}><Input maxLength={240}/></Form.Item>
 仅登记实际收付款，不发起转账、不更改下发状态。
 </Form></Modal></>
}
