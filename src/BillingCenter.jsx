import React, { useEffect, useRef, useState } from 'react';
import { Alert, Button, Card, DatePicker, Descriptions, Empty, Form, Input, InputNumber, Modal, Row, Col, Select, Space, Statistic, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { sessionFetch } from './sessionFetch.js';

const { Title, Text } = Typography;
const currentMonth = () => dayjs().format('YYYY-MM');
const usd = value => '$' + Number(value || 0).toLocaleString('en-US', { minimumFractionDigits:2, maximumFractionDigits:2 });
const amount = value => Number(value || 0).toLocaleString('en-US', { minimumFractionDigits:2, maximumFractionDigits:2 });

async function request(path, options = {}) {
  const response = await sessionFetch(path, { credentials:'include', cache:'no-store', ...options,
    headers:{ 'Content-Type':'application/json', ...(options.headers || {}) } });
  const body = await response.json().catch(() => ({}));
  if (!response.ok || body.ok === false) {
    const messages = {
      bill_links_must_match_gross:'原始金额合计须与账单一致',bill_links_exceed_gross:'原始金额合计须与账单一致',
      bill_already_exists:'账单月份及账户已存在',bill_changed:'账单已由其他人更新，请重新打开',
      invalid_bill_amounts:'请核对金额、比例和结算日汇率',invalid_bill_links:'域名重复或尚未分配渠道',
      bill_links_required:'请添加域名明细', invalid_bill_domain:'请选择该账户的域名'
    };
    throw new Error(messages[body.error] || body.error || `http_${response.status}`);
  }
  return body;
}

function ChannelBillView() {
  const [month, setMonth] = useState(currentMonth());
  const [items, setItems] = useState([]);
  const [totals, setTotals] = useState({byCurrency:{},usd:0});
  const [loading, setLoading] = useState(false);
  const sequence=useRef(0);
  const load = async () => {
    const id = ++sequence.current;
    setLoading(true); setItems([]); setTotals({byCurrency:{},usd:0});
    try { const result = await request('/api/channel/billing?month=' + month); if (id === sequence.current) {setItems(result.items || []);setTotals(result.totals||{byCurrency:{},usd:0});} }
    catch (error) { message.error('账单读取失败：' + error.message); }
    finally { if (id === sequence.current) setLoading(false); }
  };
  useEffect(() => { void load(); return () => {sequence.current++}; }, [month]);
  const currencySummary = Object.entries(totals.byCurrency || {}).map(([currency,value])=>currency+' '+amount(value)).join(' · ') || '—';
  const columns = [
    { title:'结算月份', dataIndex:'month', width:110 },
    { title:'GAM 账户', render:(_, row) => <Space direction="vertical" size={0}><Text>{row.gamAccountName}</Text><Text type="secondary">{row.networkCode}</Text></Space> },
    { title:'域名', dataIndex:'domain', render:value => <Text strong copyable>{value}</Text> },
    { title:'域名原始金额', dataIndex:'siteGross', align:'right', render:(value,row)=><Space direction="vertical" size={0} align="end"><Text>{row.currency} {amount(value)}</Text><Text type="secondary">约 {usd(Number(value||0)/Number(row.fxRate||1))}</Text></Space> },
    { title:'上游分摊', dataIndex:'siteUpstream', align:'right', render:(value,row)=><Space direction="vertical" size={0} align="end"><Text>{row.currency} {amount(value)}</Text><Text type="secondary">约 {usd(Number(value||0)/Number(row.fxRate||1))}</Text></Space> },
    { title:'渠道比例', dataIndex:'sharePercent', align:'right', render:value => `${Number(value || 0)}%` },
    { title:'渠道应结算', dataIndex:'payout', align:'right', render:(value,row) => <Space direction="vertical" size={0} align="end"><Text strong>{row.currency} {amount(value)}</Text><Text type="secondary">约 {usd(row.payoutUsd)}</Text></Space> },
    { title:'结算日', dataIndex:'settlementDate', width:120 },
    { title:'折算汇率', dataIndex:'fxRate', align:'right' }
  ];
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>我的账单</Title><Text type="secondary">按分配给本渠道的域名展示月度结算金额</Text></div><Space><DatePicker picker="month" value={dayjs(month + '-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></Space></div>
    <Row gutter={[16,16]}><Col xs={24} md={8}><Card><Statistic title="本月域名账单行" value={items.length}/></Card></Col><Col xs={24} md={8}><Card><Statistic title="渠道应结算（美元折算）" value={Number(totals.usd||0)} precision={2} prefix="$"/><Text type="secondary">本币合计：{currencySummary}</Text></Card></Col><Col xs={24} md={8}><Card><Statistic title="账单月份" value={month} formatter={()=>month}/></Card></Col></Row>
    <Alert type="info" showIcon message="金额依据账单录入的上游结算额和每个域名的渠道比例计算。美元金额按结算日汇率换算。"/>
    <Card title="域名结算明细"><Table className="bill-table" rowKey={row=>`${row.billId}:${row.domain}`} loading={loading} dataSource={items} columns={columns} pagination={{pageSize:20,showSizeChanger:true}} locale={{emptyText:<Empty description="该月份暂无账单"/>}}/></Card>
  </Space>;
}

function AdminBillView() {
  const [form] = Form.useForm();
  const [month, setMonth] = useState(currentMonth());
  const [bills, setBills] = useState([]), [accounts, setAccounts] = useState([]), [channels, setChannels] = useState([]), [linkOptions, setLinkOptions] = useState([]);
  const [loading, setLoading] = useState(false), [saving, setSaving] = useState(false), [open, setOpen] = useState(false), [editing, setEditing] = useState(null);
  const accountId = Form.useWatch('gamAccountId', form);
  const formMonth = Form.useWatch('month', form)?.format('YYYY-MM');
  const activeRequest = useRef(0);
  const adminLoad = async () => {
    const id = ++activeRequest.current;
    setLoading(true); setBills([]);
    try {
      const [billData, accountData, channelData] = await Promise.all([
        request('/api/admin/billing?month=' + month), request('/api/admin/gam-accounts'), request('/api/admin/channels')
      ]);
      if (id !== activeRequest.current) return;
      setBills(billData.items || []); setAccounts(accountData.items || []); setChannels(channelData.items || []);
    } catch (error) { message.error('账单中心加载失败：' + error.message); }
    finally { if (id === activeRequest.current) setLoading(false); }
  };
  useEffect(() => { void adminLoad(); }, [month]);
  useEffect(() => { if (!open || !accountId || !formMonth) {setLinkOptions([]);return;}
    let active = true; setLinkOptions([]);
    request(`/api/admin/billing/accounts/${accountId}/links?month=${formMonth}`)
      .then(data => active && setLinkOptions(data.items || []))
      .catch(error => { if (!active) return; setLinkOptions([]); message.error('域名加载失败：' + error.message); });
    return () => {active=false};
  }, [open, accountId, formMonth]);

  const openNew = () => {
    setEditing(null); setLinkOptions([]);
    form.resetFields(); form.setFieldsValue({ month:dayjs(month+'-01'), currency:'IDR', settlementDate:dayjs(), fxRate:'', links:[] });
    setOpen(true);
  };
  const openEdit = bill => {
    setEditing(bill);
    form.setFieldsValue({ ...bill, month:dayjs(bill.month+'-01'), settlementDate:dayjs(bill.settlementDate), fxRate:String(bill.fxRate), gross:String(bill.gross), upstream:String(bill.upstream),
      links:(bill.links || []).map(link=>({...link,gross:String(link.gross),sharePercent:Number(link.sharePercent)})) });
    setLinkOptions([]); setOpen(true);
  };
  const save = async values => {
    const payload = { ...values, month:values.month.format('YYYY-MM'), settlementDate:values.settlementDate.format('YYYY-MM-DD'),
      gross:String(values.gross), upstream:String(values.upstream || '0'), fxRate:String(values.fxRate),
      links:(values.links || []).map(link=>({domain:link.domain,channelId:link.channelId,gross:String(link.gross),sharePercent:String(link.sharePercent)})),
      revision:editing?.revision || 0 };
    setSaving(true);
    try {
      await request(editing ? `/api/admin/billing/${editing.id}` : '/api/admin/billing', { method:editing?'PUT':'POST', body:JSON.stringify(payload) });
      message.success('月度账单已保存'); setOpen(false); if (payload.month===month) await adminLoad(); else setMonth(payload.month);
    } catch (error) { message.error('保存失败：' + error.message); }
    finally { setSaving(false); }
  };
  const columns = [
    { title:'GAM 账户', render:(_, row)=><Space direction="vertical" size={0}><Text strong>{row.gamAccountName}</Text><Text type="secondary">{row.networkCode}</Text></Space> },
    { title:'上游结算账户', dataIndex:'settlementAccount' }, { title:'原始金额', dataIndex:'gross', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.grossUsd)}</> },
    { title:'上游实收', dataIndex:'upstream', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.upstreamUsd)}</> },
    { title:'上游结算比例', dataIndex:'upstreamPercent', align:'right', render:v=>`${Number(v||0)}%` },
    { title:'渠道应付', dataIndex:'links', align:'right', render:links=>usd((links||[]).reduce((total,row)=>total+Number(row.payoutUsd||0),0)) },
    { title:'平台留存', dataIndex:'links', align:'right', render:(_,row)=>usd(row.retainedUsd) },
    { title:'结算日期 / 汇率', render:(_,row)=><Space direction="vertical" size={0}><Text>{row.settlementDate}</Text><Text type="secondary">{row.currency} / USD {row.fxRate}</Text></Space> },
    { title:'域名数', dataIndex:'links', align:'right', render:links=>(links||[]).length },
    { title:'操作', fixed:'right', render:(_,row)=><Button type="link" onClick={()=>openEdit(row)}>编辑明细</Button> }
  ];

  const linkColumns = remove => [
    { title:'域名', dataIndex:'domain', render:(_,__,index)=><Form.Item name={[index,'domain']} rules={[{required:true,message:'请选择域名'}]} style={{margin:0}}><Select showSearch optionFilterProp="label" placeholder="选择域名" options={linkOptions.map(link=>({value:link.domain,label:link.domain}))} onChange={value=>{
      const option=linkOptions.find(item=>item.domain===value); if(!option)return;
      const current=form.getFieldValue(['links',index])||{};
      form.setFieldValue(['links',index],{...current,domain:value,gross:undefined,channelId:option.channelId||current.channelId});
    }}/></Form.Item> },
    { title:'渠道', dataIndex:'channelId', render:(_,__,index)=><Form.Item name={[index,'channelId']} rules={[{required:true,message:'请选择渠道'}]} style={{margin:0}}><Select showSearch optionFilterProp="label" placeholder="选择渠道" options={channels.map(channel=>({value:channel.id,label:channel.name}))}/></Form.Item> },
    { title:'原始金额', dataIndex:'gross', align:'right', render:(_,__,index)=><Form.Item name={[index,'gross']} rules={[{required:true,message:'填写金额'}]} style={{margin:0}}><Input inputMode="decimal" placeholder="0.00"/></Form.Item> },
    { title:'渠道比例（%）', dataIndex:'sharePercent', align:'right', render:(_,__,index)=><Form.Item name={[index,'sharePercent']} rules={[{required:true,message:'填写比例'}]} style={{margin:0}}><InputNumber min={0} max={100} precision={6} style={{width:'100%'}}/></Form.Item> },
    { title:'操作', render:(_,__,index)=><Button danger type="link" onClick={()=>remove(index)}>移除</Button> }
  ];

  const channelPayoutTotal = bills.reduce((sum,bill)=>sum+(bill.links||[]).reduce((part,link)=>part+Number(link.payoutUsd||0),0),0);
  const upstreamTotal = bills.reduce((sum,bill)=>sum+Number(bill.upstreamUsd||0),0);
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>账单中心</Title><Text type="secondary">登记月度上游账单，按域名分配渠道比例并核对结算链路</Text></div><Space><DatePicker picker="month" value={dayjs(month+'-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={adminLoad}>刷新</Button><Button type="primary" icon={<PlusOutlined/>} onClick={openNew}>录入月账单</Button></Space></div>
    <Row gutter={[16,16]}><Col xs={24} md={8}><Card><Statistic title="上游实收合计（USD）" prefix="$" value={upstreamTotal} precision={2}/></Card></Col><Col xs={24} md={8}><Card><Statistic title="渠道应付合计（USD）" value={channelPayoutTotal} precision={2} prefix="$"/></Card></Col><Col xs={24} md={8}><Card><Statistic title="GAM 账户账单数" value={bills.length}/></Card></Col></Row>
    <Alert showIcon type="info" message="对账链路：原始金额 → 上游实收 → 按域名比例计算渠道应付 → 平台留存。录入金额来自上游账单，系统不会将估算值标记成实际到账。"/>
    <Card title={`${month} 月度结算`}><Table className="bill-table" rowKey="id" loading={loading} dataSource={bills} columns={columns} pagination={{pageSize:20,showSizeChanger:true}} locale={{emptyText:<Empty description="本月暂无账单，点击右上角录入"/>}} expandable={{expandedRowRender:row=><Table size="small" pagination={false} rowKey="domain" dataSource={row.links||[]} columns={[
      {title:'域名',dataIndex:'domain'}, {title:'渠道',dataIndex:'channelName'}, {title:'渠道比例',dataIndex:'sharePercent',align:'right',render:value=>`${Number(value||0)}%`},
      {title:`原始金额（${row.currency}）`,dataIndex:'gross',align:'right',render:amount}, {title:'上游分摊',dataIndex:'upstream',align:'right',render:amount},
      {title:`渠道应付（${row.currency}）`,dataIndex:'payout',align:'right',render:amount}, {title:'美元折算',dataIndex:'payoutUsd',align:'right',render:usd}
    ]}/>}}/></Card>
    <Modal title={editing?'编辑月度账单':'录入月度账单'} open={open} onCancel={()=>setOpen(false)} onOk={()=>form.submit()} confirmLoading={saving} width={1120} forceRender>
      <Form form={form} layout="vertical" onFinish={save} initialValues={{currency:'USD',fxRate:'1',links:[]}}>
        <Row gutter={16}><Col xs={24} md={8}><Form.Item name="month" label="结算月份" rules={[{required:true}]}><DatePicker picker="month" allowClear={false} style={{width:'100%'}} disabled={Boolean(editing)} onChange={()=>{setLinkOptions([]);form.setFieldValue('links',[])}}/></Form.Item></Col>
          <Col xs={24} md={8}><Form.Item name="gamAccountId" label="GAM 账户" rules={[{required:true}]}><Select disabled={Boolean(editing)} showSearch optionFilterProp="label" onChange={()=>{setLinkOptions([]);form.setFieldValue('links',[])}} options={accounts.map(account=>({value:account.id,label:`${account.name}（${account.networkCode}）`}))}/></Form.Item></Col>
          <Col xs={24} md={8}><Form.Item name="settlementAccount" label="上游结算账户" rules={[{required:true}]}><Input maxLength={200} placeholder="账单上的付款主体或账户"/></Form.Item></Col>
          <Col xs={24} md={6}><Form.Item name="currency" label="账单币种" rules={[{required:true}]}><Select options={['USD','IDR','EUR','GBP','SGD','VND','THB','PHP','MYR','INR'].map(value=>({value,label:value}))}/></Form.Item></Col>
          <Col xs={24} md={6}><Form.Item name="settlementDate" label="结算日期" rules={[{required:true}]}><DatePicker style={{width:'100%'}}/></Form.Item></Col>
          <Col xs={24} md={6}><Form.Item name="fxRate" label="结算日汇率（币种 / USD）" rules={[{required:true}]}><Input inputMode="decimal" placeholder="USD 填 1"/></Form.Item></Col>
          <Col xs={24} md={6}><Form.Item name="gross" label="原始金额" rules={[{required:true}]}><Input inputMode="decimal" placeholder="填写上游账单原始金额"/></Form.Item></Col>
          <Col xs={24} md={6}><Form.Item name="upstream" label="实际上游结算金额" rules={[{required:true}]}><Input inputMode="decimal" placeholder="按上游账单填写"/></Form.Item></Col>
        </Row>
        <Descriptions size="small" column={1} style={{marginBottom:12}}><Descriptions.Item label="分配规则">所有域名的原始金额合计必须等于账单原始金额。渠道应结算按每个域名的上游分摊金额 × 该行渠道比例计算。</Descriptions.Item></Descriptions>
        <Form.List name="links">{(fields, {add,remove})=><>
          <Space style={{marginBottom:12}}><Text strong>域名与渠道分配</Text><Button size="small" onClick={()=>add({})}>添加域名</Button><Button size="small" disabled={!linkOptions.length} onClick={()=>{
            const existing=form.getFieldValue('links')||[];
            const known=new Set(existing.map(row=>row.domain));
            const added=linkOptions.filter(row=>!known.has(row.domain)).map(row=>({
              domain:row.domain,channelId:row.channelId
            }));
            form.setFieldValue('links',[...existing,...added]);
          }}>导入本月域名</Button></Space>
          <Form.Item shouldUpdate noStyle>{()=> <Table size="small" rowKey="key" pagination={false} dataSource={fields.map((field,index)=>({...field,index}))} columns={linkColumns(remove)} locale={{emptyText:<Empty description="选择账户并导入本月域名，或手动添加"/>}}/>}</Form.Item>
        </>}</Form.List>
      </Form>
    </Modal>
  </Space>;
}

export default function BillingCenter({publisher=false}) {
  return publisher ? <ChannelBillView/> : <AdminBillView/>;
}
