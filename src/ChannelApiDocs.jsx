import React, { useEffect, useMemo, useState } from 'react';
import { Alert, Button, Card, Checkbox, Col, DatePicker, Input, InputNumber, Row, Select, Space, Tabs, Tag, Typography, message } from 'antd';
import { ApiOutlined, CopyOutlined, ExperimentOutlined, KeyOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { getLocale } from './i18n.js';
import { sessionFetch } from './sessionFetch.js';
import './channel-api-docs.css';

const { Title, Text, Paragraph } = Typography;
const base = 'https://adxpub.geekforest.ai';

const endpoints = [
  { key: 'reports', path: '/api/public/channel/reports', zh: '多维报表', en: 'Grouped report', descriptionZh: '按所选维度分组，返回分页结果和整个筛选区间的汇总。', descriptionEn: 'Groups by the selected dimensions and returns paged rows plus totals for the full filtered interval.' },
  { key: 'summary', path: '/api/public/channel/summary', zh: '区间汇总', en: 'Period summary', descriptionZh: '查询日期区间的请求、展示、点击、匹配率及渠道结算收入。', descriptionEn: 'Returns requests, impressions, clicks, rates, and channel settlement for a date range.' },
  { key: 'domains', path: '/api/public/channel/domains', zh: '域名列表', en: 'Domain list', descriptionZh: '返回已分配域名，以及日期区间内有数据且属于本渠道的域名。', descriptionEn: 'Returns assigned domains and domains with channel-owned traffic in the date range.' },
  { key: 'revenue', path: '/api/public/channel/revenue', zh: '原明细接口', en: 'Legacy detail', descriptionZh: '保留原接口兼容已有接入，不传 dimensions 时逐条返回原始明细。', descriptionEn: 'Preserves the original endpoint. Without dimensions it returns individual fact rows.' },
];

const dimensions = [
  ['date', '数据日期', 'Report date'], ['hour', '小时', 'Hour in account time zone'],
  ['url', '归属域名', 'Mapped domain'], ['raw_url', '原始网址', 'Original URL'],
  ['country', '国家代码', 'Country code'], ['account', '上游账号键', 'Upstream account key'],
  ['network_code', 'GAM 网络编号', 'GAM network code'], ['data_source', '数据来源', 'Data source'],
  ['ad_unit', '广告单元名称', 'Ad unit name'], ['ad_unit_id', '广告单元 ID', 'Ad unit ID'],
  ['advertiser', '广告主', 'Advertiser'], ['bd', 'BD 负责人', 'BD owner'],
  ['channel', '所属渠道名称', 'Channel name'],
];
const metrics = [
  ['requests', '请求次数', 'Requests'], ['matched_requests', '匹配请求', 'Matched requests'],
  ['impressions', '展示次数', 'Impressions'], ['clicks', '点击次数', 'Clicks'],
  ['revenue', '渠道结算收入（USD）', 'Channel settlement (USD)'],
  ['match_rate', '匹配率（%）', 'Match rate (%)'], ['impression_rate', '展示率（%）', 'Impression rate (%)'],
  ['click_rate', '点击率（%）', 'Click rate (%)'], ['ecpm', '渠道 eCPM（USD）', 'Channel eCPM (USD)'],
];

const words = {
  zh: {
    heading: '渠道 API', lead: '用专用密钥查询已分配域名的数据。可按日期、账号、国家、广告单元等维度组合查询。',
    key: '专用 API Key', keyHint: '密钥由运营后台的渠道管理创建或轮换。请仅在服务端保存和调用。',
    noKey: '尚未生成，请联系管理员', adminKey: '运营人员可粘贴渠道 Key 在本页测试。只在当前页面使用，不会保存。',
    copy: '复制', copied: '已复制', copyError: '复制失败',
    explorer: '请求构建与测试', endpoint: '接口', period: '数据日期区间', dims: '分组维度', values: '返回指标',
    domain: '域名（多条可换行或逗号分隔）', domainHint: '可输入主域名或完整子域名', subdomains: '包含所填主域名的子域名',
    source: '数据来源', all: '全部来源', rest: '仅 GAM REST', sort: '排序字段', order: '顺序', descending: '降序', ascending: '升序',
    size: '每页条数', page: '页码', filters: '更多筛选', test: '运行查询', testing: '查询中', request: '复制 cURL', response: '响应预览',
    preview: '这里只显示前 3 条，meta.total 是完整匹配条数。', needKey: '先填写渠道 API Key 才能测试。',
    endpoints: '接口说明', columns: '维度与指标', parameters: '参数与分页', errors: '响应与错误',
    auth: '认证与范围', authText: '所有接口使用 GET 和 Authorization: Bearer CHANNEL_API_KEY。服务端按密钥绑定的渠道及实际域名归属过滤。Key 无法查询其他渠道的收入。',
    range: '日期使用 YYYY-MM-DD，首尾均包含。最多 366 个自然日。不传时默认 UTC 日期的最近 3 天。GAM 的数据日和小时遵循各账号的报表时区。',
    paging: 'page 从 1 开始；page_size 默认 500，允许 1–5000。meta.total 是筛选后全部分组数或明细数，meta.has_more 表示是否还有下一页。',
    rate: '每个渠道每分钟最多 300 次请求。繁忙时返回 503 和 Retry-After，频率超限返回 429。定时同步约每 15 分钟运行一次，meta.last_successful_sync_at 显示最近成功同步时间。',
    filtersText: 'domain 或 domains 可传多个域名；include_subdomains=true 会包含其子域名。account、network_code、country、ad_unit、ad_unit_id、raw_url、advertiser、bd 和 hour 支持逗号分隔的精确值。source=rest 只看 GAM REST。',
    metricFilter: 'min_revenue、max_revenue 等 min_ / max_ + 指标名，在维度聚合后筛选。sort_by 可选择维度或指标，sort_order 为 asc / desc。',
    settlement: 'revenue 是当前渠道按生效分成规则计算的预估结算收益，币种 USD。月度实际账单以「我的账单」为准。',
    rates: '比率按汇总后的分子与分母计算。匹配率 = matched_requests ÷ requests × 100；展示率 = impressions ÷ matched_requests × 100；点击率 = clicks ÷ impressions × 100；eCPM = revenue ÷ impressions × 1000。',
    domainNote: 'url 是报表映射后的域名；raw_url 是源记录原值。广告单元字段在 API 中可查，渠道页面的普通报表仍按现有展示方式显示。',
    success: '成功响应包含 code=0、data、meta 和 summary。summary 是筛选条件下跨全部分页的合计，不受当前 page 限制。domains 接口仅返回域名，不包含 summary。',
    errorsText: '400 参数无效；401 Key 缺失或无效；403 渠道禁用或越权；429 超出频率限制；503 服务繁忙或报表暂不可用；504 查询超时。错误响应包含 code 和 msg。',
    example: '响应示例', sample: '测试结果', empty: '请选择参数后点击运行查询。',
  },
  en: {
    heading: 'Channel API', lead: 'Use a channel key to query data for assigned domains. Combine dates, accounts, countries, and ad-unit dimensions.',
    key: 'Channel API key', keyHint: 'Operations creates or rotates the key in Channel Management. Store and use it on your server.',
    noKey: 'No key yet. Contact an administrator.', adminKey: 'Operations can paste a channel key for a one-time test. This page does not store it.',
    copy: 'Copy', copied: 'Copied', copyError: 'Copy failed',
    explorer: 'Request builder and test', endpoint: 'Endpoint', period: 'Report date range', dims: 'Group by', values: 'Metrics',
    domain: 'Domains (one per line or comma-separated)', domainHint: 'Enter a root domain or full subdomain', subdomains: 'Include subdomains of entered roots',
    source: 'Data source', all: 'All sources', rest: 'GAM REST only', sort: 'Sort field', order: 'Direction', descending: 'Descending', ascending: 'Ascending',
    size: 'Rows per page', page: 'Page', filters: 'More filters', test: 'Run query', testing: 'Querying', request: 'Copy cURL', response: 'Response preview',
    preview: 'Only the first 3 rows appear here. meta.total is the full matching count.', needKey: 'Enter a channel API key to run a test.',
    endpoints: 'Endpoints', columns: 'Dimensions and metrics', parameters: 'Parameters and paging', errors: 'Responses and errors',
    auth: 'Authentication and scope', authText: 'Every endpoint uses GET and Authorization: Bearer CHANNEL_API_KEY. The server restricts results to the key’s channel and current domain ownership. A key cannot query another channel’s revenue.',
    range: 'Dates use YYYY-MM-DD and include both endpoints. The maximum is 366 calendar days. Omitted dates default to the last three UTC dates. GAM report dates and hours use each account’s report time zone.',
    paging: 'page starts at 1. page_size defaults to 500 and allows 1–5000. meta.total counts all matching groups or detail rows, and meta.has_more indicates another page.',
    rate: 'Each channel may make up to 300 requests per minute. Busy responses use 503 and Retry-After; rate limit responses use 429. Scheduled sync runs about every 15 minutes. meta.last_successful_sync_at reports the latest successful sync.',
    filtersText: 'domain or domains accepts multiple domains. include_subdomains=true includes children. account, network_code, country, ad_unit, ad_unit_id, raw_url, advertiser, bd and hour accept comma-separated exact values. source=rest uses GAM REST facts only.',
    metricFilter: 'min_revenue, max_revenue and other min_ / max_ metric filters apply after grouping. sort_by accepts a dimension or metric, and sort_order is asc / desc.',
    settlement: 'revenue is estimated USD channel settlement under the effective share rules. Reconcile actual monthly bills in My Bills.',
    rates: 'Rates use aggregated numerators and denominators. Match rate = matched_requests ÷ requests × 100; impression rate = impressions ÷ matched_requests × 100; click rate = clicks ÷ impressions × 100; eCPM = revenue ÷ impressions × 1000.',
    domainNote: 'url is the mapped report domain. raw_url is the original source field. Ad-unit dimensions are available through the API while the regular channel report keeps its current presentation.',
    success: 'A successful response contains code=0, data, meta and summary. summary covers all matching pages, regardless of page. The domains endpoint returns domains without summary.',
    errorsText: '400 invalid parameters; 401 missing or invalid key; 403 disabled channel or forbidden scope; 429 rate limit; 503 busy or temporarily unavailable; 504 query timeout. Errors contain code and msg.',
    example: 'Example response', sample: 'Test result', empty: 'Select parameters and run a query.',
  },
};

const sampleResponse = {
  code: 0, msg: 'ok',
  data: [{ date: '2026-11-24', url: 'news.example.com', requests: 1200, matched_requests: 900, impressions: 800, clicks: 16, revenue: 31.25, match_rate: 75, click_rate: 2, impression_rate: 88.888889, ecpm: 39.0625 }],
  summary: { requests: 1200, matched_requests: 900, impressions: 800, clicks: 16, revenue: 31.25, match_rate: 75, click_rate: 2, impression_rate: 88.888889, ecpm: 39.0625 },
  meta: { total: 1, page: 1, page_size: 500, has_more: false, currency: 'USD', revenue_basis: 'channel_settlement' },
};

export default function ChannelApiDocs({ user }) {
  const [locale, setLocale] = useState(getLocale());
  const t = words[locale];
  const [secret, setSecret] = useState('');
  const [error, setError] = useState('');
  const [mode, setMode] = useState('reports');
  const [period, setPeriod] = useState([dayjs().subtract(7, 'day'), dayjs().subtract(1, 'day')]);
  const [selectedDimensions, setDimensions] = useState(['date', 'url']);
  const [selectedMetrics, setMetrics] = useState(['requests', 'matched_requests', 'impressions', 'clicks', 'revenue', 'match_rate', 'click_rate', 'ecpm']);
  const [domains, setDomains] = useState('');
  const [includeSubdomains, setIncludeSubdomains] = useState(false);
  const [source, setSource] = useState('rest');
  const [sort, setSort] = useState('revenue');
  const [direction, setDirection] = useState('desc');
  const [pageSize, setPageSize] = useState(100);
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState({});
  const [preview, setPreview] = useState(null);
  const [testing, setTesting] = useState(false);
  const ownKey = user?.role === 'channel' && !user.readOnlyPreview;

  useEffect(() => {
    const changed = () => setLocale(getLocale());
    window.addEventListener('adx:locale', changed);
    return () => window.removeEventListener('adx:locale', changed);
  }, []);
  useEffect(() => {
    if (!ownKey) return;
    let active = true;
    sessionFetch('/api/channel/api-secret', { credentials: 'include' })
      .then(async response => {
        const body = await response.json();
        if (!response.ok) throw new Error(body.error || 'api_key_unavailable');
        if (active) setSecret(body.secret || '');
      })
      .catch(cause => { if (active && cause.message !== 'api_secret_not_generated') setError(cause.message); });
    return () => { active = false; };
  }, [ownKey, user?.id]);

  const endpoint = endpoints.find(item => item.key === mode) || endpoints[0];
  const query = useMemo(() => {
    const params = new URLSearchParams();
    if (period?.[0] && period?.[1]) {
      params.set('start_date', period[0].format('YYYY-MM-DD'));
      params.set('end_date', period[1].format('YYYY-MM-DD'));
    }
    if (mode === 'reports') {
      params.set('dimensions', selectedDimensions.join(','));
      params.set('metrics', selectedMetrics.join(','));
    }
    if (domains.trim()) params.set('domains', domains.trim().split(/[\s,，;；]+/).filter(Boolean).join(','));
    if (includeSubdomains) params.set('include_subdomains', 'true');
    if (source === 'rest') params.set('source', 'rest');
    if (mode !== 'domains' && mode !== 'summary') {
      const allowedSort = metrics.some(([key]) => key === sort) || (mode === 'reports' && selectedDimensions.includes(sort));
      params.set('sort_by', allowedSort ? sort : 'revenue');
      params.set('sort_order', direction);
    }
    params.set('page', String(page));
    params.set('page_size', String(pageSize));
    for (const [key, value] of Object.entries(filters)) if (value?.trim()) params.set(key, value.trim());
    return endpoint.path + '?' + params.toString();
  }, [period, mode, selectedDimensions, selectedMetrics, domains, includeSubdomains, source, sort, direction, page, pageSize, filters, endpoint.path]);
  const curl = 'curl -G -H "Authorization: Bearer YOUR_CHANNEL_API_KEY" "' + base + query + '"';
  const copy = value => navigator.clipboard.writeText(value)
    .then(() => message.success(t.copied)).catch(() => message.error(t.copyError));
  const run = async () => {
    if (!secret.trim()) { message.warning(t.needKey); return; }
    setTesting(true); setError('');
    try {
      const response = await fetch(query, { headers: { Authorization: 'Bearer ' + secret.trim() }, credentials: 'omit' });
      const body = await response.json();
      if (!response.ok || body.code !== 0) throw new Error(body.msg || 'http_' + response.status);
      setPreview({ ...body, data: (body.data || []).slice(0, 3) });
    } catch (cause) { setError(cause.message); setPreview(null); }
    finally { setTesting(false); }
  };
  const filterFields = ['account', 'network_code', 'country', 'ad_unit', 'ad_unit_id', 'raw_url', 'advertiser', 'bd', 'hour', 'data_source', 'min_revenue', 'max_revenue', 'min_match_rate', 'max_match_rate', 'min_ecpm', 'max_ecpm'];
  const options = entries => entries.map(([value, zh, en]) => ({ value, label: locale === 'en' ? en + ' · ' + value : zh + ' · ' + value }));
  const endpointOptions = endpoints.map(item => ({ value: item.key, label: locale === 'en' ? item.en : item.zh }));
  const selectStyle = { width: '100%' };

  return <div className="api-docs page-stack">
    <div className="api-docs-heading"><div><Title level={2}>{t.heading}</Title><Text type="secondary">{t.lead}</Text></div><Tag color="blue">REST · JSON</Tag></div>
    <Row gutter={[12, 12]} className="api-docs-stats">
      <Col xs={24} md={8}><Card><strong>4</strong><span>{t.endpoints}</span></Card></Col>
      <Col xs={24} md={8}><Card><strong>{dimensions.length}</strong><span>{t.columns}</span></Card></Col>
      <Col xs={24} md={8}><Card><strong>300</strong><span>{locale === 'en' ? 'requests / minute / channel' : '次请求 / 分钟 / 渠道'}</span></Card></Col>
    </Row>
    <Card className="api-docs-key" title={<Space><KeyOutlined/>{t.key}</Space>}>
      <Paragraph type="secondary">{ownKey ? t.keyHint : t.adminKey}</Paragraph>
      {!user?.readOnlyPreview && <Space.Compact block><Input.Password value={secret} readOnly={ownKey} onChange={event => setSecret(event.target.value)} placeholder={ownKey ? t.noKey : 'CHANNEL_API_KEY'}/><Button icon={<CopyOutlined/>} disabled={!secret} onClick={() => copy(secret)}>{t.copy}</Button></Space.Compact>}
    </Card>
    <Card className="api-docs-explorer" title={<Space><ApiOutlined/>{t.explorer}</Space>}>
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={10}>
          <div className="api-docs-field"><label>{t.endpoint}</label><Select value={mode} onChange={setMode} options={endpointOptions} style={selectStyle}/></div>
          <div className="api-docs-field"><label>{t.period}</label><DatePicker.RangePicker value={period} onChange={setPeriod} style={selectStyle}/></div>
          {mode === 'reports' && <>
            <div className="api-docs-field"><label>{t.dims}</label><Select mode="multiple" value={selectedDimensions} onChange={values => setDimensions(values.length ? values : ['date'])} options={options(dimensions)} style={selectStyle} maxTagCount="responsive"/></div>
            <div className="api-docs-field"><label>{t.values}</label><Select mode="multiple" value={selectedMetrics} onChange={values => setMetrics(values.length ? values : ['revenue'])} options={options(metrics)} style={selectStyle} maxTagCount="responsive"/></div>
          </>}
          <div className="api-docs-field"><label>{t.domain}</label><Input.TextArea value={domains} onChange={event => setDomains(event.target.value)} placeholder={t.domainHint} autoSize={{minRows: 2, maxRows: 4}}/></div>
          <Checkbox checked={includeSubdomains} onChange={event => setIncludeSubdomains(event.target.checked)}>{t.subdomains}</Checkbox>
          <Row gutter={12} style={{marginTop: 16}}>
            <Col xs={12}><div className="api-docs-field"><label>{t.source}</label><Select value={source} onChange={setSource} options={[{value:'rest',label:t.rest},{value:'all',label:t.all}]} style={selectStyle}/></div></Col>
            <Col xs={12}><div className="api-docs-field"><label>{t.size}</label><Select value={pageSize} onChange={setPageSize} options={[100,500,1000,5000].map(value => ({value,label:String(value)}))} style={selectStyle}/></div></Col>
            <Col xs={12}><div className="api-docs-field"><label>{t.page}</label><InputNumber min={1} max={1000000} value={page} onChange={value => setPage(value || 1)} style={selectStyle}/></div></Col>
            {mode !== 'domains' && mode !== 'summary' && <><Col xs={12}><div className="api-docs-field"><label>{t.sort}</label><Select value={metrics.some(([key]) => key === sort) || (mode === 'reports' && selectedDimensions.includes(sort)) ? sort : 'revenue'} onChange={setSort} options={[...options(metrics),...(mode === 'reports' ? options(dimensions.filter(([key]) => selectedDimensions.includes(key))) : [])]} style={selectStyle}/></div></Col><Col xs={12}><div className="api-docs-field"><label>{t.order}</label><Select value={direction} onChange={setDirection} options={[{value:'desc',label:t.descending},{value:'asc',label:t.ascending}]} style={selectStyle}/></div></Col></>}
          </Row>
          <details className="api-docs-filters"><summary>{t.filters}</summary><Row gutter={12}>{filterFields.map(key => <Col xs={24} sm={12} key={key}><div className="api-docs-field"><label>{key}</label><Input value={filters[key] || ''} onChange={event => setFilters(current => ({...current,[key]:event.target.value}))} placeholder={key === 'hour' ? '0–23' : key}/></div></Col>)}</Row></details>
        </Col>
        <Col xs={24} lg={14}>
          <div className="api-docs-code-header"><Text strong>GET {endpoint.path}</Text><Space><Button icon={<CopyOutlined/>} onClick={() => copy(curl)}>{t.request}</Button><Button type="primary" icon={<ExperimentOutlined/>} loading={testing} disabled={!secret || user?.readOnlyPreview} onClick={run}>{t.test}</Button></Space></div>
          <pre className="api-docs-code">{curl}</pre>
          <Paragraph type="secondary">{locale === 'en' ? endpoint.descriptionEn : endpoint.descriptionZh}</Paragraph>
          {error && <Alert type="error" showIcon message={error} style={{marginBottom: 12}}/>}
          <Text strong>{t.response}</Text>
          <pre className="api-docs-code api-docs-response">{preview ? JSON.stringify(preview, null, 2) : t.empty}</pre>
          {preview && <Text type="secondary">{t.preview}</Text>}
        </Col>
      </Row>
    </Card>
    <Card title={t.endpoints} className="api-docs-reference"><div className="api-docs-endpoints">{endpoints.map(item => <div key={item.key}><Tag color="blue">GET</Tag><code>{item.path}</code><span>{locale === 'en' ? item.descriptionEn : item.descriptionZh}</span></div>)}</div></Card>
    <Tabs className="api-docs-tabs" items={[
      {key:'fields',label:t.columns,children:<Row gutter={[16,16]}><Col xs={24} lg={12}><Card title={t.dims} size="small"><div className="api-docs-field-list">{dimensions.map(([key,zh,en])=><div key={key}><code>{key}</code><span>{locale === 'en' ? en : zh}</span></div>)}</div><Paragraph type="secondary">{t.domainNote}</Paragraph></Card></Col><Col xs={24} lg={12}><Card title={t.values} size="small"><div className="api-docs-field-list">{metrics.map(([key,zh,en])=><div key={key}><code>{key}</code><span>{locale === 'en' ? en : zh}</span></div>)}</div><Paragraph type="secondary">{t.rates}</Paragraph></Card></Col></Row>},
      {key:'params',label:t.parameters,children:<Card><Paragraph>{t.authText}</Paragraph><Paragraph>{t.range}</Paragraph><Paragraph>{t.filtersText}</Paragraph><Paragraph>{t.metricFilter}</Paragraph><Paragraph>{t.paging}</Paragraph><Paragraph>{t.rate}</Paragraph><Alert type="info" showIcon message={t.settlement}/></Card>},
      {key:'response',label:t.errors,children:<Row gutter={[16,16]}><Col xs={24} lg={12}><Card title={t.example} size="small"><pre className="api-docs-code">{JSON.stringify(sampleResponse,null,2)}</pre><Paragraph>{t.success}</Paragraph></Card></Col><Col xs={24} lg={12}><Card title={t.errors} size="small"><Paragraph>{t.errorsText}</Paragraph><pre className="api-docs-code">{'{"code":429,"msg":"rate_limit_exceeded"}'}</pre></Card></Col></Row>},
    ]}/>
  </div>;
}
