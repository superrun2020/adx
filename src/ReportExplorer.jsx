import {Hint,USD,ReportBasis,ledgerLabels} from './LedgerCells.jsx';
import { defaultDimensions, reportParams } from './viewReads.js';
import React, { useEffect, useMemo, useState } from 'react';
import { Alert, AutoComplete, Button, Card, Checkbox, Drawer, Input, InputNumber, Select, Space, Table, Tag, Tooltip, Typography, message } from 'antd';
import { BarChartOutlined, DownloadOutlined, FilterOutlined, ReloadOutlined } from '@ant-design/icons';
import { readCached, rememberRead } from './readCache.js';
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
const trafficMetrics = [
  ['requests','请求次数'], ['matchedRequests','匹配次数'], ['impressions','展示次数'],
  ['clicks','点击次数'], ['matchRate','匹配率'], ['impressionRate','展示率'], ['clickRate','点击率']
];
const allocationMetrics = [
  ['upstreamRevenue','上游预估应付'], ['grossProfit','预估平台留存'], ['channelRevenue','渠道预估应付'],
  ['upstreamSharePercent','上游比例'], ['channelSharePercent','渠道比例'], ['adjustedEcpm','分摊参考 eCPM']
];
const baseMetrics = admin => [
  ['revenue',admin?'报表流水':'收入'], ['ecpm','eCPM'], ...trafficMetrics
];
const reportMetrics = admin => [...baseMetrics(admin), ...(admin ? allocationMetrics : [])];
const defaultMetrics = admin => admin
  ? ['revenue','ecpm','requests','impressions','clicks','matchRate']
  : baseMetrics(false).map(([key])=>key);
const allocationStatus = {no_impressions:'无展示',partial:'部分缺单',missing:'待补录付款单',estimated:'预估',unmatched:'无法匹配账号'};
import { number, percent as pct } from './formatAmounts.js';
const defaultFilters = { source:'rest', upstreamAccount:'', channelId:'', advertiser:'', bd:'',
  adUnit:'', adUnitId:'', domain:'', domainMatch:'contains', country:'', hour:'', minRequests:'',
  minRevenue:'', minMatchRate:'', minEcpm:'' };
const splitDomains = value => String(value || '').split(/[,，;；\s]+/).filter(Boolean);
const reportMoney = value => <USD value={value}/>;
// The URL is the query identity. A superseded response must never update a
// different page, sort order, preview, or date range.
function useReportPage(user, path, revision, page, setPage) {
  const [result, setResult] = useState(null);
  const scope = JSON.stringify([user?.id,user?.channelId,user?.role,user?.readOnlyPreview,path]);
  useEffect(() => {
    if (!path) { setResult(null); return; }
    const controller = new AbortController();
    const { signal } = controller;
    const cachePath = '/ui/report-basis-v3' + path;
    const saved = readCached(user, cachePath)?.data;
    setResult({scope, data:saved, cached:Boolean(saved), loading:true});
    const load = async () => {
      try {
        const data = await sessionJson(path, { signal });
        if (signal.aborted) return;
        if (!Object.hasOwn(data,'items') || !Number.isSafeInteger(data.total) || data.total < 0) {
          throw new Error('invalid_report_response');
        }
        const items = records(data.items);
        if (!items.length && page > 1) { setPage(1); return; }
        if (!items.length && data.total > 0) throw new Error('incomplete_report_response');
        rememberRead(user, cachePath, data);
        setResult({scope,data});
      } catch (error) {
        if (!signal.aborted) setResult({scope,data:saved,cached:Boolean(saved),error:error.message});
      }
    };
    void load();
    return () => controller.abort();
  }, [scope, revision]);
  const current = result?.scope === scope ? result : {loading:Boolean(path)};
  return { rows:current.data?.items ?? [], total:current.data?.total ?? 0,
    loading:!!current.loading, cached:!!current.cached, error:current.error };
}

