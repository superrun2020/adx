import React, { useEffect, useRef, useState } from 'react';
import { Alert, Button, Card, DatePicker, Empty, Row, Col, Space, Statistic, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { ReloadOutlined } from '@ant-design/icons';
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
  if (!response.ok || body.ok === false) throw new Error(body.error || `http_${response.status}`);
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
    { title:'账单基准日', dataIndex:'settlementDate', width:120 },
    { title:'折算汇率', dataIndex:'fxRate', align:'right', render:(value,row)=><>{value}{row.fxDate && <><br/><Text type="secondary">ECB · {row.fxDate}</Text></>}</> }
  ];
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>我的账单</Title><Text type="secondary">按分配给本渠道的域名展示月度结算金额</Text></div><Space><DatePicker picker="month" value={dayjs(month + '-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></Space></div>
    <Row gutter={[16,16]}><Col xs={24} md={8}><Card><Statistic title="本月域名账单行" value={items.length}/></Card></Col><Col xs={24} md={8}><Card><Statistic title="渠道应结算（美元折算）" value={Number(totals.usd||0)} precision={2} prefix="$"/><Text type="secondary">本币合计：{currencySummary}</Text></Card></Col><Col xs={24} md={8}><Card><Statistic title="账单月份" value={month} formatter={()=>month}/></Card></Col></Row>
    <Alert type="info" showIcon message="账单按本渠道域名汇总。自动账单的印尼盾金额按所示参考汇率折算。实际到账以付款记录为准。"/>
    <Card title="域名结算明细"><Table className="bill-table" rowKey={row=>`${row.billId}:${row.domain}`} loading={loading} dataSource={items} columns={columns} pagination={{pageSize:20,showSizeChanger:true}} locale={{emptyText:<Empty description="该月份暂无账单"/>}}/></Card>
  </Space>;
}

function AdminBillView() {
  const [month, setMonth] = useState(() => dayjs().subtract(1, 'month').format('YYYY-MM'));
  const [bills, setBills] = useState([]);
  const [loading, setLoading] = useState(false);
  const sequence = useRef(0);
  const load = async () => {
    const id = ++sequence.current;
    setLoading(true); setBills([]);
    try {
      const result = await request('/api/admin/billing?month=' + month);
      if (id === sequence.current) setBills(result.items || []);
    } catch (error) {
      if (id === sequence.current) message.error('账单读取失败：' + error.message);
    } finally {
      if (id === sequence.current) setLoading(false);
    }
  };
  useEffect(() => { void load(); return () => { sequence.current++; }; }, [month]);

  const columns = [
    { title:'GAM 账户', render:(_, row)=><Space direction="vertical" size={0}><Text strong>{row.gamAccountName}</Text><Text type="secondary">{row.networkCode}</Text></Space> },
    { title:'账单来源', render:(_, row)=>row.fxDate ? 'GAM 自动生成' : '历史账单' },
    { title:'原始金额', dataIndex:'gross', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.grossUsd)}</> },
    { title:'上游应结算', dataIndex:'upstream', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.upstreamUsd)}</> },
    { title:'上游结算比例', dataIndex:'upstreamPercent', align:'right', render:v=>`${Number(v||0)}%` },
    { title:'渠道应付', dataIndex:'links', align:'right', render:links=>usd((links||[]).reduce((total,row)=>total+Number(row.payoutUsd||0),0)) },
    { title:'平台留存', dataIndex:'retainedUsd', align:'right', render:usd },
    { title:'账单基准日 / 汇率', render:(_,row)=><Space direction="vertical" size={0}><Text>{row.settlementDate}</Text><Text type="secondary">1 USD = {row.fxRate} {row.currency}</Text>{row.fxDate && <Text type="secondary">ECB · {row.fxDate}</Text>}</Space> },
    { title:'域名数', dataIndex:'links', align:'right', render:links=>new Set((links||[]).map(link=>link.domain)).size },
  ];
  const channelPayoutTotal = bills.reduce((sum,bill)=>sum+(bill.links||[]).reduce((part,link)=>part+Number(link.payoutUsd||0),0),0);
  const upstreamTotal = bills.reduce((sum,bill)=>sum+Number(bill.upstreamUsd||0),0);
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>账单中心</Title><Text type="secondary">按 GAM 月度收入自动生成账单</Text></div><Space><DatePicker picker="month" value={dayjs(month+'-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></Space></div>
    <Row gutter={[16,16]}><Col xs={24} md={8}><Card><Statistic title="上游应结算合计（USD）" prefix="$" value={upstreamTotal} precision={2}/></Card></Col><Col xs={24} md={8}><Card><Statistic title="渠道应付合计（USD）" value={channelPayoutTotal} precision={2} prefix="$"/></Card></Col><Col xs={24} md={8}><Card><Statistic title="GAM 账户账单数" value={bills.length}/></Card></Col></Row>
    <Alert showIcon type="info" message="月末满两天后自动读取 GAM 整月收入，按每个数据日生效的规则分成。印尼盾按月末最新 ECB 参考汇率折算。实际到账以付款记录为准。"/>
    <Card title={month}><Table className="bill-table" rowKey="id" loading={loading} dataSource={bills} columns={columns} pagination={{pageSize:20,showSizeChanger:true}} locale={{emptyText:<Empty description="该月份暂无已生成账单"/>}} expandable={{expandedRowRender:row=><Table size="small" pagination={false} rowKey={link=>`${link.domain}:${link.channelId}`} dataSource={row.links||[]} columns={[
      {title:'域名',dataIndex:'domain'}, {title:'渠道',dataIndex:'channelName'}, {title:'渠道比例（加权）',dataIndex:'sharePercent',align:'right',render:value=>`${Number(value||0)}%`},
      {title:`原始金额（${row.currency}）`,dataIndex:'gross',align:'right',render:amount}, {title:'上游分摊',dataIndex:'upstream',align:'right',render:amount},
      {title:`渠道应付（${row.currency}）`,dataIndex:'payout',align:'right',render:amount}, {title:'美元折算',dataIndex:'payoutUsd',align:'right',render:usd}
    ]}/>}}/></Card>
  </Space>;
}

export default function BillingCenter({publisher=false}) {
  return publisher ? <ChannelBillView/> : <AdminBillView/>;
}
