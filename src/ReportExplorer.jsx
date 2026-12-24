import { AccountLabel } from './AccountLabel.jsx';
import React, { useEffect, useMemo, useState } from 'react';
import { Alert, AutoComplete, Button, Card, Checkbox, Drawer, Input, InputNumber, Select, Space, Tag, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { BarChartOutlined, DownloadOutlined, FilterOutlined, ReloadOutlined } from '@ant-design/icons';
import { readCached, rememberRead } from './readCache.js';
import useMobileLayout from './useMobileLayout.js';
import ReportDateFilter from './ReportDateFilter.jsx';
import { gamPlacementLabel } from './gam-unit-plan.mjs';
import NumericSortHeader from './NumericSortHeader.jsx';
import { sessionFetch, sessionJson, records } from './sessionFetch.js';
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
import { money, number, percent as pct, ratioPercent, finiteValue } from './formatAmounts.js';
const defaultFilters = { source:'rest', upstreamAccount:'', channelId:'', advertiser:'', bd:'',
  adUnit:'', adUnitId:'', domain:'', domainMatch:'contains', country:'', hour:'', minRequests:'',
  minRevenue:'', minMatchRate:'', minEcpm:'' };
const splitDomains = value => String(value || '').split(/[,，;；\s]+/).filter(Boolean);
const defaultDimensions = admin => admin ? ['url','account','channel'] : ['url'];
const reportMoney = value => {
  const n = finiteValue(value);
  return n !== null && n !== 0 && Math.abs(n) < 0.01 ? '$' + n.toFixed(6) : money(n);
};
// The URL is the query identity. A superseded response must never update a
// different page, sort order, preview, or date range.
function useReportPage(user, path, revision, page, setPage) {
  const [result, setResult] = useState(null);
  const scope = JSON.stringify([user?.id,user?.channelId,user?.role,user?.readOnlyPreview,path]);
  useEffect(() => {
    if (!path) { setResult(null); return; }
    const controller = new AbortController();
    const { signal } = controller;
    const saved = readCached(user, path)?.data;
    setResult({scope, data:saved, cached:Boolean(saved), loading:true});
    const timer = setTimeout(async () => {
      try {
        const data = await sessionJson(path, { signal });
        if (signal.aborted) return;
        if (!Object.hasOwn(data,'items') || !Number.isSafeInteger(data.total) || data.total < 0) {
          throw new Error('invalid_report_response');
        }
        const items = records(data.items);
        if (!items.length && page > 1) { setPage(1); return; }
        if (!items.length && data.total > 0) throw new Error('incomplete_report_response');
        rememberRead(user, path, data);
        setResult({scope,data});
      } catch (error) {
        if (!signal.aborted) setResult({scope,data:saved,cached:Boolean(saved),error:error.message});
      }
    }, 100);
    return () => { clearTimeout(timer); controller.abort(); };
  }, [scope, revision]);
  const current = result?.scope === scope ? result : {loading:Boolean(path)};
  return { rows:current.data?.items ?? [], total:current.data?.total ?? 0, summary:current.data?.summary,
    loading:!!current.loading, cached:!!current.cached, error:current.error };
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
      onSort={direction => onSort({ key, direction })}/>, dataIndex:key, width:125, align:'center',
      className:'numeric-sort-column report-detail-metric', render:value => <span className="report-metric-value">{value==null?'—':render(value)}</span> };
  });
}

