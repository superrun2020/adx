import React, { useEffect, useRef, useState } from 'react';
import { Alert, Button, Card, DatePicker, Empty, Space, Statistic, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { ReloadOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import NumericSortHeader from './NumericSortHeader.jsx';
import { sessionFetch } from './sessionFetch.js';

const { Title, Text } = Typography;
const previousMonth = () => dayjs().subtract(1, 'month').format('YYYY-MM');
const usd = value => '$' + Number(value || 0).toLocaleString('en-US', { minimumFractionDigits:2, maximumFractionDigits:2 });
const amount = value => Number(value || 0).toLocaleString('en-US', { minimumFractionDigits:2, maximumFractionDigits:2 });

async function request(path, options = {}) {
  const response = await sessionFetch(path, { credentials:'include', cache:'no-store', ...options,
    headers:{ 'Content-Type':'application/json', ...(options.headers || {}) } });
  const body = await response.json().catch(() => ({}));
  if (!response.ok || body.ok === false) throw new Error(body.error || `http_${response.status}`);
  return body;
}

function BillDetailTable({ items, loading, publisher = false, month }) {
  const [sort, setSort] = useState({key:'payout', direction:'desc'});
  const [page, setPage] = useState({month, number:1});
  const usdEquivalent = (value, row) => Number(value) / Number(row.fxRate);
  const values = {
    siteGross: row => usdEquivalent(row.siteGross, row),
    siteUpstream: row => usdEquivalent(row.siteUpstream, row),
    sharePercent: row => Number(row.sharePercent),
    payout: row => Number(row.payoutUsd),
    platformProfit: row => usdEquivalent(row.platformProfit, row),
    fxRate: row => Number(row.fxRate),
  };
  const sorted = [...items].sort((a, b) => {
    const delta = values[sort.key](a) - values[sort.key](b);
    return (sort.direction === 'asc' ? delta : -delta) || a.domain.localeCompare(b.domain);
  });
  const sortable = (label, key, render, width = 145) => ({
    title:<NumericSortHeader label={label} direction={sort.key === key ? sort.direction : ''} onSort={direction => {
      setSort({key, direction});
      setPage({month, number:1});
    }}/>, dataIndex:key, width, align:'right', className:'numeric-sort-column', render,
  });
  const moneyCell = (value, row, inUSD = usdEquivalent(value, row)) => <>
    <Text strong>{row.currency} {amount(value)}</Text><br/><Text type="secondary">{usd(inUSD)}</Text>
  </>;
  const columns = [
    { title:'域名', dataIndex:'domain', width:220, render:value => <Text strong copyable>{value}</Text> },
    ...(!publisher ? [
      { title:'渠道', dataIndex:'channelName', width:165 },
      { title:'GAM 账户', width:155, render:(_, row) => <><Text>{row.gamAccountName}</Text><br/><Text type="secondary">{row.networkCode}</Text></> },
      sortable('域名流水', 'siteGross', (value,row) => moneyCell(value,row)),
      sortable('上游分摊', 'siteUpstream', (value,row) => moneyCell(value,row)),
      sortable('渠道比例', 'sharePercent', value => `${Number(value)}%`, 110),
    ] : []),
    sortable(publisher ? '域名结算收入' : '渠道应付', 'payout', (value,row) => moneyCell(value,row,row.payoutUsd)),
    ...(!publisher ? [
      sortable('平台利润', 'platformProfit', (value,row) => moneyCell(value,row)),
      { title:'账单基准日', dataIndex:'settlementDate', width:110 },
    ] : []),
    sortable('折算汇率', 'fxRate', (value,row) => <>{publisher ? `1 USD = ${value} ${row.currency}` : value}{row.fxDate && <><br/><Text type="secondary">ECB · {row.fxDate}</Text></>}</>, 118),
  ];
  return <Card title="域名结算明细" extra={<Text type="secondary">金额按美元等值排序</Text>}>
    <Table className="bill-table" rowKey={row=>`${row.billId}:${row.domain}:${row.channelId ?? ''}`}
      loading={loading} dataSource={sorted} columns={columns}
      pagination={{current:page.month === month ? page.number : 1, defaultPageSize:20, showSizeChanger:true,
        onChange:number => setPage({month, number})}}
      locale={{emptyText:<Empty description="该月份暂无账单"/>}}/>
  </Card>;
}

function ChannelBillView() {
  const [month, setMonth] = useState(previousMonth);
  const [items, setItems] = useState([]);
  const [totals, setTotals] = useState({byCurrency:{},usd:0});
  const [loading, setLoading] = useState(false);
  const sequence=useRef(0);
  const load = async () => {
    const id = ++sequence.current;
    setLoading(true); setItems([]); setTotals({byCurrency:{},usd:0});
    try { const result = await request('/api/channel/billing?month=' + month); if (id === sequence.current) {setItems(result.items || []);setTotals(result.totals||{byCurrency:{},usd:0});} }
    catch (error) { if (id === sequence.current) message.error('账单读取失败：' + error.message); }
    finally { if (id === sequence.current) setLoading(false); }
  };
  useEffect(() => { void load(); return () => {sequence.current++}; }, [month]);
  const currencySummary = Object.entries(totals.byCurrency || {}).map(([currency,value])=>currency+' '+amount(value)).join(' · ') || '—';
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>我的账单</Title><Text type="secondary">按分配给本渠道的域名展示月度结算金额</Text></div><Space><DatePicker picker="month" value={dayjs(month + '-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></Space></div>
    <Card loading={loading}><Statistic title="月度结算收入（USD）" value={items.length ? Number(totals.usd) : '—'} precision={2} prefix={items.length ? '$' : undefined}/><Text type="secondary">本币合计：{currencySummary}</Text></Card>
    <Alert type="info" showIcon message="账单按本渠道域名汇总。自动账单的印尼盾金额按所示参考汇率折算。实际到账以付款记录为准。"/>
    <BillDetailTable items={items} loading={loading} publisher month={month}/>
  </Space>;
}

function AdminBillView() {
  const [month, setMonth] = useState(previousMonth);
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
    { title:'账户流水', dataIndex:'gross', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.grossUsd)}</> },
    { title:'上游应结算', dataIndex:'upstream', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.upstreamUsd)}</> },
    { title:'上游结算比例', dataIndex:'upstreamPercent', align:'right', render:v=>`${Number(v||0)}%` },
    { title:'渠道应付', dataIndex:'links', align:'right', render:links=>usd((links||[]).reduce((total,row)=>total+Number(row.payoutUsd||0),0)) },
    { title:'平台利润', dataIndex:'retainedUsd', align:'right', render:usd },
    { title:'账单基准日 / 汇率', render:(_,row)=><Space direction="vertical" size={0}><Text>{row.settlementDate}</Text><Text type="secondary">1 USD = {row.fxRate} {row.currency}</Text>{row.fxDate && <Text type="secondary">ECB · {row.fxDate}</Text>}</Space> },
    { title:'域名数', dataIndex:'links', align:'right', render:links=>new Set((links||[]).map(link=>link.domain)).size },
  ];
  const channelPayoutTotal = bills.reduce((sum,bill)=>sum+(bill.links||[]).reduce((part,link)=>part+Number(link.payoutUsd||0),0),0);
  const grossTotal = bills.reduce((sum,bill)=>sum+Number(bill.grossUsd||0),0);
  const upstreamTotal = bills.reduce((sum,bill)=>sum+Number(bill.upstreamUsd||0),0);
  const platformProfitTotal = bills.reduce((sum,bill)=>sum+Number(bill.retainedUsd||0),0);
  const details = bills.flatMap(bill => (bill.links || []).map(link => ({
    ...link, billId:bill.id, currency:bill.currency, fxRate:bill.fxRate, fxDate:bill.fxDate,
    gamAccountName:bill.gamAccountName, networkCode:bill.networkCode, settlementDate:bill.settlementDate,
    siteGross:link.gross, siteUpstream:link.upstream,
    platformProfit:Number(link.upstream) - Number(link.payout),
  })));
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>账单中心</Title><Text type="secondary">按 GAM 月度收入自动生成账单</Text></div><Space><DatePicker picker="month" value={dayjs(month+'-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></Space></div>
    <div className="billing-summary">
      <Card><Statistic title="流水合计（USD）" prefix="$" value={grossTotal} precision={2}/></Card>
      <Card><Statistic title="上游应结算合计（USD）" prefix="$" value={upstreamTotal} precision={2}/></Card>
      <Card><Statistic title="渠道应付合计（USD）" prefix="$" value={channelPayoutTotal} precision={2}/></Card>
      <Card><Statistic title="平台利润合计（USD）" prefix="$" value={platformProfitTotal} precision={2}/></Card>
      <Card><Statistic title="GAM 账户账单数" value={bills.length}/></Card>
    </div>
    <Alert showIcon type="info" message="月末满两天后自动读取 GAM 整月收入，按每个数据日生效的规则分成。印尼盾按月末最新 ECB 参考汇率折算。实际到账以付款记录为准。"/>
    <BillDetailTable items={details} loading={loading} month={month}/>
    <Card title="GAM 账户结算汇总"><Table className="bill-table" rowKey="id" loading={loading} dataSource={bills} columns={columns} pagination={{pageSize:20,showSizeChanger:true}} locale={{emptyText:<Empty description="该月份暂无已生成账单"/>}}/></Card>
  </Space>;
}

export default function BillingCenter({publisher=false}) {
  return publisher ? <ChannelBillView/> : <AdminBillView/>;
}
