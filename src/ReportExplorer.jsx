import React, { useEffect, useState } from 'react';
import { Alert, AutoComplete, Button, Card, Checkbox, Drawer, Input, InputNumber, Select, Space, Tag, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { BarChartOutlined, DownloadOutlined, FilterOutlined, ReloadOutlined } from '@ant-design/icons';
import { readCached, rememberRead } from './readCache.js';
import ReportDateFilter from './ReportDateFilter.jsx';
import DiagnosticReport from './DiagnosticReport.jsx';
import { gamPlacementLabel } from './gam-unit-plan.mjs';
import NumericSortHeader from './NumericSortHeader.jsx';
import { sessionFetch } from './sessionFetch.js';
import './reportLinks.css';

const { Title, Text } = Typography;
const dimensions = [
  ['date','日期'], ['hour','小时'], ['url','网站'], ['account','账号'],
  ['advertiser','广告主'], ['channel','渠道'], ['bd','BD'], ['country','国家/地区'],
  ['adUnit','广告单元'], ['adUnitId','广告单元 ID']
];
const coreMetrics = [
  ['requests','请求次数'], ['matchedRequests','匹配次数'], ['impressions','展示次数'],
  ['clicks','点击次数'], ['revenue','收入'], ['matchRate','匹配率'],
  ['impressionRate','展示率'], ['clickRate','点击率'], ['ecpm','eCPM'], ['adjustedEcpm','核减后 eCPM']
];
const adminMetrics = [
  ['upstreamRevenue','上游应结算金额'], ['grossProfit','平台留存'],
  ['channelRevenue','渠道结算'], ['upstreamSharePercent','上游比例'],
  ['channelSharePercent','渠道比例']
];
const reportMetrics = admin => admin
  ? [['revenue','原始流水'], ...adminMetrics.slice(0, 3),
      ...coreMetrics.filter(([key]) => key !== 'revenue'), ...adminMetrics.slice(3)]
  : coreMetrics;
const defaultMetrics = admin => admin
  ? ['revenue','upstreamRevenue','grossProfit','channelRevenue',
      'requests','impressions','clicks','ecpm','adjustedEcpm']
  : coreMetrics.map(([key]) => key);
import { money, number } from './formatAmounts.js';
const pct = value => Number(value || 0).toFixed(2) + '%';
const defaultFilters = { source:'rest', upstreamAccount:'', channelId:'', advertiser:'', bd:'',
  adUnit:'', adUnitId:'', domain:'', domainMatch:'contains', country:'', hour:'', minRequests:'',
  minRevenue:'', minMatchRate:'', minEcpm:'' };
const splitDomains = value => String(value || '').split(/[,，;；\s]+/).filter(Boolean);
const defaultDimensions = admin => admin ? ['url','account','channel'] : ['url'];
const reportMoney = value => Math.abs(Number(value)) > 0 && Math.abs(Number(value)) < 0.01
  ? '$' + Number(value).toFixed(6) : money(value);
const snapshotMoney = value => value == null ? '—' : reportMoney(value);
const syncTime = stamp => new Date(stamp.replace(' ','T')+'Z').toLocaleString('sv-SE',{timeZone:'Asia/Shanghai'}).slice(0,16);
const width = { date:115, hour:75, account:170, channel:140, advertiser:150, bd:130,
  url:240, country:90, adUnit:240, adUnitId:150 };

async function getJson(path, signal) {
  const response = await sessionFetch(path, { credentials:'include', signal });
  const data = await response.json().catch(() => ({}));
  if (!response.ok || data.ok === false) throw new Error(data.error || 'http_' + response.status);
  return data;
}
const ledgerSortKeys = ['firstRevenue','rollbackRevenue','dataStatus'];
const supportsLedger = (dims, filters) => !filters.adUnit && !filters.adUnitId && !filters.country && filters.hour==='' &&
  !dims.some(key=>['hour','country','adUnit','adUnitId'].includes(key));
function metricColumns(selected, admin, sort, onSort) {
  return selected.map(key => {
    const label = reportMetrics(admin).find(([id]) => id === key)?.[1] || key;
    const render = key.toLowerCase().includes('rate') || key.endsWith('Percent') ? pct
      : ['revenue','ecpm','grossProfit'].some(part => key.toLowerCase().includes(part.toLowerCase())) ? reportMoney : number;
    return { title:<NumericSortHeader label={label} direction={sort?.key === key ? sort.direction : ''}
      onSort={direction => onSort({ key, direction })}/>, dataIndex:key, width:125, align:'right',
      className:'numeric-sort-column report-detail-metric', render:value => <span className="report-metric-value">{value==null?'—':render(value)}</span> };
  });
}

export default function ReportExplorer({ range, setRange, admin, user }) {
  const [selectedDimensions, setSelectedDimensions] = useState(() => defaultDimensions(admin));
  const [selectedMetrics, setSelectedMetrics] = useState(() => defaultMetrics(admin));
  const [filters, setFilters] = useState(defaultFilters), [applied, setApplied] = useState(defaultFilters);
  const [options, setOptions] = useState({ accounts:[], channels:[], links:[] });
  const [summary,setSummary] = useState(null);
  const [refresh,setRefresh] = useState(0);
  const [linkPicker,setLinkPicker] = useState(false);
  const [includeHistory,setIncludeHistory]=useState(false);
  const endDate = range[1].format('YYYY-MM-DD');
  const accountFor = key => options.accounts.find(item => item.accountKey === key);
  const availableLinks = [...new Set(options.links.filter(item => !filters.upstreamAccount ||
    item.networkCode === accountFor(filters.upstreamAccount)?.networkCode).map(item=>item.domain))];
  const relevantAccounts = options.accounts.filter(a => a.networkCode && (!applied.upstreamAccount || a.accountKey===applied.upstreamAccount));
  const unitDetail = selectedDimensions.some(d=>d==='adUnit'||d==='adUnitId') || applied.adUnit || applied.adUnitId;
  const [unitOptions,setUnitOptions]=useState([]);
  const [unitLoading,setUnitLoading]=useState(false);
  const [unitError,setUnitError]=useState('');
  const [rows, setRows] = useState([]);
  const [total, setTotal] = useState(0);
  const [cachedRows, setCachedRows] = useState(false);
  const [page, setPage] = useState(1), [pageSize, setPageSize] = useState(50);
  const [sort, setSort] = useState(null), [dailySort, setDailySort] = useState(null);
  const [dailyRows, setDailyRows] = useState([]), [dailyTotal, setDailyTotal] = useState(0);
  const [dailyBreakdown, setDailyBreakdown] = useState('');
  const [dailyPage, setDailyPage] = useState(1), [dailyPageSize, setDailyPageSize] = useState(10);
  const [dailyLoading, setDailyLoading] = useState(false);
  const [dailyCached, setDailyCached] = useState(false);
  const [selectedDate, setSelectedDate] = useState(null);
  const [loading, setLoading] = useState(false), [error, setError] = useState('');
  const [filterOpen, setFilterOpen] = useState(false), [exporting, setExporting] = useState(false);
  const shownDimensions = dimensions.filter(([key]) => admin || !['channel','advertiser','bd','adUnitId'].includes(key));
  const dailyBreakdownOptions = [{value:'',label:'仅按日期'},
    ...shownDimensions.filter(([key]) => !['date','hour'].includes(key))
      .map(([value,label]) => ({value,label:'日期 + ' + label}))];
  const shownMetrics = reportMetrics(admin);
  const showLedger = supportsLedger(selectedDimensions,applied);
  const dailyLedger = supportsLedger([dailyBreakdown],applied);
  const sortParams=(order,ledger)=>order && (ledger || !ledgerSortKeys.includes(order.key))
    ? {sortBy:order.key,sortDir:order.direction} : {};
  useEffect(()=>{
    if(!showLedger && ledgerSortKeys.includes(sort?.key))setSort(null);
    if(!dailyLedger && ledgerSortKeys.includes(dailySort?.key))setDailySort(null);
  },[showLedger,dailyLedger,sort,dailySort]);
  const setFilter = (key, value) => setFilters(current => ({ ...current, [key]:value ?? '',
    ...(!admin && ['domain','domainMatch','source','upstreamAccount','country','hour'].includes(key)?{adUnit:''}:{}) }));
  const params = (dims, pageNumber, size, extra = {}) => new URLSearchParams({
    start:range[0].format('YYYY-MM-DD'), end:range[1].format('YYYY-MM-DD'),
    dimensions:dims.join(','), page:String(pageNumber), pageSize:String(size),
    ...(admin && !includeHistory ? {currentLinks:'1'} : {}),
    ...Object.fromEntries(Object.entries(applied).filter(([key,value]) =>
      String(value).trim() !== '' && (key !== 'domainMatch' || applied.domain.trim()))),
    ...extra
  });
  useEffect(() => {
    if (!admin) return;
    const controller=new AbortController();
    getJson('/api/admin/reports/filter-options?end='+endDate,controller.signal)
      .then(data => {if(!controller.signal.aborted)setOptions({ accounts:data.accounts || [], channels:data.channels || [],links:data.links||[] });})
      .catch(cause => {if(!controller.signal.aborted)message.error('筛选项加载失败：' + cause.message);});
    return ()=>controller.abort();
  }, [admin,endDate,refresh,linkPicker]);
  useEffect(()=>{
    // Visible tabs re-read the local report cache only. GAM runs on the server.
    const reload=()=>{if(!document.hidden)setRefresh(n=>n+1);};
    const timer=setInterval(reload,120000);
    document.addEventListener('visibilitychange',reload);
    return ()=>{clearInterval(timer);document.removeEventListener('visibilitychange',reload);};
  },[]);
  useEffect(()=>{
    if(admin)return;
    const controller=new AbortController();
    setUnitLoading(true);setUnitOptions([]);setUnitError('');
    const timer=setTimeout(()=>{
      const q=new URLSearchParams({start:range[0].format('YYYY-MM-DD'),end:range[1].format('YYYY-MM-DD'),
        domain:filters.domain,domainMatch:filters.domainMatch,source:filters.source,upstreamAccount:filters.upstreamAccount,country:filters.country,hour:filters.hour});
      getJson('/api/channel/reports/ad-units?'+q,controller.signal)
        .then(data=>{if(!controller.signal.aborted)setUnitOptions((data.items||[]).map(item=>({value:item.adUnit,label:item.adUnit})));})
        .catch(error=>{if(!controller.signal.aborted)setUnitError(error.message);})
        .finally(()=>{if(!controller.signal.aborted)setUnitLoading(false);});
    },250);
    return ()=>{clearTimeout(timer);controller.abort();};
  },[admin,range[0].valueOf(),range[1].valueOf(),filters.domain,filters.domainMatch,filters.source,filters.upstreamAccount,filters.country,filters.hour,refresh]);
  useEffect(() => {
    let active = true; const controller = new AbortController(); setLoading(true); setError('');
    const extra = selectedDate && selectedDimensions.includes('date')
      ? { drill:JSON.stringify({ date:selectedDate }) } : {};
    const path = '/api/reports?' + params(selectedDimensions,page,pageSize,{ ...extra, summary:'1',
      ...sortParams(sort,showLedger) });
    const saved = readCached(user, path);
    setSummary(saved?.data?.summary || null);
    setRows(saved?.data?.items || []); setTotal(saved?.data?.total || 0); setCachedRows(Boolean(saved));
    getJson(path, controller.signal)
      .then(data => { if (active) {
        if(page>1 && !data.items?.length){setPage(1);return;}
        rememberRead(user, path, data); setSummary(data.summary||null); setRows(data.items || []); setTotal(data.total || 0); setCachedRows(false); } })
      .catch(cause => { if (active) setError(cause.message); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [range[0].valueOf(),range[1].valueOf(),selectedDimensions.join(','),applied,page,pageSize,selectedDate,sort,refresh]);
  useEffect(() => {
    if (!selectedDimensions.includes('date')) { setDailyRows([]); setDailyTotal(0); setDailyCached(false); return; }
    let active = true; const controller = new AbortController(); setDailyLoading(true);
    const path = '/api/reports?' + params(['date', ...(dailyBreakdown ? [dailyBreakdown] : [])],dailyPage,dailyPageSize,
      sortParams(dailySort,dailyLedger));
    const saved = readCached(user, path);
    setDailyRows(saved?.data?.items || []); setDailyTotal(saved?.data?.total || 0); setDailyCached(Boolean(saved));
    getJson(path, controller.signal)
      .then(data => { if (active) {
        if (dailyPage > 1 && !(data.items || []).length) { setDailyPage(1); return; }
        rememberRead(user, path, data); setDailyRows(data.items || []);
        setDailyTotal(data.total || 0); setDailyCached(false);
      } })
      .catch(cause => { if (active) message.error('每日汇总加载失败：' + cause.message); })
      .finally(() => { if (active) setDailyLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [range[0].valueOf(),range[1].valueOf(),applied,dailyBreakdown,dailyPage,dailyPageSize,selectedDimensions.includes('date'),dailySort,refresh]);
  const search = () => {
    const domains = [...new Set(splitDomains(filters.domain).map(value => {
      try {return new URL(value.includes('://')?value:'https://'+value).hostname.toLowerCase().replace(/\.$/,'') || value;}
      catch {return value.toLowerCase();}
    }))];
    if (domains.length > 20 || domains.some(value => value.length > 253)) {
      message.error('最多搜索 20 个域名，每项不超过 253 个字符'); return;
    }
    setPage(1); setDailyPage(1); setSelectedDate(null);
    setApplied({ ...filters, domain:domains.join(',') }); setFilterOpen(false);setRefresh(n=>n+1);
  };
  const reset = () => { setIncludeHistory(false); setFilters(defaultFilters); setApplied(defaultFilters); setPage(1); setDailyPage(1); setSelectedDate(null);
    setSelectedDimensions(defaultDimensions(admin)); setSelectedMetrics(defaultMetrics(admin)); setSort(null); setDailySort(null); };
  const exportCsv = async () => {
    setExporting(true);
    try {
      const query = params(selectedDimensions,1,50000,{
        metrics:selectedMetrics.join(','), ledger:'1',
        ...(selectedDate && selectedDimensions.includes('date') ? {drill:JSON.stringify({date:selectedDate})} : {}),
        ...sortParams(sort,showLedger)
      });
      const response = await sessionFetch('/api/reports/export?' + query, { credentials:'include' });
      if (!response.ok) { const data = await response.json().catch(() => ({})); throw new Error(data.error || 'http_' + response.status); }
      const blob = await response.blob(), url = URL.createObjectURL(blob);
      const link = document.createElement('a'); link.href = url; link.download = 'adx-report.csv'; link.click();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
    } catch (cause) { message.error(cause.message); } finally { setExporting(false); }
  };
  const dimensionColumns = dims => dims.map(key => ({
    title:dimensions.find(([id]) => id === key)?.[1] || key, dataIndex:key, width:width[key], align:'left',
    render:(value,row) => value === null || value === undefined || value === '' ? '—'
      : key === 'adUnit' ? <Space size={8} wrap><span title={String(value)}>{gamPlacementLabel(value)}</span>{row.adUnitArchived && <Tag color="red" style={{fontWeight:700,color:'#fff',background:'#cf1322',borderColor:'#cf1322',paddingInline:8}}>已归档</Tag>}</Space>
      : key==='account' && admin && accountFor(value)?.networkCode
        ? <span className="report-account">{accountFor(value).name}<small>{accountFor(value).networkCode}</small></span> : String(value)
  }));
  const rollbackColumns = (enabled,order,onSort) => enabled ? [
    {title:admin?'首次流水':'首次收入',dataIndex:'firstRevenue',render:snapshotMoney},
    {title:'回退金额',dataIndex:'rollbackRevenue',render:(value,row)=><>
      <Text type={Number(value)>0?'danger':undefined} strong={Number(value)>0}>{snapshotMoney(value)}</Text>
      {Number(row.rollbackAlert)>0 && <Tag color="red">渠道日告警</Tag>}
    </>},
    {title:'数据状态',dataIndex:'dataStatus',render:(value,row)=><Tag color={value==='已关账'?'blue':value==='已核减'?'orange':'default'}>
      {value}{row.baselineIncomplete&&row.rollbackRevenue==null?' · 缺少基准':row.baselineIncomplete||Number(row.baselineOnly)>0?' · 部分可比':''}</Tag>},
  ].map(column=>({...column,className:'numeric-sort-column',align:'center',title:
    <NumericSortHeader label={column.title} direction={order?.key===column.dataIndex?order.direction:''}
      onSort={direction=>onSort({key:column.dataIndex,direction})}/> })) : [];
  const metrics = metricColumns(selectedMetrics,admin,sort,value => { setPage(1); setSort(value); });
  if (showLedger && selectedMetrics.includes('revenue')) {
    const current = metrics.find(column=>column.dataIndex==='revenue');
    current.title=<NumericSortHeader label={admin?'回退后原始流水':'回退后收入'} direction={sort?.key==='revenue'?sort.direction:''}
      onSort={direction=>{setPage(1);setSort({key:'revenue',direction});}}/>;
    current.render=(value,row)=><div><strong>{reportMoney(value)}</strong>
      {row.diffAmount!=null && <div className="report-delta">净变动 {snapshotMoney(row.diffAmount)}</div>}</div>;
  }
  const columns = [...dimensionColumns(selectedDimensions),...rollbackColumns(showLedger,sort,value=>{setPage(1);setSort(value);}),...metrics];
  const detailColumnWeight = column => column.dataIndex === 'url' ? 2.7 : ['adUnit','account'].includes(column.dataIndex) ? 1.7
    : ['dataStatus','adjustedEcpm','revenue'].includes(column.dataIndex) ? 1.45
    : ['adUnitId','advertiser','channel','bd','date'].includes(column.dataIndex) ? 1.15 : 1.2;
  const detailWeight = columns.reduce((total,column) => total + detailColumnWeight(column), 0);
  const detailColumns = columns.map(column => ({...column,
    align:'center',
    width:(detailColumnWeight(column) / detailWeight * 100) + '%',
  }));
  const dailyColumns = [{title:'日期',dataIndex:'date',width:130,fixed:'left'},
    ...dimensionColumns(dailyBreakdown ? [dailyBreakdown] : []),
    ...rollbackColumns(dailyLedger,dailySort,value=>{setDailyPage(1);setDailySort(value);}),
    ...metricColumns(selectedMetrics,admin,dailySort,value => { setDailyPage(1); setDailySort(value); })];
  return <Space direction="vertical" size={16} className="page-stack report-explorer">
    <div className="page-heading"><div><Title level={2}>数据报告</Title>
      <Text type="secondary">按多维度查询、分析 Ad Manager 原始收益数据</Text>{cachedRows && <Text type="secondary" style={{marginLeft:10}}>已显示缓存数据{loading ? '，正在更新' : ''}</Text>}</div>
      <Button icon={<ReloadOutlined/>} loading={loading} onClick={()=>setRefresh(n=>n+1)}>刷新</Button></div>
    {error && <Alert type="error" showIcon message="报表加载失败" description={error}/>}
    <Card className="report-query-card">
      <div className="report-query-grid">
        <label className="report-filter-field report-filter-date"><span>日期范围</span><ReportDateFilter value={range} onChange={value => {
          setPage(1); setDailyPage(1); setSelectedDate(null); setRange(value);
        }}/></label>
        <div className="report-filter-field"><div className="report-domain-title"><span>域名（可批量搜索）</span>{admin && <Button type="link" size="small" onClick={()=>setLinkPicker(v=>!v)}>{linkPicker?'批量输入':'选择链接'}</Button>}</div><Space.Compact block>
          <Select aria-label="域名匹配方式" value={filters.domainMatch} onChange={value => setFilter('domainMatch',value)}
            options={[{value:'contains',label:'模糊匹配'},{value:'exact',label:'精确匹配'}]} style={{width:112,flex:'none'}}/>
          {admin && linkPicker ? <Select mode="multiple" maxCount={20} maxTagCount={1} allowClear showSearch
            placeholder="搜索已登记的链接" aria-label="选择链接" style={{flex:1,minWidth:0}}
            options={availableLinks.map(value=>({value,label:value}))} value={splitDomains(filters.domain)}
            onChange={values=>setFilters(f=>({...f,domain:values.join(','),domainMatch:'exact'}))}/>
          : <Input.TextArea aria-label="域名列表" autoSize={{minRows:1,maxRows:3}} maxLength={4096}
            placeholder="多个域名用逗号、空格或换行分隔" value={filters.domain}
            onChange={event => setFilter('domain',event.target.value)}/>}
        </Space.Compact></div>
        {!admin && <label className="report-filter-field"><span>广告单元</span>
          <Select aria-label="广告单元筛选" allowClear showSearch optionFilterProp="label" placeholder="全部广告单元"
            loading={unitLoading} options={unitOptions} value={filters.adUnit||undefined} onChange={value=>setFilter('adUnit',value)}
            notFoundContent={unitError?<Text type="danger">广告单元筛选读取失败</Text>:undefined}/>
        </label>}
        {admin && <label className="report-filter-field"><span>账号</span><Select allowClear showSearch optionFilterProp="label"
          placeholder="全部账号" value={filters.upstreamAccount || undefined} onChange={value => setFilter('upstreamAccount',value)}
          options={options.accounts.map(item => ({ value:item.accountKey, label:item.name + '（' + (item.networkCode||item.accountKey) + '）' }))}/></label>}
        {admin && <label className="report-filter-field"><span>广告主</span><AutoComplete allowClear
          placeholder="全部广告主" value={filters.advertiser} onChange={value => setFilter('advertiser',value)}
          options={[...new Set(options.accounts.map(item => item.advertiser).filter(Boolean))].map(value => ({ value }))}/></label>}
        {admin && <label className="report-filter-field"><span>渠道</span><Select allowClear showSearch optionFilterProp="label"
          placeholder="全部渠道" value={filters.channelId || undefined} onChange={value => setFilter('channelId',value)}
          options={options.channels.map(item => ({ value:String(item.id), label:item.name }))}/></label>}
      </div>
      <div className="report-choice-row"><span className="report-choice-label">维度</span>
        <Checkbox.Group value={selectedDimensions} options={shownDimensions.map(([value,label]) => ({value,label}))}
          onChange={value => { if (value.length) {
            setPage(1); setDailyPage(1);
            if (!value.includes('date')) setSelectedDate(null);
            setSelectedDimensions(value.includes('date') ? ['date', ...value.filter(key => key !== 'date')] : value);
          } }}/></div>
      <div className="report-choice-row"><span className="report-choice-label">指标</span>
        <Checkbox.Group value={selectedMetrics} options={shownMetrics.map(([value,label]) => ({value,label}))}
          onChange={value => { if (!value.length) return; setSelectedMetrics(value);
            if (sort && !ledgerSortKeys.includes(sort.key) && !value.includes(sort.key)) setSort(null);
            if (dailySort && !ledgerSortKeys.includes(dailySort.key) && !value.includes(dailySort.key)) setDailySort(null);
          }}/></div>
      <div className="report-query-actions"><Button icon={<FilterOutlined/>} onClick={() => setFilterOpen(true)}>更多筛选</Button>
        {admin && <Checkbox checked={includeHistory} onChange={e=>{setIncludeHistory(e.target.checked);setPage(1);setDailyPage(1);setRefresh(n=>n+1);}}>包含旧账号未展示的请求</Checkbox>}
        <Button onClick={()=>{setPage(1);setSelectedDate(null);setSelectedDimensions(unitDetail ? defaultDimensions(admin) : admin ? ['url','account','adUnit','adUnitId'] : ['url','adUnit']);
          if(unitDetail){setFilters(f=>({...f,adUnit:'',adUnitId:''}));setApplied(f=>({...f,adUnit:'',adUnitId:''}));setDailyPage(1);}
        }}>{unitDetail?'网站汇总':'广告单元明细'}</Button>
        <span className="report-actions-spacer"/><Button onClick={reset}>重置</Button>
        <Button icon={<DownloadOutlined/>} loading={exporting} onClick={exportCsv}>导出 CSV</Button>
        <Button type="primary" icon={<BarChartOutlined/>} onClick={search}>查询收益</Button></div>
    </Card>
    {summary && <div className="report-totals">
      {[...(showLedger?[[admin?'首次流水':'首次收入',snapshotMoney(summary.firstRevenue)],['回退金额',snapshotMoney(summary.rollbackRevenue)],
          ['净变动',snapshotMoney(summary.diffAmount)],[admin?'回退后原始流水':'回退后收入',reportMoney(summary.revenue)]]:[[admin?'原始流水':'收入',reportMoney(summary.revenue)]]),
          ['请求次数',number(summary.requests)],['匹配次数',number(summary.matchedRequests)],
        ['展示次数',number(summary.impressions)],['匹配率',summary.requests?pct(100*summary.matchedRequests/summary.requests):'—']].map(([label,value])=>
        <div key={label}><span>{label}</span><strong>{value}</strong></div>)}
    </div>}
    {showLedger && <div className="recon-note">
      回退金额按数据日、账号、渠道和网站分别累计首次至当前的下降额。净变动含回升。{summary?.baselineIncomplete||Number(summary?.baselineOnly)>0?'部分数据缺少早期快照，仅统计可比记录。':''}
      {admin && <details><summary>数据来源与接口</summary>GET /api/reports · {applied.source==='rest'?'GAM REST v1':'GAM REST v1 与导入记录'} · USD<br/>
        POST networks/…/reports/…:run → GET networks/…/reports/…/results/…:fetchRows · AD_EXCHANGE_REVENUE<br/>
        付款单核减在账单中心单独核对。</details>}
    </div>}
    {selectedMetrics.includes('adjustedEcpm') && <div className="report-ecpm-note">
      <strong>核减后 eCPM</strong>
      <span>{admin?'回退后原始流水按各账号当月核减比例扣减，再除以展示次数并乘以 1,000。':'分成后收入按各账号当月核减比例扣减，再除以展示次数并乘以 1,000。'}</span>
      <span>缺少付款单或无展示时显示“—”。</span>
    </div>}
    <Card className="report-results-card" title="收益明细" extra={<Space><Text type="secondary">{range[0].format('YYYY-MM-DD')} 至 {range[1].format('YYYY-MM-DD')} · 共 {number(total)} 组</Text>
      {selectedDate && <Button size="small" onClick={() => { setPage(1); setSelectedDate(null); }}>全部日期</Button>}</Space>}>
      <Table size="small" rowKey={(row,index) => String(page) + '-' + index} loading={loading && !cachedRows} dataSource={rows}
        className="report-detail-table" tableLayout="fixed" columns={detailColumns} pagination={{ current:page, pageSize, total, showSizeChanger:true, pageSizeOptions:[20,50,100,200],
          onChange:(next,size) => { setPage(next); setPageSize(size); } }}
        locale={{emptyText:error?'报表加载失败':applied.domain && applied.source==='rest'
          ? '所选日期和筛选条件下暂无投放明细。新链接在 GAM 返回数据后自动显示。'
          : '所选日期范围内没有已同步的数据'}}/></Card>
    {selectedDimensions.includes('date') && <Card title="所选区间每日汇总"
      extra={<Space wrap><Text type="secondary">{range[0].format('YYYY-MM-DD')} 至 {range[1].format('YYYY-MM-DD')} · 共 {number(dailyTotal)} {dailyBreakdown ? '组' : '个有数据日期'}</Text>
        <Select aria-label="每日汇总分组维度" value={dailyBreakdown} options={dailyBreakdownOptions} style={{width:190}}
          onChange={value => { setDailyPage(1); setPage(1); setSelectedDate(null); setDailyBreakdown(value); }}/></Space>}>
      <Text type="secondary">默认按最新日期排序，数值列可点上下箭头排序；汇总列随上方“显示指标”变化。{dailyBreakdown ? '可在上方调整分组维度查看不同汇总。' : '点击日期可筛选下方表格，再点一次或选择“全部日期”恢复整个区间。'}</Text>
      <Table style={{marginTop:12}} size="small" rowKey={row => dailyBreakdown
        ? row.date + ':' + String(dailyBreakdown === 'channel' ? row.channelId : row[dailyBreakdown]) : row.date}
        loading={dailyLoading && !dailyCached} dataSource={dailyRows}
        className="report-detail-table" columns={dailyColumns}
        scroll={{x:'max-content'}} onRow={dailyBreakdown ? undefined : row => ({
          onClick:() => { setPage(1); setSelectedDate(current => current === row.date ? null : row.date); },
          style:{cursor:'pointer',background:selectedDate === row.date ? 'var(--report-accent-soft)' : undefined}
        })} pagination={{current:dailyPage,pageSize:dailyPageSize,total:dailyTotal,
          showSizeChanger:true,pageSizeOptions:['5','10','20','50'],
          showTotal:(count, span) => count ? span[0] + '-' + span[1] + ' / 共 ' + count + (dailyBreakdown ? ' 组' : ' 天') : '共 0 ' + (dailyBreakdown ? '组' : '天'),
          onChange:(next,size) => { setDailyPage(size === dailyPageSize ? next : 1); setDailyPageSize(size); }}}
        locale={{emptyText:'所选日期范围内没有已同步的数据'}}/>
    </Card>}
    {admin && <DiagnosticReport range={range} accounts={options.accounts}/>}
    <Drawer title="更多筛选" open={filterOpen} onClose={() => setFilterOpen(false)} width={420}
      extra={<Button type="primary" onClick={search}>应用筛选</Button>}>
      <Space direction="vertical" style={{width:'100%'}} size={14}>
        <label>数据来源<Select value={filters.source} onChange={value => setFilter('source',value)}
          options={[{value:'rest',label:'Google REST 实际同步'},{value:'all',label:'全部来源'}]} style={{width:'100%'}}/></label>
        {admin && <label>广告单元名称<Input value={filters.adUnit} onChange={event => setFilter('adUnit',event.target.value)}/></label>}
        {admin && <label>BD<Input value={filters.bd} onChange={event => setFilter('bd',event.target.value)}/></label>}
        {admin && <label>广告单元 ID<Input value={filters.adUnitId} onChange={event => setFilter('adUnitId',event.target.value)}/></label>}
        <label>国家代码<Input value={filters.country} onChange={event => setFilter('country',event.target.value)}/></label>
        <label>小时<InputNumber min={0} max={23} value={filters.hour === '' ? null : Number(filters.hour)}
          onChange={value => setFilter('hour',value)} style={{width:'100%'}}/></label>
        <label>最低请求数<InputNumber min={0} value={filters.minRequests === '' ? null : Number(filters.minRequests)}
          onChange={value => setFilter('minRequests',value)} style={{width:'100%'}}/></label>
        <label>最低收入（美元）<InputNumber min={0} value={filters.minRevenue === '' ? null : Number(filters.minRevenue)}
          onChange={value => setFilter('minRevenue',value)} style={{width:'100%'}}/></label>
        <label>最低匹配率（%）<InputNumber min={0} max={100} value={filters.minMatchRate === '' ? null : Number(filters.minMatchRate)}
          onChange={value => setFilter('minMatchRate',value)} style={{width:'100%'}}/></label>
        <label>最低 eCPM（美元）<InputNumber min={0} value={filters.minEcpm === '' ? null : Number(filters.minEcpm)}
          onChange={value => setFilter('minEcpm',value)} style={{width:'100%'}}/></label>
      </Space></Drawer>
  </Space>;
}
