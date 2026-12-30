import { previousMonth } from './viewReads.js';
import React, { useEffect, useRef, useState } from 'react';
import {Hint,USD,ledgerLabels} from './LedgerCells.jsx';
import {billingState,movement} from './ledgerAmounts.js';
import {AccountLedger,BillBasis,LedgerValue, MonthTitle, ReconciliationControls} from './BillReconciliation.jsx';
import { Popconfirm, Alert, Button, Card, DatePicker, Empty, Form, Input, Modal, Select, Segmented, Space, Statistic, Tag, Tooltip, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import SettlementSheet from './SettlementSheet.jsx';
import BillSource from './BillSource.jsx';
import { CheckOutlined, FileTextOutlined, ReloadOutlined, SendOutlined, UploadOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import NumericSortHeader from './NumericSortHeader.jsx';
import { sessionJson } from './sessionFetch.js';
import { previewApiPath, previewUserId } from './channelPreview.js';
import { siteDomain } from './gam-unit-plan.mjs';
import './billingFilters.css';

const { Title, Text } = Typography;
import { money as usd, amount, finiteValue } from './formatAmounts.js';

const request = (path, options) => sessionJson(path, { cache:'no-store', ...options });

function BillFileAction({ label, accept = '.pdf,.png,.jpg,.jpeg', onUpload }) {
  const input = useRef(null);
  const [loading, setLoading] = useState(false);
  const choose = async event => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    setLoading(true);
    try { await onUpload(file); }
    catch (error) { message.error('文件上传失败：' + error.message); }
    finally { setLoading(false); }
  };
  return <>
    <input ref={input} type="file" accept={accept} onChange={choose} hidden/>
    <Button size="small" icon={<UploadOutlined/>} loading={loading} onClick={() => input.current?.click()}>{label}</Button>
  </>;
}

const billStatus = {
  pending_dispatch:['待下发','default'],
  pending_invoice:['待上传发票','blue'],
  pending_payment:['待付款','orange'],
  paid:['已付款','green'],
};

function BillStatus({ status }) {
  const [label, color] = billStatus[status] || ['待下发','default'];
  return <Tag color={color}>{label}</Tag>;
}

function BillDetailTable({ items, loading, month, period }) {
  const [mode,setMode]=useState('settlement');
  const [network,setNetwork]=useState();
  const networks=Array.from(new Set(items.map(row=>row.networkCode)),value=>({value,label:value}));
  const [sort, setSort] = useState({key:'netPayout', direction:'desc'});
  const [page, setPage] = useState(1);
  const [channelId, setChannelId] = useState();
  const [domainQuery, setDomainQuery] = useState('');
  const [domainMatch, setDomainMatch] = useState('contains');
  const channelOptions = Array.from(new Map(items.map(row => [row.channelId, row.channelName || String(row.channelId)])),
    ([value, label]) => ({value, label})).sort((a, b) => a.label.localeCompare(b.label));
  const terms = domainQuery.toLowerCase().split(/[,，;；\s]+/).filter(Boolean)
    .map(term => {
      const normalized = term.replace(/\.$/, '');
      return (/^https?:\/\//.test(normalized) && siteDomain(normalized)) || normalized;
    }).filter(Boolean);
  const visible = items.filter(row => {
    const domain = row.domain.toLowerCase();
    return (!network || row.networkCode===network) && (channelId === undefined || row.channelId === channelId) &&
      (!terms.length || terms.some(term => domainMatch === 'exact' ? domain === term : domain.includes(term)));
  });
  const filtered = !!network || channelId !== undefined || terms.length > 0;
  const subtotalByCurrency = new Map();
  const subtotalFields = {siteGross:'域名流水', siteUpstream:'上游分摊', payout:'渠道应付'};
  if (filtered) {
    for (const row of visible) {
      const totals = subtotalByCurrency.get(row.currency) || {siteGross:0, siteUpstream:0, payout:0};
      for (const key of Object.keys(subtotalFields)) totals[key] += Math.round(Number(row[key]) * 100);
      subtotalByCurrency.set(row.currency, totals);
    }
  }
  const resetPage = () => setPage(1);
  const usdEquivalent = (value, row) => Number(value) / Number(row.fxRate);
  const values = {
    siteGross: row => usdEquivalent(row.siteGross, row),
    siteUpstream: row => usdEquivalent(row.siteUpstream, row),
    sharePercent: row => Number(row.sharePercent),
    payout: row => Number(row.payoutUsd),
    platformProfit: row => usdEquivalent(row.platformProfit, row),
    fxRate: row => Number(row.fxRate),
    loss: row => movement(row.ledger).loss,
    netPayout: row => row.netPayout==null?null:usdEquivalent(row.netPayout,row),
  };
  const sorted = visible.sort((a, b) => {
    const left=values[sort.key](a),right=values[sort.key](b);
    if((left==null)!==(right==null))return left==null?1:-1;
    const delta = left-right;
    return (sort.direction === 'asc' ? delta : -delta) || a.domain.localeCompare(b.domain);
  });
  const sortable = (label, key, render, width = 145) => ({
    title:<NumericSortHeader label={label} hint={key==='loss'?<Hint field="loss" label={label}/>:null} direction={sort.key === key ? sort.direction : ''} onSort={direction => {
      setSort({key, direction});
      resetPage();
    }}/>, dataIndex:key, width, align:'right', className:'numeric-sort-column', render,
  });
  const moneyCell = (value, row, inUSD = usdEquivalent(value, row)) =>
    <Tooltip title={row.currency+' '+amount(value)+' · '+usd(inUSD)}>
      <strong tabIndex={0} className="bill-inline">{row.currency} {amount(value)}</strong>
    </Tooltip>;
  const columns = [
    { title:'域名', dataIndex:'domain', width:245, render:value => <Text strong className="bill-inline" ellipsis={{tooltip:value}} copyable>{value}</Text> },
    { title:'渠道', dataIndex:'channelName', width:165 },
    { title:'GAM 账户', width:137, render:(_, row) => <Tooltip title={row.gamAccountName}>{row.networkCode}</Tooltip> },
    ...(mode==='settlement'?[
      sortable('账单流水','siteGross',(value,row)=>moneyCell(value,row),170),
      sortable('渠道比例','sharePercent',value=>amount(value)+'%',110),
      sortable('核减前渠道应付','payout',(value,row)=>moneyCell(value,row,row.payoutUsd),170),
      sortable('分摊后渠道应付','netPayout',(value,row)=>value==null?(row.hasStatement?'待核对':row.locked?'无付款单记录':'待补录付款单'):moneyCell(value,row),175),
    ]:mode==='ledger'?[
      {title:<Hint label="对比口径" field="basis"/>,width:142,render:(_,row)=><BillBasis row={row} month={period}/>},
      ...['first','gain','loss','net','current'].map(key=>{
        const render=(_,row)=><>
          <LedgerValue ledger={row.ledger} field={key}/>
          {key==='current' && row.ledger && <>
            {Number(row.ledger.baselineOnly)>0&&<span className="ledger-sub">{row.ledger.days===row.ledger.baselineOnly?'仅有基准':'部分可比'}</span>}
            {row.ledger.observed!=null && Number(row.ledger.current)!==Number(row.ledger.observed)&&<div>关账后变动 <USD signed value={Number(row.ledger.observed)-Number(row.ledger.current)}/></div>}
          </>}
        </>;
        return key==='loss'?sortable(ledgerLabels.loss,key,render):{key,title:<Hint label={ledgerLabels[key]} field={key}/>,width:130,render};
      }),
    ]:[
    sortable('域名流水', 'siteGross', (value,row) => moneyCell(value,row)),
    sortable('上游分摊', 'siteUpstream', (value,row) => moneyCell(value,row)),
    sortable('渠道比例', 'sharePercent', value => `${Number(value)}%`, 110),
    sortable('渠道应付', 'payout', (value,row) => moneyCell(value,row,row.payoutUsd)),
    sortable('平台利润', 'platformProfit', (value,row) => moneyCell(value,row)),
    { title:'账单基准日', dataIndex:'settlementDate', width:110 },
    sortable('折算汇率', 'fxRate', (value,row) => <>{value}{row.fxDate && <><br/><Text type="secondary">ECB · {row.fxDate}</Text></>}</>, 118),
    ]),
  ];
  return <Card title={<MonthTitle title="域名结算明细" month={month}/>}>
    <Space wrap className="billing-workflow-note">
      <Select value={mode} style={{minWidth:200}} onChange={v=>{setMode(v);setSort({key:v==='settlement'?'netPayout':v==='ledger'?'loss':'payout',direction:'desc'});resetPage();}}
        options={[{label:'分摊后应付',value:'settlement'},{label:'日表快照变动',value:'ledger'},{label:'核减前分成明细',value:'source'}]}/>
      <Text type="secondary">{mode==='settlement'?'各域名应付按所属账号的付款单净额和分成权重分摊，不含跨月调整。':mode==='ledger'?'快照变动按美元显示。':'金额按美元等值排序'}</Text>
    </Space>
    <div className="billing-filter-panel">
      <div className="billing-filter-fields">
          <label className="report-filter-field"><span>GAM 账户</span>
            <Select allowClear showSearch aria-label="GAM 账户" placeholder="全部账号" options={networks} value={network}
              onChange={value=>{setNetwork(value);resetPage();}}/>
          </label>
          <label className="report-filter-field"><span>渠道</span>
            <Select aria-label="渠道" allowClear showSearch optionFilterProp="label"
              placeholder="全部渠道" value={channelId} options={channelOptions}
              onChange={value => { setChannelId(value); resetPage(); }}/>
          </label>
          <label className="report-filter-field"><span>匹配方式</span>
            <Select aria-label="域名匹配方式" value={domainMatch}
              options={[{value:'contains',label:'模糊匹配'}, {value:'exact',label:'精确匹配'}]}
              onChange={value => { setDomainMatch(value); resetPage(); }}/>
          </label>
          <label className="report-filter-field"><span>域名（可批量搜索）</span>
              <Input.TextArea aria-label="域名列表" placeholder="多个域名用逗号、空格或换行分隔"
                value={domainQuery} autoSize={{minRows:1, maxRows:3}} maxLength={4096}
                onChange={event => { setDomainQuery(event.target.value); resetPage(); }}/>
          </label>
          <Button disabled={!network && channelId === undefined && !domainQuery && domainMatch === 'contains'}
            onClick={() => { setNetwork(undefined); setChannelId(undefined); setDomainQuery(''); setDomainMatch('contains'); resetPage(); }}>重置</Button>
      </div>
      {mode==='source' && filtered && !loading && subtotalByCurrency.size > 0 && <Space direction="vertical" size={4}>
        <Text strong>筛选小计</Text>
        {Array.from(subtotalByCurrency, ([currency, totals]) => <Space key={currency} wrap size={[16, 4]}>
          <Text strong>{currency}</Text>
          {Object.entries(subtotalFields).map(([key, label]) => <Space key={key} size={6}>
            <Text type="secondary">{label}</Text><Text>{amount(totals[key] / 100)}</Text>
          </Space>)}
          <Space size={6}><Text type="secondary">平台利润</Text><Text>{amount((totals.siteUpstream - totals.payout) / 100)}</Text></Space>
        </Space>)}
      </Space>}
    </div>
    <Table className="bill-table" rowKey={row=>`${row.billId}:${row.domain}:${row.channelId ?? ''}`}
      loading={loading} dataSource={sorted} columns={columns}
      pagination={{current:page, defaultPageSize:20, showSizeChanger:true, onChange:setPage}}
      locale={{emptyText:<Empty description={filtered ? '没有符合筛选条件的域名账单' : '该月份暂无账单'}/>}}/>
  </Card>;
}

function ChannelBillView({month, setMonth}) {
  const [workflow, setWorkflow] = useState(null);
  const [failed,setFailed] = useState(false);
  const [loading, setLoading] = useState(true);
  const sequence=useRef(0);
  const pending = useRef(null);
  const load = async () => {
    const id = ++sequence.current;
    pending.current?.abort();
    const controller = new AbortController();
    pending.current = controller;
    const signal = controller.signal;
    setLoading(true); setWorkflow(null); setFailed(false);
    try { const result = await request('/api/channel/billing?month=' + month, {signal}); if (id === sequence.current) {setWorkflow(result.workflow || null);} }
    catch (error) { if (id === sequence.current) setFailed(true); }
    finally { if (id === sequence.current) setLoading(false); }
  };
  useEffect(() => { void load(); return () => { sequence.current++; pending.current?.abort(); }; }, [month]);
  const uploadInvoice = async file => {
    const body = new FormData(); body.append('file', file);
    await request(`/api/channel/billing/${month}/invoice`, {method:'POST', body});
    message.success('发票已上传');
    await load();
  };
  const fileUrl = kind => previewApiPath(`/api/channel/billing/${month}/files/${kind}`);
  const total = workflow?.status==='pending_dispatch' ? null : workflow?.amount;
  const readOnly = previewUserId() !== null;
  const billMonthLabel = dayjs(month+'-01').format('YYYY年M月');
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>我的账单</Title><Text type="secondary">账单月份：{billMonthLabel} · 查看已下发的月度账单</Text></div><Space><DatePicker picker="month" value={dayjs(month + '-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></Space></div>
    {failed?<Alert type="error" showIcon message="账单读取失败，请刷新重试"/>:<Card className="channel-payment-card" loading={loading}>
      <Statistic title="分成后结算金额" value={total ? total.currency+' '+amount(total.value) : workflow?'待下发':'暂无账单'}/>
      <div><Text type="secondary">数据报告为分成后预估收入。账单按下发时的结算金额显示，已计入适用的月结核减和跨月调整。</Text></div>
      {total && workflow?.amountUsd != null && <Text type="secondary">下发时汇率折算 USD {usd(workflow.amountUsd)}</Text>}
    </Card>}
    {workflow && <Card title="账单处理状态" extra={<BillStatus status={workflow.status}/>}>
      <Space wrap>
        {workflow?.status === 'pending_dispatch' && <Text type="secondary">账单已生成，等待运营下发后可查看金额并上传发票。</Text>}
        {workflow?.status === 'pending_invoice' && (readOnly ? <>
          <Button size="small" icon={<UploadOutlined/>} disabled>上传发票</Button>
          <Text type="secondary">只读预览。请由渠道账号登录后上传发票。</Text>
        </> : <>
          <Text>请上传本月发票。支持 PDF、PNG、JPG，单个文件最大 8 MB。</Text>
          <BillFileAction label="上传发票" onUpload={uploadInvoice}/>
        </>)}
        {workflow?.status === 'pending_payment' && <Text>发票已提交，等待付款。</Text>}
        {workflow?.status === 'paid' && <Text>账单已付款。</Text>}
        {workflow?.invoiceFileName && <Button icon={<FileTextOutlined/>} href={fileUrl('invoice')} target="_blank">查看发票</Button>}
        {workflow?.proofFileName && <Button icon={<FileTextOutlined/>} href={fileUrl('proof')} target="_blank">查看付款凭证</Button>}
        {workflow?.paidAt && <Text type="secondary">付款时间：{workflow.paidAt}</Text>}
      </Space>
    </Card>}
  </Space>;
}

const billingLinkStatuses = {
  awaiting_billing: ['待月结', 'blue'],
  no_revenue: ['暂无可结算收入', 'default'],
  unassigned: ['待分配', 'orange'],
  sync_inactive: ['自动同步未启用', 'default']
};

function CurrentBillingLinks({ refreshKey }) {
  const [inventory, setInventory] = useState(null);
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setFailed(false);
    request('/api/admin/billing/current-links', { signal: controller.signal })
      .then(data => { if (!controller.signal.aborted) setInventory(data); })
      .catch(() => { if (!controller.signal.aborted) setFailed(true); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [refreshKey]);
  const term = keyword.trim().toLowerCase();
  const links = (inventory?.items || []).filter(row =>
    [row.domain, row.accountName, row.networkCode, row.channelName]
      .some(value => String(value || '').toLowerCase().includes(term)));
  links.sort((a, b) => (b.updatedAt || '').localeCompare(a.updatedAt || '') || a.domain.localeCompare(b.domain));
  const columns = [
    { title: '域名', dataIndex: 'domain', width: 220, render: value => <Text strong>{value}</Text> },
    { title: 'GAM 账户', width: 180, render: (_, row) => <>{row.accountName}<br/><Text type="secondary">{row.networkCode}</Text></> },
    { title: '渠道', dataIndex: 'channelName', width: 130, render: value => value || '—' },
    { title: '入账状态', dataIndex: 'status', width: 135, render: value => {
      const [label, color] = billingLinkStatuses[value];
      return <Tag color={color}>{label}</Tag>;
    } }
  ];
  return <Card title={<><span>本月待入账链接</span>{inventory?.month && <Text type="secondary"> · {inventory.month}</Text>}</>}
    extra={inventory && <Text type="secondary">{links.length} / {inventory.items.length}</Text>}>
    <Space direction="vertical" size={12} style={{width:'100%'}}>
      <Text type="secondary">此处列出本月链接，结算以付款单核减和渠道分成结果为准。</Text>
      <Input aria-label="搜索账单链接" placeholder="搜索域名、GAM 账号或渠道" allowClear
        style={{width:'min(360px, 100%)'}} value={keyword}
        onChange={event => { setKeyword(event.target.value); setPage(1); }}/>
      {failed && <Alert showIcon type="warning" message="链接读取失败，请刷新重试"/>}
      <Table rowKey={row => row.networkCode + ':' + row.domain} size="small" loading={loading}
        columns={columns} dataSource={links}
        pagination={{current:page,pageSize:10,hideOnSinglePage:true,onChange:setPage}}/>
    </Space>
  </Card>;
}

function AdminBillView({month, setMonth, refreshLinks,linkRefresh}) {
  const [recon,setRecon]=useState(null);
  const reconcilePath='/api/admin/billing/reconciliation?month='+month;
  const [statementBill,setStatementBill]=useState(null);
  const [savingStatement,setSavingStatement]=useState(false);
  const [statementForm]=Form.useForm();
  const [bills, setBills] = useState([]);
  const [channelBills, setChannelBills] = useState([]);
  const [sourceBill,setSourceBill]=useState(null);
  const [section,setSection]=useState('sheet');
  const [before,setBefore]=useState(false);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const sequence = useRef(0);
  const pending = useRef(null);
  const load = async () => {
    const id = ++sequence.current;
    pending.current?.abort();
    const controller = new AbortController();
    pending.current = controller;
    const signal = controller.signal;
    setLoading(true); setLoadError(false);
    try {
      const [result, channelResult, ledgerResult] = await Promise.allSettled([
        request('/api/admin/billing?month=' + month, {signal}),
        request('/api/admin/billing/channels?month=' + month, {signal}), request(reconcilePath, {signal}),
      ]);
      if (id !== sequence.current) return;
      const valid=result=>result.status==='fulfilled' && Array.isArray(result.value?.items) &&
        result.value.items.every(row=>row && typeof row==='object');
      if(!valid(result)||!valid(channelResult)||!Array.isArray(ledgerResult.value?.accounts) ||
         ledgerResult.value.accounts.some(row=>!row || !row.networkCode || ['first','current','rollback','days','baselineOnly'].some(key=>finiteValue(row[key])==null)) ||
         typeof ledgerResult.value?.locked!=='boolean') {
        setLoadError(true);
        return;
      }
      setBills(result.value?.items || []);
      setChannelBills(channelResult.value?.items || []);
      setRecon(ledgerResult.value || null);
      setLoadError(false);
    } finally {
      if (id === sequence.current) setLoading(false);
    }
  };
  useEffect(() => { setBills([]);setChannelBills([]);setRecon(null);void load(); return () => { sequence.current++; pending.current?.abort(); }; }, [month]);

  const dispatchBill = async row => {
    try {
      await request(`/api/admin/billing/channels/${row.channelId}/dispatch?month=${row.month}`, {method:'POST'});
      message.success(`已下发给${row.channelName}`);
      await load();
    } catch (error) { message.error('下发失败：' + error.message); }
  };
  const markPaid = async row => {
    try {
      await request(`/api/admin/billing/channels/${row.channelId}/paid?month=${row.month}`, {method:'POST'});
      message.success('已更新为已付款');
      await load();
    } catch (error) { message.error('状态更新失败：' + error.message); }
  };
  const uploadProof = row => async file => {
    const body = new FormData(); body.append('file', file);
    await request(`/api/admin/billing/channels/${row.channelId}/proof?month=${row.month}`, {method:'POST', body});
    message.success('付款凭证已上传');
    await load();
  };
  const endDay=dayjs(month+'-01').daysInMonth();
  const monthlyLabel='1–'+endDay;
  const billMonthLabel=dayjs(month+'-01').format('YYYY年M月');
  const saveStatement=async values=>{
    setSavingStatement(true);
    try {
      await request('/api/admin/billing/'+statementBill.id+'/payment-statement',{method:'PUT',body:JSON.stringify(values)});
      setStatementBill(null);
      await load();
    } catch(error){message.error(error.message);}
    finally{setSavingStatement(false);}
  };
  const statementFields=[['gross','付款单收入'],['early','2–9'],['monthly',monthlyLabel]];
  const missingLabel=recon?.locked?'无付款单记录':'待补录付款单';
  const deductionCell=(row,key)=>{
    const entry=row.paymentStatement;
    if(!entry)return missingLabel;
    const rate=(Number(entry[key])*100/Number(entry.gross)).toFixed(4)+'%';
    return <Tooltip title={row.currency+' '+amount(entry[key])+' · '+rate}><strong tabIndex={0} className="bill-inline">{amount(entry[key])} · {rate}</strong></Tooltip>;
  };

  const columns = [
    { title:'GAM 账户', render:(_, row)=><Space direction="vertical" size={0}><Text strong>{row.gamAccountName}</Text><Text type="secondary">{row.networkCode}</Text></Space> },
    { title:'账单来源', render:(_, row)=>row.hasSource ? 'GAM 自动生成' : '历史账单' },
    { title:'账户流水', dataIndex:'gross', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.grossUsd)}</> },
    { title:'上游应结算', dataIndex:'upstream', align:'right', render:(v,r)=><>{r.currency} {amount(v)}<br/>{usd(r.upstreamUsd)}</> },
    { title:'上游结算比例', dataIndex:'upstreamPercent', align:'right', render:v=>`${Number(v||0)}%` },
    { title:'渠道应付', dataIndex:'links', align:'right', render:links=>usd((links||[]).reduce((total,row)=>total+Number(row.payoutUsd||0),0)) },
    { title:'平台利润', dataIndex:'retainedUsd', align:'right', render:usd },
    { title:'账单基准日 / 汇率', render:(_,row)=><Space direction="vertical" size={0}><Text>{row.settlementDate}</Text><Text type="secondary">1 USD = {row.fxRate} {row.currency}</Text>{row.fxDate && <Text type="secondary">ECB · {row.fxDate}</Text>}</Space> },
    { title:'域名数', dataIndex:'links', align:'right', render:links=>new Set((links||[]).map(link=>link.domain)).size },
  ];
  const workflowColumns = [
    {title:'账期',dataIndex:'month',width:110,render:value=>value ? dayjs(value+'-01').format('YYYY年M月') : '—'},
    {title:'渠道',dataIndex:'channelName',width:190},
    {title:'域名数',dataIndex:'domainCount',align:'right',width:90},
    {title:'下发总额',dataIndex:'amount',align:'right',render:(total,row)=><Space direction="vertical" size={0} style={{alignItems:'flex-end'}}>
      <Text>{total ? `${total.currency} ${amount(total.value)}` : '—'}</Text>
      {row.amountUsd != null && <Text type="secondary">
        {row.status === 'pending_dispatch' ? '预计 USD ' : '下发时 USD '}{usd(row.amountUsd)}
      </Text>}
      {Number(row.adjustmentUsd||0)!==0&&<Text type="secondary">含跨月调整 {usd(row.adjustmentUsd)}</Text>}
    </Space>},
    {title:'状态',dataIndex:'status',render:status=><BillStatus status={status}/>},
    {title:'发票',dataIndex:'invoiceFileName',width:210,render:(name,row)=>name?<Button className="bill-file-button" size="small" icon={<FileTextOutlined/>} href={`/api/admin/billing/channels/${row.channelId}/files/invoice?month=${month}`} target="_blank" title={name}>{name}</Button>:'—'},
    {title:'付款凭证',dataIndex:'proofFileName',width:210,render:(name,row)=>name?<Button className="bill-file-button" size="small" icon={<FileTextOutlined/>} href={`/api/admin/billing/channels/${row.channelId}/files/proof?month=${month}`} target="_blank" title={name}>{name}</Button>:'—'},
    {title:'操作',width:260,render:(_,row)=><Space className="bill-actions" wrap size={[6,6]}>
      {row.status==='pending_dispatch'&&row.canDispatch&&<Popconfirm title={<MonthTitle title="下发给渠道" month={billMonthLabel}/>} description={<>{row.channelName} · {row.amount?.currency} {amount(row.amount?.value)}<br/>{!recon?.locked && '首次下发会锁定整月，后续变动只能跨月调整。'}</>} onConfirm={()=>dispatchBill(row)}>
        <Button disabled={loading||!complete} size="small" type="primary" icon={<SendOutlined/>}>下发给渠道</Button></Popconfirm>}
      {row.status==='pending_dispatch'&&!row.canDispatch&&<Text type="secondary">{row.missingStatement?'待补录付款单':Number(row.amountUsd)<=0?'暂无可付余额':'不可下发'}</Text>}
      {row.status==='pending_invoice'&&<Text type="secondary">等待上传发票</Text>}
      {row.status==='pending_payment'&&<Button size="small" type="primary" icon={<CheckOutlined/>} onClick={()=>markPaid(row)}>标记已付款</Button>}
      {row.status==='pending_payment'&&row.invoiceFileName&&<Button size="small" icon={<FileTextOutlined/>} href={`/api/admin/billing/channels/${row.channelId}/files/invoice?month=${month}`} target="_blank">审核发票</Button>}
      {row.status==='pending_payment'||row.status==='paid'?<BillFileAction label={row.proofFileName?'更换凭证':'上传付款凭证'} onUpload={uploadProof(row)}/>:null}
    </Space>},
  ];
  const missingAccounts=recon?.accounts?.some(r=>Number(r.current)>0&&!bills.some(b=>b.networkCode===r.networkCode));
  const complete=!missingAccounts && !loadError && bills.length>0 && bills.every(bill=>bill.afterDeduction && bill.paymentStatement && Number(bill.fxRate)>0);
  const applied=(recon?.entries || []).filter(r=>r.applyMonth===month);
  const settledUSD=(fn,key)=>Math.round((bills.reduce((sum,bill)=>sum+fn(bill)/Number(bill.fxRate),0)+applied.reduce((sum,r)=>sum+Number(r[key]),0))*100)/100;
  const grossTotal=complete?settledUSD(bill=>Number(bill.paymentStatement.gross)-Number(bill.paymentStatement.monthly),'rawDiff'):null;
  const upstreamTotal=complete?settledUSD(bill=>Number(bill.afterDeduction.upstream),'upstreamDiff'):null;
  const channelPayoutTotal=complete && channelBills.every(row=>row.amountUsd!=null)?channelBills.reduce((sum,row)=>sum+Math.round(Number(row.amountUsd)*100),0)/100:null;
  const platformProfitTotal=channelPayoutTotal==null?null:upstreamTotal-channelPayoutTotal;
  const status=billingState({loading,loadError,bills,missingAccounts,locked:recon?.locked,ready:platformProfitTotal!=null,
    month,today:dayjs().format('YYYY-MM-DD')});
  const waiting={
    '待出账':'仅展示快照变动，预计次月 3 日起按账号时区自动拉取 GAM 月账单。',
    '尚未生成':'已到预计出账时间，尚未读取到月账单，请核对账号同步记录。',
    '部分出账':'部分有收入的账号尚未生成月账单，暂不可关账或下发。',
    '待补录付款单':'月账单已生成，录入付款单及核减后显示结算金额。',
    '待核对':'请核对付款单、汇率和渠道应付金额。',
    '已关账':'结算金额已锁定，后续变动单独列示。',
    '已出账':'已按付款单核减计算结算金额。',
  };
  const details = bills.flatMap(bill => (bill.links || []).map(link => ({
    ...link, billId:bill.id, currency:bill.currency, fxRate:bill.fxRate, fxDate:bill.fxDate,
    gamAccountName:bill.gamAccountName, networkCode:bill.networkCode, settlementDate:bill.settlementDate,
    siteGross:link.gross, siteUpstream:link.upstream, hasStatement:!!bill.paymentStatement,locked:recon?.locked,
    platformProfit:Number(link.upstream) - Number(link.payout),
  })));
  return <Space direction="vertical" size={10} className="page-stack billing-center">
    <div className="page-heading"><div><Title level={2}>账单中心</Title><Text type="secondary">先核对付款单，再按渠道分摊。顶部为应计金额，总表另列实际收付款。</Text></div><Space><DatePicker picker="month" value={dayjs(month+'-01')} onChange={value=>value&&setMonth(value.format('YYYY-MM'))} allowClear={false}/><Button icon={<ReloadOutlined/>} loading={loading} onClick={() => { load(); refreshLinks(); }}>刷新</Button></Space></div>
    {recon?.locked && bills.some(b=>!b.paymentStatement) && <Alert type="warning" showIcon message="历史账期已锁定，缺少付款单。保留已下发金额，不推算核减。"/>}
    {loadError ? <Alert showIcon type="error" message="账单读取失败，请刷新重试"/>:
      <Alert showIcon type={['部分出账','待核对','尚未生成'].includes(status)?'warning':'info'}
        message={<><strong>当前状态 · {status}</strong> {waiting[status]}</>}/>}
    {(!loading || bills.length > 0 || channelBills.length > 0) && !loadError && <><div className="billing-summary">
      {[['核减后流水（USD）',grossTotal],['核减后上游结算（USD）',upstreamTotal],['核减后渠道应付（USD）',channelPayoutTotal],['核减后平台留存（USD）',platformProfitTotal]].map(([title,value])=>
        <Card key={title}><Statistic title={title} value={value??status} formatter={()=>value==null?<span className="ledger-status">{complete||recon?.locked?'待核对':status}</span>:<USD value={value}/>}/></Card>)}
      <Card><Statistic title="GAM 账户账单数" value={bills.length} formatter={()=>bills.length||<span className="ledger-status">{status}</span>}/></Card>
    </div>
    <div className="billing-sections">
      <Segmented aria-label="账单分类" value={section} onChange={setSection} options={[
        {label:'结算总表',value:'sheet'}, {label:'账号对账',value:'accounts'}, {label:'域名明细',value:'domains'},
        {label:'渠道下发',value:'channels'}, {label:'快照与调账',value:'ledger'}, {label:'本月链接',value:'links'},
      ]}/>
      <span className="bill-progress"><span>已录付款单</span> <b>{bills.filter(b=>b.paymentStatement).length} / {bills.length}</b></span>
    </div>
    {section==='links' && <CurrentBillingLinks refreshKey={linkRefresh}/>}
    {section==='sheet' && bills.length>0 && <SettlementSheet key={month} bills={bills} channels={channelBills} month={month} reload={load} openAccounts={()=>setSection('accounts')}/>}
    {['accounts','sheet'].includes(section) && !bills.length && recon && <AccountLedger data={recon} month={billMonthLabel} period={month} bills={bills} loadError={loadError}/>}
    {section==='accounts' && bills.length>0 && <>
    <Card className="bill-payment-card" title={<MonthTitle title="付款单核减对账" month={billMonthLabel}/>}>
      <Text type="secondary" className="billing-workflow-note">付款单由运营按账号和账期录入。2–9 日核减仅供参考，结算只扣整月核减一次。</Text>
      <Table className="bill-table" rowKey="id" dataSource={bills} pagination={false} columns={[
        {title:'GAM 账户 · 币种',dataIndex:'networkCode',width:138,render:(v,row)=><Tooltip title={row.gamAccountName}><strong>{v} · {row.currency}</strong></Tooltip>},
        {title:'付款单收入',align:'right',render:(_,r)=>r.paymentStatement?amount(r.paymentStatement.gross):missingLabel},
        {title:'账单流水',align:'right',render:(_,r)=>amount(r.gross)},
        {title:'月报快照',width:98,render:(_,r)=>r.hasSource?<Button type="link" size="small" onClick={()=>setSourceBill(r)}>查看月报域名</Button>:<Text type="secondary">无月报快照</Text>},
        {title:'付款单减账单',align:'right',render:(_,r)=>r.paymentStatement?amount(Number(r.paymentStatement.gross)-Number(r.gross)):missingLabel},
        {title:<><span>核减额及比例</span> · 2–9</>,width:165,align:'right',render:(_,r)=>deductionCell(r,'early')},
        {title:<><span>核减额及比例</span> · {monthlyLabel}</>,width:180,align:'right',render:(_,r)=>deductionCell(r,'monthly')},
        {title:'付款单净收入',align:'right',render:(_,r)=>r.paymentStatement?amount(Number(r.paymentStatement.gross)-Number(r.paymentStatement.monthly)):missingLabel},
        {title:'操作',width:90,render:(_,r)=>recon?.locked?<Tag color="blue">已关账</Tag>:<Button type={r.paymentStatement?'default':'primary'} disabled={loading||loadError} size="small" onClick={()=>{statementForm.resetFields();statementForm.setFieldsValue(r.paymentStatement||{});setStatementBill(r);}}>{r.paymentStatement?'编辑核减':'录入核减'}</Button>}
      ]}/>
    </Card>
    <Card title={<MonthTitle title={before?'核减前分成明细':'核减后结算'} month={billMonthLabel}/>}
      extra={<Button size="small" onClick={()=>setBefore(v=>!v)}>{before?'查看核减后':'查看核减前'}</Button>}>
      {before?<Table className="bill-table" rowKey="id" loading={loading} dataSource={bills} columns={columns} pagination={false}/>:<>
      <Text type="secondary" className="billing-workflow-note">按付款单净收入和回退后的分成权重计算。跨月调整单独列示，已计入顶部汇总和下发总额。</Text>
      <Table className="bill-table" rowKey="id" dataSource={bills} pagination={false} columns={[
        {title:'GAM 账户',dataIndex:'networkCode',width:132,render:(v,row)=><Tooltip title={row.gamAccountName}><strong>{v}</strong></Tooltip>},
        {title:'付款单净收入',align:'right',render:(_,r)=>r.paymentStatement?r.currency+' '+amount(Number(r.paymentStatement.gross)-Number(r.paymentStatement.monthly)):missingLabel},
        ...[['核减后上游结算','upstream'],['核减后平台留存','retained'],['核减后渠道结算','channel']].map(([title,key])=>({
          title,key,align:'right',render:(_,row)=>row.afterDeduction ? <Text strong>{row.currency} {amount(row.afterDeduction[key])}</Text> : row.paymentStatement?'待核对':missingLabel
        }))
      ]}/>
      </>}
    </Card>
    </>}
    {section==='domains' && (
    <BillDetailTable period={month} items={details} loading={loading} month={billMonthLabel}/>
    )}
    {section==='channels' && (
    <Card title={<Space size={10}><span>渠道账单处理</span><Text type="secondary">{billMonthLabel}</Text></Space>}>
      <Text type="secondary" className="billing-workflow-note">渠道下发金额按付款单扣除当月核减后，先计算上游结算，再按渠道分成比例计算。</Text>
      <Table className="bill-table" rowKey={row=>`${row.channelId}:${row.month}`} loading={loading} dataSource={channelBills} columns={workflowColumns}
        pagination={{pageSize:20,showSizeChanger:true}} locale={{emptyText:<Empty description="该月份暂无可下发账单"/>}}/>
    </Card>
    )}
    {section==='ledger' && <>
    {recon&&<AccountLedger data={recon} month={billMonthLabel} period={month} bills={bills} loadError={loadError}/>}
    {recon&&!loadError&&<ReconciliationControls data={recon} details={details} month={month} label={billMonthLabel} complete={complete&&!loading}
      submit={async values=>{await request(reconcilePath,{method:'POST',body:JSON.stringify(values)});await load();}}/>}
    </>}
    {sourceBill && <BillSource key={sourceBill.id} bill={sourceBill} close={()=>setSourceBill(null)}/>}
    <Modal open={Boolean(statementBill)} title={<><span>录入核减</span> · {statementBill?.networkCode} · {month}</>}
      okText="保存" cancelText="取消" confirmLoading={savingStatement} onCancel={()=>setStatementBill(null)} onOk={()=>statementForm.submit()}>
      <p>请按付款单原币录入，核减额填正数。确认没有核减时填 0，未出账请暂缓录入。</p>
      <Form layout="vertical" form={statementForm} onFinish={saveStatement} preserve={false}>
        {statementFields.map(([key,label])=><Form.Item key={key} name={key} label={<><span>{key==='gross'?label:'核减金额'}</span> {key!=='gross'&&label} ({statementBill?.currency})</>}
          dependencies={key==='monthly'?['gross']:[]}
          rules={[{required:true},{pattern:/^\d{1,12}(\.\d{1,2})?$/},{validator:(_,value)=>{
            if(key==='gross' && Number(value)===0)return Promise.reject(new Error('收入须大于零'));
            if(key==='monthly' && Number(value)>Number(statementForm.getFieldValue('gross')))return Promise.reject(new Error('整月核减不能超过付款单收入'));
            return Promise.resolve();
          }}]}>
          <Input inputMode="decimal"/></Form.Item>)}
      </Form>
    </Modal>
    </>}
    {loading && bills.length === 0 && channelBills.length === 0 && <Card loading/>}
  </Space>;
}

export default function BillingCenter({publisher=false}) {
  const [month, setMonth] = useState(previousMonth);
  const [linkRefresh, setLinkRefresh] = useState(0);
  if (publisher) return <ChannelBillView key={month} month={month} setMonth={setMonth}/>;
  return <AdminBillView key={month} month={month} setMonth={setMonth} linkRefresh={linkRefresh} refreshLinks={() => setLinkRefresh(value => value + 1)}/>;
}