const ledgerSortKeys = ['firstRevenue','rollbackRevenue','recoveryRevenue','diffAmount','dataStatus'];
const supportsLedger = (dims, filters) => !filters.adUnit && !filters.adUnitId && !filters.country && filters.hour==='' &&
  !dims.some(key=>['hour','country','adUnit','adUnitId'].includes(key));
function metricColumns(selected, admin, sort, onSort) {
  return selected.map(key => {
    const label = reportMetrics(admin).find(([id]) => id === key)?.[1] || key;
    const render = key.toLowerCase().includes('rate') || key.endsWith('Percent') ? pct
      : ['revenue','ecpm','grossProfit'].some(part => key.toLowerCase().includes(part.toLowerCase())) ? reportMoney : number;
    return { title:<NumericSortHeader label={label} direction={sort?.key === key ? sort.direction : ''}
      onSort={direction => onSort({ key, direction })}/>, dataIndex:key, align:'center',
      className:'numeric-sort-column report-detail-metric', render:(value,row) => {
        if(key==='adjustedEcpm' && value==null)return <Text type="secondary">{allocationStatus[row.allocationStatus]||'待核对'}</Text>;
        if(admin && key==='adjustedEcpm' && row.allocationStatus==='estimated')
          return <span className="report-inline">{render(value)}<Tag>{allocationStatus.estimated}</Tag></span>;
        return <span className="report-metric-value">{value==null?'—':render(value)}</span>;
      } };
  });
}

import {snapshotDays} from './ledgerAmounts.js';
import {reportColumnGroups} from './reportColumns.js';
function ReportTable({columns,...props}) {
  const frame=React.useRef(null);
  const [width,setWidth]=useState(0);
  React.useLayoutEffect(()=>{
    const el=frame.current;
    const resize=()=>{
      setWidth(el.clientWidth);
      el.style.setProperty('--report-offset',(document.querySelector('.app-shell .ant-layout-header')?.offsetHeight||0)+'px');
    };
    const observer=new ResizeObserver(resize);
    observer.observe(el);
    const filters=el.closest('.report-explorer')?.querySelector('.report-query-card');
    if(filters)observer.observe(filters);
    window.addEventListener('resize',resize);
    resize();
    return ()=>{observer.disconnect();window.removeEventListener('resize',resize);};
  },[]);
  const [group,setGroup]=useState(0);
  const layout=columns.map(c=>c.dataIndex).join(',');
  React.useLayoutEffect(()=>setGroup(0),[layout]);
  React.useLayoutEffect(()=>{
    const el=frame.current;
    if(el.getBoundingClientRect().top<0)el.scrollIntoView({block:'start'});
  },[props.pagination?.current,props.pagination?.pageSize]);
  const groups=reportColumnGroups(columns,width);
  const active=Math.min(group,groups.length-1);
  return <div className="report-frame" ref={frame}>
    {groups.length>1 && <div className="report-column-groups">
      <span>显示列组</span>
      {groups.map((fields,i)=><Tooltip key={i} title={fields.map(c=>c.title?.props?.label||c.title).join(' · ')}>
        <Button size="small" type={active===i?'primary':'default'} aria-pressed={active===i}
          onClick={()=>setGroup(i)}>{i+1}</Button>
      </Tooltip>)}
      <Text type="secondary">导出包含全部已选列</Text>
    </div>}
    <Table {...props} tableLayout="fixed" columns={groups[active]}/>
  </div>;
}