// Preserve all selected fields. Stack adjacent cells only when the available
// card width would split numeric values. Each header retains its own sort.
function ReportTable({columns, ...props}) {
  const mobile = useMobileLayout();
  const [element,setElement] = useState(null);
  const [width,setWidth] = useState(0);
  useEffect(() => {
    if (!element || mobile || typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(([entry]) => setWidth(Math.floor(entry.contentRect.width)));
    observer.observe(element);
    return () => observer.disconnect();
  },[element,mobile]);
  const groups = [];
  const needed = columns.reduce((sum,column) => sum + column.width * 0.65, 0);
  const size = mobile || !width ? 1 : Math.ceil(needed / width);
  for (let i=0; i<columns.length;) {
    const first = columns[i];
    const group = [first];
    i++;
    while (group.length < size && i < columns.length &&
      Boolean(first.className?.includes('numeric-sort-column')) === Boolean(columns[i].className?.includes('numeric-sort-column'))) {
      group.push(columns[i++]);
    }
    if (group.length === 1) { groups.push(first); continue; }
    const stack = render => <div className="report-stack">{group.map(column =>
      <div key={column.dataIndex}>{render(column)}</div>)}</div>;
    groups.push({
      key:group.map(column=>column.dataIndex).join('-'),
      width:Math.max(...group.map(column=>column.width)),
      className:first.className, align:'center',
      title:stack(column=>column.title),
      render:(_,row)=>stack(column=>column.render ? column.render(row[column.dataIndex],row) : row[column.dataIndex])
    });
  }
  return <div ref={setElement}><Table {...props} columns={groups}/></div>;
}

export default function ReportExplorer({ range, setRange, admin, user }) {
  const [selectedDimensions, setSelectedDimensions] = useState(() => defaultDimensions(admin));
  const [selectedMetrics, setSelectedMetrics] = useState(() => defaultMetrics(admin));
  const [filters, setFilters] = useState(defaultFilters), [applied, setApplied] = useState(defaultFilters);
  const [options, setOptions] = useState({ accounts:[], channels:[], links:[] });
  const [refresh,setRefresh] = useState(0);
  const [linkPicker,setLinkPicker] = useState(false);
  const [includeHistory,setIncludeHistory]=useState(false);
  const startDate = range[0].format('YYYY-MM-DD');
  const endDate = range[1].format('YYYY-MM-DD');
  const byAccount = useMemo(() => new Map(options.accounts.map(item => [item.accountKey,item])), [options.accounts]);
  const accountFor = key => byAccount.get(key);
  const availableLinks = useMemo(() => {
    if (!linkPicker) return [];
    const network = byAccount.get(filters.upstreamAccount)?.networkCode;
    return [...new Set(options.links.filter(item => item.domain && (!filters.upstreamAccount ||
      item.networkCode === network)).map(item => item.domain))];
  }, [options.links, linkPicker, byAccount, filters.upstreamAccount]);
  const unitDetail = selectedDimensions.some(d=>d==='adUnit'||d==='adUnitId') || applied.adUnit || applied.adUnitId;
  const [unitOptions,setUnitOptions]=useState([]);
  const [unitLoading,setUnitLoading]=useState(false);
  const [unitError,setUnitError]=useState('');
  const [page, setPage] = useState(1), [pageSize, setPageSize] = useState(50);
  const [sort, setSort] = useState(null), [dailySort, setDailySort] = useState(null);
  const [dailyBreakdown, setDailyBreakdown] = useState('');
  const [dailyPage, setDailyPage] = useState(1), [dailyPageSize, setDailyPageSize] = useState(10);
  const [selectedDate, setSelectedDate] = useState(null);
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
    start:startDate, end:endDate,
    comparison:'t1', dimensions:dims.join(','), page:String(pageNumber), pageSize:String(size),
    ...(admin && !includeHistory ? {currentLinks:'1'} : {}),
    ...Object.fromEntries(Object.entries(applied).filter(([key,value]) =>
      String(value).trim() !== '' && (key !== 'domainMatch' || applied.domain.trim()))),
    ...extra
  });
  useEffect(() => {
    if (!admin) return;
    const controller=new AbortController();
    sessionJson('/api/admin/reports/filter-options?end='+endDate,{signal:controller.signal})
      .then(data => {if(!controller.signal.aborted)setOptions({ accounts:records(data.accounts), channels:records(data.channels),links:records(data.links) });})
      .catch(cause => {if(!controller.signal.aborted)message.error('筛选项加载失败：' + cause.message);});
    return ()=>controller.abort();
  }, [admin,endDate,refresh]);
  useEffect(()=>{
    // Visible tabs re-read the local report cache only. GAM runs on the server.
    let last = Date.now();
    const reload=()=>{
      if(document.hidden || Date.now()-last < 30000) return;
      last = Date.now();
      setRefresh(n=>n+1);
    };
    const timer=setInterval(reload,120000);
    document.addEventListener('visibilitychange',reload);
    return ()=>{clearInterval(timer);document.removeEventListener('visibilitychange',reload);};
  },[]);
  useEffect(()=>{
    if(admin)return;
    const controller=new AbortController();
    setUnitLoading(true);setUnitOptions([]);setUnitError('');
    const timer=setTimeout(()=>{
      const q=new URLSearchParams({start:startDate,end:endDate,
        domain:filters.domain,domainMatch:filters.domainMatch,source:filters.source,upstreamAccount:filters.upstreamAccount,country:filters.country,hour:filters.hour});
      sessionJson('/api/channel/reports/ad-units?'+q,{signal:controller.signal})
        .then(data=>{if(!controller.signal.aborted)setUnitOptions(records(data.items).filter(item=>item.adUnit).map(item=>({value:item.adUnit,label:item.adUnit})));})
        .catch(error=>{if(!controller.signal.aborted)setUnitError(error.message);})
        .finally(()=>{if(!controller.signal.aborted)setUnitLoading(false);});
    },250);
    return ()=>{clearTimeout(timer);controller.abort();};
  },[admin,startDate,endDate,filters.domain,filters.domainMatch,filters.source,filters.upstreamAccount,filters.country,filters.hour,refresh]);
  const showDaily = selectedDimensions.includes('date');
  const detailPath = '/api/reports?' + params(selectedDimensions,page,pageSize,{
    ...(selectedDate && showDaily ? {drill:JSON.stringify({date:selectedDate})} : {}),
    summary:'1', ...sortParams(sort,showLedger)
  });
  const dailyPath = showDaily ? '/api/reports?' + params(['date', ...(dailyBreakdown ? [dailyBreakdown] : [])],
    dailyPage,dailyPageSize,sortParams(dailySort,dailyLedger)) : '';
  const [queryRevision, setQueryRevision] = useState(0);
  const revision = refresh + queryRevision;
  const { rows,total,summary,loading,cached:cachedRows,error } = useReportPage(user,detailPath,revision,page,setPage);
  const daily = useReportPage(user,dailyPath,revision,dailyPage,setDailyPage);
  const { rows:dailyRows,total:dailyTotal,loading:dailyLoading,cached:dailyCached } = daily;
  const search = () => {
    const domains = [...new Set(splitDomains(filters.domain).map(value => {
      try {return new URL(value.includes('://')?value:'https://'+value).hostname.toLowerCase().replace(/\.$/,'') || value;}
      catch {return value.toLowerCase();}
    }))];
    if (domains.length > 20 || domains.some(value => value.length > 253)) {
      message.error('最多搜索 20 个域名，每项不超过 253 个字符'); return;
    }
    setPage(1); setDailyPage(1); setSelectedDate(null);
    setApplied({ ...filters, domain:domains.join(',') }); setFilterOpen(false);setQueryRevision(n=>n+1);
  };
  const reset = () => { setIncludeHistory(false); setFilters(defaultFilters); setApplied(defaultFilters); setPage(1); setDailyPage(1); setSelectedDate(null);
    setDailyBreakdown(''); setSelectedDimensions(defaultDimensions(admin)); setSelectedMetrics(defaultMetrics(admin)); setSort(null); setDailySort(null); };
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
    title:dimensions.find(([id]) => id === key)?.[1] || key, dataIndex:key, align:'center',
    className:'report-dimension',
    render:(value,row) => value === null || value === undefined || value === '' ? '—'
      : key === 'adUnit' ? <Space size={8} wrap><span title={String(value)}>{gamPlacementLabel(value)}</span>{row.adUnitArchived && <Tag color="red" style={{fontWeight:700,color:'#fff',background:'#cf1322',borderColor:'#cf1322',paddingInline:8}}>已归档</Tag>}</Space>
      : key==='account' && admin && accountFor(value)?.networkCode
        ? <span className="report-account"><AccountLabel value={accountFor(value).name || value}/><small>{accountFor(value).networkCode}</small></span> : String(value)
  }));
  const rollbackColumns = (enabled,order,onSort) => enabled ? [
    {title:admin?'次日基准':'次日基准收入',dataIndex:'firstRevenue',render:reportMoney},
    {title:'回退金额',dataIndex:'rollbackRevenue',render:(value,row)=><>
      <Text type={Number(value)>0?'danger':undefined} strong={Number(value)>0}>{reportMoney(value)}</Text>
      {Number(row.rollbackAlert)>0 && <Tag color="red">渠道日告警</Tag>}
    </>},
    {title:'数据状态',dataIndex:'dataStatus',render:(value,row)=><Tag color={value==='已关账'?'blue':value==='已核减'?'orange':'default'}>
      {value}{row.firstRevenue==null?<small>缺少基准</small>:row.rollbackRevenue==null?<small>待复查</small>:row.baselineIncomplete||Number(row.baselineOnly)>0?<small>部分可比</small>:null}</Tag>},
  ].map(column=>({...column,className:'numeric-sort-column',align:'center',title:
    <NumericSortHeader label={column.title} direction={order?.key===column.dataIndex?order.direction:''}
      onSort={direction=>onSort({key:column.dataIndex,direction})}/> })) : [];
  const metrics = metricColumns(selectedMetrics,admin,sort,value => { setPage(1); setSort(value); });
  if (showLedger && selectedMetrics.includes('revenue')) {
    const current = metrics.find(column=>column.dataIndex==='revenue');
    current.title=<NumericSortHeader label={admin?'回退后原始流水':'回退后收入'} direction={sort?.key==='revenue'?sort.direction:''}
      onSort={direction=>{setPage(1);setSort({key:'revenue',direction});}}/>;
    current.render=(value,row)=><div><strong>{reportMoney(value)}</strong>
      {row.diffAmount!=null && <div className="report-delta">净变动 {reportMoney(row.diffAmount)}</div>}</div>;
  }
  const columns = [...dimensionColumns(selectedDimensions),...rollbackColumns(showLedger,sort,value=>{setPage(1);setSort(value);}),...metrics];
  const detailColumnWeight = column => ['url','adUnit','account'].includes(column.dataIndex) ? 2.45
    : ['dataStatus','adjustedEcpm','revenue','channel','upstreamRevenue'].includes(column.dataIndex) ? 1.45
    : ['adUnitId','advertiser','bd','date'].includes(column.dataIndex) ? 1.15 : 1.2;
  const fitReport = list => list.map(column => ({...column, align:'center', width:100 * detailColumnWeight(column)}));
  const dailyColumns = [{title:'日期',dataIndex:'date',width:130,align:'center'},
    ...dimensionColumns(dailyBreakdown ? [dailyBreakdown] : []),
    ...rollbackColumns(dailyLedger,dailySort,value=>{setDailyPage(1);setDailySort(value);}),
    ...metricColumns(selectedMetrics,admin,dailySort,value => { setDailyPage(1); setDailySort(value); })];
  return <Space direction="vertical" size={12} className="page-stack report-explorer">
    <div className="page-heading"><div><Title level={2}>数据报告</Title>
      <Text type="secondary">{admin?'按多维度查询、分析 Ad Manager 原始收益数据':'按网站和广告单元查看分成后收入'}</Text>{cachedRows && <Text type="secondary" style={{marginLeft:10}}>已显示缓存数据{loading ? '，正在更新' : ''}</Text>}</div>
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
            placeholder="多个域名用逗号分隔" value={filters.domain}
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
        {admin && <Checkbox checked={includeHistory} onChange={e=>{setIncludeHistory(e.target.checked);setPage(1);setDailyPage(1);}}>包含旧账号未展示的请求</Checkbox>}
        <Button onClick={()=>{setPage(1);setSelectedDate(null);setSelectedDimensions(unitDetail ? defaultDimensions(admin) : admin ? ['url','account','adUnit','adUnitId'] : ['url','adUnit']);
          if(unitDetail){setFilters(f=>({...f,adUnit:'',adUnitId:''}));setApplied(f=>({...f,adUnit:'',adUnitId:''}));setDailyPage(1);}
        }}>{unitDetail?'网站汇总':'广告单元明细'}</Button>
        <span className="report-actions-spacer"/><Button onClick={reset}>重置</Button>
        <Button icon={<DownloadOutlined/>} loading={exporting} onClick={exportCsv}>导出 CSV</Button>
        <Button type="primary" icon={<BarChartOutlined/>} onClick={search}>查询收益</Button></div>
    </Card>
    {summary && <div className="report-totals">
      {[...(showLedger?[[admin?'次日基准':'次日基准收入',reportMoney(summary.firstRevenue)],['回退金额',reportMoney(summary.rollbackRevenue)],
          ['净变动',reportMoney(summary.diffAmount)],[admin?'回退后原始流水':'回退后收入',reportMoney(summary.revenue)]]:[[admin?'原始流水':'收入',reportMoney(summary.revenue)]]),
          ['请求次数',number(summary.requests)],['匹配次数',number(summary.matchedRequests)],
        ['展示次数',number(summary.impressions)],['匹配率',ratioPercent(summary.matchedRequests,summary.requests)]].map(([label,value])=>
        <div key={label}><span>{label}</span><strong>{value}</strong></div>)}
    </div>}
    <Card className="report-results-card" title="收益明细" extra={<Space wrap><Text type="secondary">{range[0].format('YYYY-MM-DD')} 至 {range[1].format('YYYY-MM-DD')} · 共 {number(total)} 组</Text>
      {selectedDate && <Button size="small" onClick={() => { setPage(1); setSelectedDate(null); }}>全部日期</Button>}</Space>}>
      <ReportTable size="small" rowKey={(row,index) => String(page) + '-' + index} loading={loading && !cachedRows} dataSource={rows}
        className="report-detail-table" tableLayout="fixed" columns={fitReport(columns)} pagination={{ current:page, pageSize, total, showSizeChanger:true, pageSizeOptions:[20,50,100,200],
          onChange:(next,size) => { setPage(size === pageSize ? next : 1); setPageSize(size); } }}
        locale={{emptyText:error?'报表加载失败':applied.domain && applied.source==='rest'
          ? '所选日期和筛选条件下暂无投放明细。新链接在 GAM 返回数据后自动显示。'
          : '所选日期范围内没有已同步的数据'}}/></Card>
    {selectedDimensions.includes('date') && <Card title="所选区间每日汇总"
      extra={<Space wrap><Text type="secondary">{range[0].format('YYYY-MM-DD')} 至 {range[1].format('YYYY-MM-DD')} · 共 {number(dailyTotal)} {dailyBreakdown ? '组' : '个有数据日期'}</Text>
        <Select aria-label="每日汇总分组维度" value={dailyBreakdown} options={dailyBreakdownOptions} style={{width:190}}
          onChange={value => { setDailyPage(1); setPage(1); setSelectedDate(null); setDailyBreakdown(value); }}/></Space>}>
      {daily.error && <Alert type="error" showIcon message="每日汇总加载失败" description={daily.error}/>}
      {dailyCached && <Text type="secondary">{dailyLoading?'已显示缓存，正在更新':'已显示缓存数据'}</Text>}
      {!dailyBreakdown && <Text type="secondary">点击日期筛选上方明细，再次点击恢复全部日期。</Text>}
      <ReportTable style={{marginTop:12}} size="small" rowKey={row => dailyBreakdown
        ? row.date + ':' + String(dailyBreakdown === 'channel' ? row.channelId : row[dailyBreakdown]) : row.date}
        loading={dailyLoading && !dailyCached} dataSource={dailyRows}
        className="report-detail-table" columns={fitReport(dailyColumns)}
        onRow={dailyBreakdown ? undefined : row => ({
          onClick:() => { setPage(1); setSelectedDate(current => current === row.date ? null : row.date); },
          style:{cursor:'pointer',background:selectedDate === row.date ? 'var(--report-accent-soft)' : undefined}
        })} pagination={{current:dailyPage,pageSize:dailyPageSize,total:dailyTotal,
          showSizeChanger:true,pageSizeOptions:['5','10','20','50'],
          showTotal:(count, span) => count ? span[0] + '-' + span[1] + ' / 共 ' + count + (dailyBreakdown ? ' 组' : ' 天') : '共 0 ' + (dailyBreakdown ? '组' : '天'),
          onChange:(next,size) => { setDailyPage(size === dailyPageSize ? next : 1); setDailyPageSize(size); }}}
        locale={{emptyText:daily.error?'每日汇总加载失败':'所选日期范围内没有已同步的数据'}}/>
    </Card>}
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
