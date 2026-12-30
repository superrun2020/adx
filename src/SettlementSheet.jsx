import React,{useState} from 'react';
import {Button,Card,Modal,Form,Input,Tooltip,Segmented,Tag,message,Empty} from 'antd';
import {amount,money} from './formatAmounts.js';
import {sessionJson} from './sessionFetch.js';

const sum=(rows,key)=>rows.length && rows.every(r=>r[key]!=null)?rows.reduce((a,r)=>a+Math.round(r[key]*100),0)/100:null;
const dollars=(v,b)=>v==null?null:Math.round(Number(v)/Number(b.fxRate)*100)/100;
const diff=(a,b)=>a==null||b==null?null:Math.round((a-b)*100)/100;
const states={pending_dispatch:'待下发',pending_invoice:'待发票',pending_payment:'待付款',paid:'已付款'};
const format=(v,usd=false)=>v==null?'—':usd?money(v):amount(v);
const cell=(title,key,usd=false)=>[title,r=>format(r[key],usd),key,usd];
const account=['GAM 账号',r=><Tooltip title={r.b.gamAccountName+' · 1 USD = '+r.b.fxRate+' '+r.b.currency}><b>{r.b.networkCode}</b></Tooltip>];
const channel=['渠道',r=><Tooltip title={r.name}>{r.name}</Tooltip>];

function Grid({columns,rows}){
 return <table className="settlement-grid"><thead><tr>{columns.map(([t])=><th key={t}>{t}</th>)}</tr></thead>
 <tbody>{rows.map(r=><tr key={r.id}>{columns.map(([t,f])=><td key={t}>{f(r)}</td>)}</tr>)}</tbody>
 <tfoot><tr>{columns.map(([t,,k,usd],i)=><td key={t}>{i===0?'合计':k?format(sum(rows,k),usd):''}</td>)}</tr></tfoot></table>
}

export default function SettlementSheet({bills,channels,month,reload,openAccounts}){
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
 return <>{[...new Set(bills.map(b=>b.currency))].map(currency=>{
 const group=bills.filter(b=>b.currency===currency);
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
 const base=[account,channel],percent=['渠道比例',r=>r.unassigned?'—':Number(Number(r.share).toFixed(4))+'%'];
 return <React.Fragment key={currency}><Card title={'账户汇总 · '+currency} extra={<Button size="small" onClick={openAccounts}>核对付款单</Button>}>
 <Grid rows={accounts} columns={[account,['账号状态',r=>({active:'正常',removed:'已移除',disabled:'停用'}[r.b.accountStatus]||r.b.accountStatus||'待核对')],
 cell('核减前收入','gross'),cell('整月核减','loss'),cell('核减后净额','net'),cell('净额 USD','usd',true),
 ['Google 已付',r=>cashButton(r,0,'Google 已付 · '+currency,r.received),'received'],cell('未结算','outstanding'),cell('超额','over'),
 cell('渠道应付 USD','due',true),cell('留存 USD','retained',true)]}/>
 </Card>
 <Card title="账户 × 渠道分摊" extra={<Segmented value={local} onChange={setLocal} options={[{label:'美元收付',value:false},{label:currency+' 分摊',value:true}]}/>}>
 {rows.length?<Grid rows={rows} columns={local?[...base,cell('核减前','gross'),cell('核减额','deduction'),cell('净额','net'),cell('净额 USD','usd',true),['上游比例',r=>Number(r.b.upstreamPercent)+'%'],cell('结算给我们','upstream'),percent,cell('结算给渠道','due')]:
 [...base,cell('净额 USD','usd',true),cell('我方应收','us',true),percent,cell('应付渠道','dueUSD',true),
 ['实际付款',r=>r.unassigned?'—':cashButton(r,r.channelId,r.name+' · USD',r.paid),'paid',true],cell('待付上限','pending',true),cell('我方留存','retained',true),
 ['下发状态',r=>r.unassigned?'待核对':<Tag>{r.state}</Tag>]]}/>:<Empty description="付款单录入后显示渠道分摊"/>}
 <div className="cash-note">{accounts.some(a=>a.net==null)&&'付款单未齐，分摊仅含已核对账号。'}点击蓝色金额或「待确认」录入累计收付款。未确认付款时，留存暂按应付计算，待付按全额列示。跨月调整见渠道下发。</div>
 </Card></React.Fragment>})}
 <Modal open={!!entry} title={month+' · '+(entry?.b.networkCode||'')+' · '+(entry?.label||'')} onCancel={()=>setEntry(null)} onOk={()=>form.submit()} confirmLoading={busy} okText="保存记录" forceRender>
 <Form layout="vertical" form={form} onFinish={save}>
 <Form.Item label="累计实付金额（覆盖原记录）" name="amount" rules={[{required:true,pattern:/^\d{1,12}(\.\d{1,2})?$/,message:'请填写非负金额，最多两位小数'}]}><Input/></Form.Item>
 <Form.Item label="凭证号或核对说明" name="memo" rules={[{required:true,whitespace:true}]}><Input maxLength={240}/></Form.Item>
 仅登记实际收付款，不发起转账、不更改下发状态。
 </Form></Modal></>
}