function DimensionValue({value,detail,kind}) {
  const label=String(value);
  return <Tooltip title={detail || label} trigger={['hover','focus','click']}>
    <span className={'report-label report-'+kind} tabIndex={0}>{label}</span>
  </Tooltip>;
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
  const [baseline,setBaseline]=useState(1);
  const [collapsed,setCollapsed]=useState(false);
  const [compare,setCompare] = useState(false);
  const selectMetrics = (choices,options) => {
    const keys = new Set(options.map(([key])=>key));
    const next = reportMetrics(admin).map(([key])=>key).filter(key=>keys.has(key)?choices.includes(key):selectedMetrics.includes(key));
    if (!next.some(key=>baseMetrics(admin).some(([id])=>id===key)))return;
    setSelectedMetrics(next);
    if(sort && !ledgerSortKeys.includes(sort.key) && !next.includes(sort.key))setSort(null);
    if(dailySort && !ledgerSortKeys.includes(dailySort.key) && !next.includes(dailySort.key))setDailySort(null);
  };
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
  const params = (dims, pageNumber, size, extra = {}) =>
    reportParams(admin,startDate,endDate,dims,pageNumber,size,includeHistory,applied,compare && supportsLedger(dims,applied)?{...extra,baselineDay:baseline}:extra);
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
    },filters.domain || filters.country ? 200 : 0);
    return ()=>{clearTimeout(timer);controller.abort();};
  },[admin,startDate,endDate,filters.domain,filters.domainMatch,filters.source,filters.upstreamAccount,filters.country,filters.hour,refresh]);
  const showDaily = selectedDimensions.includes('date');
  const detailPath = '/api/reports?' + params(selectedDimensions,page,pageSize,{
    ...(selectedDate && showDaily ? {drill:JSON.stringify({date:selectedDate})} : {}),
    ...sortParams(sort,showLedger)
  });
  const dailyPath = showDaily ? '/api/reports?' + params(['date', ...(dailyBreakdown ? [dailyBreakdown] : [])],
    dailyPage,dailyPageSize,sortParams(dailySort,dailyLedger)) : '';
  const [queryRevision, setQueryRevision] = useState(0);
  const revision = refresh + queryRevision;
  const { rows,total,loading,cached:cachedRows,error } = useReportPage(user,detailPath,revision,page,setPage);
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
    setBaseline(1);setCompare(false); setDailyBreakdown(''); setSelectedDimensions(defaultDimensions(admin)); setSelectedMetrics(defaultMetrics(admin)); setSort(null); setDailySort(null); };
  const exportCsv = async () => {
    setExporting(true);
    try {
      const query = params(selectedDimensions,1,50000,{
        metrics:selectedMetrics.join(','), ledger:compare && showLedger?'1':'0',breakdown:'1',basis:admin?'1':'0',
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
    render:(value,row) => {
      if(value==null || value==='')return '—';
      if(key==='adUnit')return <span className="report-inline">
        <DimensionValue kind={key} value={gamPlacementLabel(value)} detail={String(value)}/>
        {row.adUnitArchived && <Tag color="#cf1322">已归档</Tag>}
      </span>;
      if(key==='account' && admin){
        const account=accountFor(value);
        const name=account?.name || value;
        return <DimensionValue kind={key} value={name} detail={account?.networkCode?name+' · '+account.networkCode:undefined}/>;
      }
      return <DimensionValue kind={key} value={value}/>;
    }
  }));
  const ledgerColumns = (enabled,order,onSort) => {
    const metrics=metricColumns(selectedMetrics,admin,order,onSort);
    if(!enabled)return metrics;
    // The API orders the magnitude of a rollback, the visible column is negative.
    const directionFor=(key,dir)=>key==='rollbackRevenue'?(dir==='asc'?'desc':'asc'):dir;
    const sortable = (dataIndex,label,field,render) => ({
      dataIndex,render,align:'center',className:'numeric-sort-column',
      title:<NumericSortHeader label={label} hint={admin && field?<Hint label={label} field={field} baseline={baseline} report/>:null}
        direction={order?.key===dataIndex?directionFor(dataIndex,order.direction):''}
        onSort={direction=>onSort({key:dataIndex,direction:directionFor(dataIndex,direction)})}/>
    });
    const waiting=row=>row.firstRevenue==null?'缺少基准':'待复查';
    const current=metrics.find(c=>c.dataIndex==='revenue');
    if(current)Object.assign(current,sortable('revenue',admin?'报表流水':'收入','current',
      value=><USD value={value} strong/>));
    const status=sortable('dataStatus','数据状态',null,(value,row)=><span className="report-inline">
      <Tag color={value==='已关账'?'blue':value==='有回退'?'orange':'default'}>{value}</Tag>
      {compare && <ReportBasis row={row} admin={admin}/>}
    </span>);
    if(!compare)return admin ? [status,...metrics] : metrics;
    status.compare=true;
    return [
      ...(admin ? [status] : []),
      sortable('firstRevenue',admin?ledgerLabels.first:'期初快照收入','first',v=><USD value={v} empty="缺少基准"/>),
      sortable('recoveryRevenue',ledgerLabels.gain,'gain',(v,row)=><USD signed value={row.firstRevenue==null?null:v} empty={waiting(row)}/>),
      sortable('rollbackRevenue','快照回退','loss',(v,row)=><span className="report-inline">
        <USD signed value={row.firstRevenue==null||v==null?null:-Math.abs(v)} empty={waiting(row)}/>
        {Number(row.rollbackAlert)>0 && <Tag color="red">渠道日告警</Tag>}
      </span>),
      sortable('diffAmount',ledgerLabels.net,'net',(v,row)=><USD signed value={row.firstRevenue==null?null:v} empty={waiting(row)}/>),
      ...metrics
    ];
  };
  const columns = [...dimensionColumns(selectedDimensions),...ledgerColumns(showLedger,sort,value=>{setPage(1);setSort(value);})];
  const dailyColumns = [{title:'日期',dataIndex:'date',align:'center'},
    ...dimensionColumns(dailyBreakdown ? [dailyBreakdown] : []),
    ...ledgerColumns(dailyLedger,dailySort,value=>{setDailyPage(1);setDailySort(value);})];
  return <Space direction="vertical" size={12} className="page-stack report-explorer">
    <div className="page-heading"><div><Title level={2}>数据报告</Title>
      <Text type="secondary">{admin?'报表流水为同步或导入的预估收入。月结核减以账单中心的付款单为准。':'仅显示已分配链接的收入，结算金额以已下发账单为准。'}</Text>{cachedRows && <Text type="secondary" style={{marginLeft:10}}>已显示缓存数据{loading ? '，正在更新' : ''}</Text>}</div>
      <Space><Button onClick={()=>setCollapsed(!collapsed)}>{collapsed?'展开筛选':'收起筛选'}</Button><Button icon={<ReloadOutlined/>} loading={loading} onClick={()=>setRefresh(n=>n+1)}>刷新</Button></Space></div>
    {error && <Alert type="error" showIcon message="报表加载失败" description={error}/>}
    <Card className="report-query-card" style={{display:collapsed?"none":undefined}}>
      <div className={'report-query-grid'+(admin?'':' report-channel-filters')}>
        <label className="report-filter-field report-filter-date"><span>日期范围</span><ReportDateFilter value={range} onChange={value => {
          setPage(1); setDailyPage(1); setSelectedDate(null); setRange(value);
        }}/></label>
        <div className="report-filter-field"><div className="report-domain-title"><span>域名（可批量搜索）</span>{admin && <Button type="link" size="small" onClick={()=>setLinkPicker(v=>!v)}>{linkPicker?'批量输入':'选择链接'}</Button>}</div><Space.Compact block>
          <Select aria-label="域名匹配方式" value={filters.domainMatch} onChange={value => setFilter('domainMatch',value)}
            options={[{value:'contains',label:'模糊匹配'},{value:'exact',label:'精确匹配'}]} style={{width:100,flex:'none'}}/>
          {admin && linkPicker ? <Select mode="multiple" maxCount={20} maxTagCount={1} allowClear showSearch
            placeholder="搜索已登记的链接" aria-label="选择链接" style={{flex:1,minWidth:0}}
            options={availableLinks.map(value=>({value,label:value}))} value={splitDomains(filters.domain)}
            onChange={values=>setFilters(f=>({...f,domain:values.join(','),domainMatch:'exact'}))}/>
          : <Input.TextArea aria-label="域名列表" autoSize={{minRows:1,maxRows:3}} maxLength={4096}
            placeholder="逗号分隔域名" value={filters.domain}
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
        <Checkbox.Group value={selectedMetrics} options={baseMetrics(admin).map(([value,label])=>({value,label}))}
          onChange={value=>selectMetrics(value,baseMetrics(admin))}/></div>
      {admin && <div className="report-choice-row report-estimates"><span className="report-choice-label">测算</span>
        <Checkbox.Group value={selectedMetrics} options={allocationMetrics.map(([value,label])=>({value,label}))}
          onChange={value=>selectMetrics(value,allocationMetrics)}/></div>}
      {admin && selectedMetrics.includes('adjustedEcpm') && <div className="report-basis-note">
        分摊参考 eCPM 有付款单时按核减后金额计算，未出账时显示当前快照预估值并标记“预估”。最终结算以正式账单为准。
      </div>}
      <div className="report-query-actions"><Button icon={<FilterOutlined/>} onClick={() => setFilterOpen(true)}>更多筛选</Button>
        {(showLedger || (showDaily && dailyLedger)) && <Checkbox checked={compare} onChange={e=>{
          setCompare(e.target.checked);
          if(!e.target.checked){
            if(ledgerSortKeys.includes(sort?.key))setSort(null);
            if(ledgerSortKeys.includes(dailySort?.key))setDailySort(null);
          }
        }}>快照对比</Checkbox>}
        {compare && (showLedger || showDaily && dailyLedger) && <Select aria-label="快照基准" style={{width:122}} value={baseline}
          options={snapshotDays.map(day=>({value:day,label:'基准 T+'+day}))}
          onChange={n=>{setBaseline(n);setPage(1);setDailyPage(1)}}/>}
        {admin && <Checkbox checked={includeHistory} onChange={e=>{setIncludeHistory(e.target.checked);setPage(1);setDailyPage(1);}}>包含旧账号未展示的请求</Checkbox>}
        <Button onClick={()=>{setPage(1);setSelectedDate(null);setSelectedDimensions(unitDetail ? defaultDimensions(admin) : admin ? ['url','account','adUnit','adUnitId'] : ['url','adUnit']);
          if(unitDetail){setFilters(f=>({...f,adUnit:'',adUnitId:''}));setApplied(f=>({...f,adUnit:'',adUnitId:''}));setDailyPage(1);}
        }}>{unitDetail?'网站汇总':'广告单元明细'}</Button>
        <span className="report-actions-spacer"/><Button onClick={reset}>重置</Button>
        <Button icon={<DownloadOutlined/>} loading={exporting} onClick={exportCsv}>导出 CSV</Button>
        <Button type="primary" icon={<BarChartOutlined/>} onClick={search}>查询收益</Button></div>
    </Card>
    <Card className="report-results-card" title={<Space><span>收益明细</span><span className="report-unit">USD</span></Space>} extra={<Space wrap><Text type="secondary">{range[0].format('YYYY-MM-DD')} 至 {range[1].format('YYYY-MM-DD')} · 共 {number(total)} 组</Text>
      {selectedDate && <Button size="small" onClick={() => { setPage(1); setSelectedDate(null); }}>全部日期</Button>}</Space>}>
      <ReportTable size="small" rowKey={(row,index) => String(page) + '-' + index} loading={loading && !cachedRows} dataSource={rows}
        className="report-detail-table" columns={columns} pagination={{ current:page, pageSize, total, showSizeChanger:true, pageSizeOptions:[20,50,100,200],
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
        className="report-detail-table" columns={dailyColumns}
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
