import React, { useEffect, useState } from 'react';
import { Button, Card, Typography, message } from 'antd';
import { CopyOutlined } from '@ant-design/icons';
import { getLocale } from './i18n.js';
import './channel-api-docs.css';

const baseUrl = 'https://adxpub.geekforest.ai';
const authorization = 'Authorization: Bearer YOUR_CHANNEL_API_KEY';

const reportPresets = [
  { key: 'by-domain', field: 'url', value: 'news.example.com', zh: '按网站查询', en: 'Report by website', descriptionZh: '每个网站一行，查看各网站在所选日期内的请求、展示和收入。', descriptionEn: 'One row per website, with requests, impressions and revenue for the selected dates.' },
  { key: 'by-date', field: 'date', value: '2026-11-24', zh: '按日期查询', en: 'Report by date', descriptionZh: '每天一行，查看选定网站或整个渠道的每日表现。', descriptionEn: 'One row per day for selected websites or the entire channel.' },
  { key: 'by-hour', field: 'hour', value: 10, zh: '按小时查询', en: 'Report by hour', descriptionZh: '按日期和小时分组。小时按 GAM 账号时区记录，可传 account 查看单个账号。', descriptionEn: 'Groups by date and hour in the GAM account time zone. Use account to query a single account.' },
  { key: 'by-account', field: 'account', value: 'example', zh: '按账号查询', en: 'Report by account', descriptionZh: '每个 GAM 账号一行，只统计本渠道有权查看的流量。', descriptionEn: 'One row per GAM account, limited to traffic available to this channel.' },
  { key: 'by-country', field: 'country', value: 'US', zh: '按国家或地区查询', en: 'Report by country or region', descriptionZh: '按国家或地区代码汇总。来源未提供地区时，country 为空。', descriptionEn: 'Groups by country or region code. country is empty if the source does not provide it.' },
  { key: 'by-ad-unit', field: 'ad_unit', value: 'news.example.com-banner1', zh: '按广告单元查询', en: 'Report by ad unit', descriptionZh: '每个广告单元一行，返回本渠道有权查看的请求、展示、点击和分成后收入。', descriptionEn: 'One row per ad unit with requests, impressions, clicks, and channel-settled revenue within this channel’s scope.' },
];

const endpoints = [
  ...reportPresets.map(item => ({ ...item, path: '/api/public/channel/reports/' + item.key })),
  { key: 'reports', path: '/api/public/channel/reports', zh: '多维报表', en: 'Grouped report', descriptionZh: '按所选维度分组，返回分页结果和整个筛选区间的汇总。', descriptionEn: 'Groups by the selected dimensions and returns paged rows plus totals for the full filtered interval.' },
  { key: 'summary', path: '/api/public/channel/summary', zh: '区间汇总', en: 'Period summary', descriptionZh: '查询日期区间的请求、展示、点击、匹配率及渠道结算收入。', descriptionEn: 'Returns requests, impressions, clicks, rates, and channel settlement for a date range.' },
  { key: 'bills', path: '/api/public/channel/bills', zh: '月结账单', en: 'Monthly bills', descriptionZh: '查询运营后台账单中心已保存的本渠道月结金额，按网站列出。', descriptionEn: 'Lists the saved monthly settlement amounts for this channel, by website.' },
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
  ['requests', '广告请求次数', 'Ad requests'], ['matched_requests', '匹配到广告的请求次数', 'Requests matched to an ad'],
  ['impressions', '广告展示次数', 'Ad impressions'], ['clicks', '广告点击次数', 'Ad clicks'],
  ['revenue', '渠道预估结算收入（美元），按生效的分成规则计算。', 'Estimated channel earnings in USD under the applicable share rules.'],
  ['match_rate', '匹配率（%）＝ 匹配请求 ÷ 总请求 × 100', 'Match rate (%) = matched requests ÷ requests × 100'],
  ['impression_rate', '展示率（%）＝ 展示 ÷ 匹配请求 × 100', 'Impression rate (%) = impressions ÷ matched requests × 100'],
  ['click_rate', '点击率（%）＝ 点击 ÷ 展示 × 100', 'Click rate (%) = clicks ÷ impressions × 100'],
  ['ecpm', '每千次展示的渠道预估收入（美元）', 'Estimated channel earnings per 1,000 impressions in USD'],
];

const examples = {
  reports: { params: 'dimensions=date,url&metrics=revenue,match_rate', row: { date: '2026-11-24', url: 'news.example.com', revenue: 76.5, match_rate: 75 } },
  summary: { params: 'metrics=revenue,requests', row: { revenue: 76.5, requests: 1000 } },
  bills: { params: 'month=2026-10', row: { bill_id: 1, month: '2026-10', network_code: '123456', account_name: 'Example', currency: 'USD', settlement_date: '2026-11-20', domain: 'news.example.com', share_percent: '90', payout: '76.5', payout_usd: '76.5' } },
  domains: { params: 'page=1&page_size=50', row: { domain: 'news.example.com' } },
  revenue: { params: 'metrics=revenue&page_size=50', row: { date: '2026-11-24', hour: 10, url: 'news.example.com', country: 'US', account: 'example', ad_unit: 'banner1', ad_unit_id: '100', revenue: 76.5 } },
};

const sampleMetrics = {
  requests: 1000, matched_requests: 750, impressions: 600, clicks: 12,
  revenue: 76.5, match_rate: 75, impression_rate: 80, click_rate: 2, ecpm: 127.5,
};

function Fields({ rows }) {
  return <dl className="channel-doc-fields">{rows.map(([name, description]) =>
    <React.Fragment key={name}><dt><code>{name}</code></dt><dd>{description}</dd></React.Fragment>
  )}</dl>;
}

export default function ChannelApiDocs() {
  const [locale, setLocale] = useState(getLocale);
  useEffect(() => {
    const update = () => setLocale(getLocale());
    window.addEventListener('adx:locale', update);
    return () => window.removeEventListener('adx:locale', update);
  }, []);
  const en = locale === 'en';
  const tr = (zh, english) => en ? english : zh;
  const name = item => en ? item.en : item.zh;
  const dates = ['start_date, end_date', tr('起止日期均包含，格式 YYYY-MM-DD，最多 366 天。省略时取 UTC 最近三天。报表日期和小时按 GAM 账号时区。', 'Inclusive YYYY-MM-DD dates, up to 366 days. Defaults to the last three UTC dates. Report dates and hours use the GAM account time zone.')];
  const domains = ['domains, include_subdomains', tr('一个或多个域名，逗号分隔，最多 50 个。默认精确匹配，传 include_subdomains=true 可包含子域名。单个域名也可用 domain。', 'Pass up to 50 comma-separated domains. Matching is exact by default. Use include_subdomains=true to include children. The alias domain is also supported.')];
  const paging = ['page, page_size', tr('页码从 1 开始，每页默认 500 条，可选 1–5000。meta.has_more 为 true 时继续取下一页。', 'Pages start at 1. Page size defaults to 500 and accepts 1–5000. Read the next page while meta.has_more is true.')];
  const metricParam = ['metrics', tr('要返回的指标，用逗号分隔。默认返回全部 9 项。', 'Comma-separated metrics for each data row. Defaults to all nine.')];
  const sort = ['sort_by, sort_order', tr('按指标或所选维度排序，默认 revenue 降序。asc 为升序，desc 为降序。', 'Sort by a metric or selected dimension. Defaults to revenue descending. Use asc or desc.')];
  const grouping = ['dimensions', tr('分组字段用逗号分隔。例如 date,url 表示每天每个域名一行。', 'Comma-separated grouping fields. For example, date,url gives one row per day and domain.')];
  const source = ['source', tr('默认 all（全部来源）。用 rest 查询 GAM 同步数据，与后台数据报告的默认来源一致。', 'Defaults to all sources. Use rest for GAM sync data, the default source in the dashboard report.')];
  const resultText = {
    reports: tr('data 每行是一个分组。summary 汇总所有符合条件的分组，跨全部分页。', 'Each data row is a group. summary totals all matching groups across pages.'),
    summary: tr('读取 summary.revenue 获取整个区间的预估收入。data 第一行提供所选指标。', 'Read summary.revenue for estimated earnings over the full interval. The first data row contains the selected metrics.'),
    bills: tr('data 每行是一条网站账单明细。payout 是账单币种的应结金额，payout_usd 是折算美元金额。summary.by_currency 按币种合计，summary.payout_usd 是美元合计。金额和分成比例以字符串返回，没有账单时 data 为空数组。', 'Each data row is a website bill line. payout is the amount due in the bill currency, and payout_usd is its USD equivalent. summary.by_currency gives totals by currency, and summary.payout_usd gives the USD total. Amounts and share percentages are returned as strings. data is an empty array if there is no bill.'),
    domains: tr('读取 data[].domain。结果按域名排序并去重，已明确分配的网站即使区间内没有流量也会列出。', 'Read data[].domain. Results are distinct and sorted by domain. Explicitly assigned sites appear even with no traffic in the interval.'),
    revenue: tr('省略 dimensions 时，data 每行是一条原始明细，meta.mode 为 detail。指定 dimensions 后按分组返回。summary 是符合筛选的全部记录合计。', 'Omit dimensions for individual records and meta.mode=detail. Supply dimensions for grouped rows. summary totals all matching records.'),
  };
  async function copy(value) {
    try { await navigator.clipboard.writeText(value); message.success(tr('已复制', 'Copied')); }
    catch { message.error(tr('复制失败，请手动复制示例。', 'Select and copy the example manually.')); }
  }
  return <main className="api-docs page-stack channel-doc">
    <header><Typography.Title level={2}>{tr('渠道 API', 'Channel API')}</Typography.Title></header>
    <Card title={tr('接入方式', 'Getting started')}>
      <div className="channel-doc-base">
        <div><strong>Base URL</strong><code>{baseUrl}</code></div>
        <Button size="small" icon={<CopyOutlined/>} onClick={() => copy(baseUrl)}>{tr('复制地址', 'Copy URL')}</Button>
      </div>
      <p>{tr('请求地址由 Base URL 和接口路径组成。所有接口使用 GET，返回 JSON。', 'Append the endpoint path to the Base URL. All endpoints use GET and return JSON.')}</p>
      <p>{tr('从「我的 API Key」复制密钥，在请求头里替换 YOUR_CHANNEL_API_KEY。密钥会自动限定渠道和域名范围。', 'Copy your key from My API Key and replace YOUR_CHANNEL_API_KEY in the request header. The key sets the channel and domain scope.')}</p>
      <pre className="api-docs-code">{authorization}</pre>
    </Card>
    <Card title={tr('接口目录', 'Endpoint index')}>
      <nav className="channel-doc-index" aria-label={tr('接口目录', 'Endpoint index')}>
        {endpoints.map(item => <a key={item.key} href={'#doc-' + item.key}>
          <strong>{name(item)}</strong>
          <span>{en ? item.descriptionEn : item.descriptionZh}</span>
        </a>)}
      </nav>
    </Card>
    <Card title={tr('报表能查哪些数据', 'Available report metrics')}>
      <p>{tr('报表收入已按运营后台设置的分成规则计算。请求、匹配、展示和点击按实际记录汇总。用 metrics 可以选择 data 每行返回的指标，summary 仍返回全部九项。', 'Report revenue reflects the share rules configured by operations. Requests, matches, impressions and clicks are totals from observed activity. Use metrics to select fields for each data row. summary still includes all nine metrics.')}</p>
      <Fields rows={metrics.map(([key, zh, english]) => [key, tr(zh, english)])}/>
    </Card>
    {endpoints.map(item => {
      const kind = item.key;
      const billing = kind === 'bills';
      const configurable = kind === 'reports' || kind === 'revenue';
      const groupFields = kind === 'by-hour' ? 'date, hour' : item.field;
      const rows = [dates, domains, source];
      if (configurable) rows.push(grouping);
      if (kind !== 'domains') rows.push(metricParam);
      if (configurable || groupFields) rows.push(sort);
      if (kind !== 'summary') rows.push(paging);
      const sample = groupFields ? {
        params: 'page_size=50',
        row: { ...(kind === 'by-hour' ? { date: '2026-11-24' } : {}), [item.field]: item.value, ...sampleMetrics },
      } : examples[kind];
      const query = billing ? sample.params : 'start_date=2026-11-24&end_date=2026-11-24&source=rest&' + sample.params;
      const curl = 'curl -H "' + authorization + '" "' + baseUrl + item.path + '?' + query + '"';
      return <section id={'doc-'+kind} key={kind}><Card title={name(item)}>
        <div className="channel-doc-path"><b>GET</b> <code>{item.path}</code></div>
        <p>{en ? item.descriptionEn : item.descriptionZh}</p>
        {groupFields && <p>{tr('固定分组字段', 'Grouping fields')} <code>{groupFields}</code></p>}
        {kind === 'reports' && <p>{tr('默认按日期和域名分组。', 'Groups by date and domain by default.')}</p>}
        {billing ? <Fields rows={[[ 'month', tr('必填。账单所属月份，格式 YYYY-MM，例如 2026-10。', 'Required. Billing month in YYYY-MM format, for example 2026-10.') ]]}/>
        : <details><summary>{tr('查询参数（均可选）', 'Query parameters (all optional)')}</summary><Fields rows={rows}/>
          <p>{tr('流量筛选支持 account、network_code、country、ad_unit、ad_unit_id、raw_url、advertiser、bd、data_source、hour。多个精确值用逗号分隔，hour 为 0–23，data_source 为 gam_rest 或 import。', 'Traffic filters include account, network_code, country, ad_unit, ad_unit_id, raw_url, advertiser, bd, data_source and hour. Separate exact values with commas. Hour accepts 0–23 and data_source accepts gam_rest or import.')}</p>
          {kind === 'domains' ? <p>{tr('流量筛选只作用于区间流量记录。domains 也会筛选已分配网站。', 'Traffic filters apply to traffic records. The domains filter also applies to explicitly assigned sites.')}</p> : <p>{tr('指标范围使用 min_ 或 max_ 加指标名，如 min_revenue=10。', 'Use min_ or max_ with a metric name to filter values, for example min_revenue=10.')}</p>}
        </details>}
        <div className="api-docs-code-header"><strong>{tr('调用示例', 'Example request')}</strong><Button size="small" icon={<CopyOutlined/>} onClick={()=>copy(curl)}>{tr('复制 cURL', 'Copy cURL')}</Button></div>
        <pre className="api-docs-code">{curl}</pre>
        <strong>{tr('返回数据', 'Response')}</strong><p>{groupFields ? resultText.reports : resultText[kind]}</p>
        <details><summary>{tr('查看 JSON 示例', 'Example JSON response')}</summary><pre className="api-docs-code">{JSON.stringify({
          code: 0, msg: 'ok', data: [sample.row],
          ...(kind === 'domains' ? {} : { summary: billing ? { by_currency: { USD: '76.5' }, payout_usd: '76.5' } : sampleMetrics }),
          meta: billing ? { month: '2026-10', total: 1, revenue_basis: 'monthly_bill' }
            : { total: 1, page: 1, page_size: sample.params.includes('page_size=50') ? 50 : 500, has_more: false },
        }, null, 2)}</pre></details>
      </Card></section>;
    })}
    <Card title={tr('分组、分页和错误码', 'Grouping, pagination and errors')}>
      <details><summary>{tr('多维报表的全部分组字段', 'All grouped report dimensions')}</summary><Fields rows={dimensions.map(([key,zh,english])=>[key,tr(zh,english)])}/></details>
      <p>{tr('和后台对账时，日期范围、域名和分组要选一致。例如按网站查询对应后台只选「网站」，API 中用 domains 精确匹配多个域名。', 'When comparing with the dashboard, use the same dates, domains and grouping. For example, Report by website corresponds to selecting only Website in the dashboard. Use domains for exact matches on multiple domains.')}</p>
      <p>{tr('meta.last_successful_sync_at 是平台最近成功同步时间。当天数据会随同步更新。', 'meta.last_successful_sync_at shows the latest successful platform sync. Today’s data can change as syncs complete.')}</p>
      <p>{tr('成功时 code 为 0。meta.total 为匹配条数，meta.has_more 表示是否还有下一页。每个渠道每分钟最多 300 次请求。', 'On success, code is 0. meta.total is the matching count. meta.has_more indicates another page. The limit is 300 requests per minute per channel.')}</p>
      <Fields rows={[
        ['400', tr('检查日期、字段名或参数值。','Check dates, field names and parameter values.')],
        ['401 / 403',tr('401 请检查密钥。403 请检查渠道状态和查询范围。','For 401 check the key. For 403 check channel status and scope.')],
        ['429 / 503 / 504',tr('429 或 503 请稍后重试，有 Retry-After 时按其等待。504 请缩短日期范围。','Retry 429 or 503 later, respecting Retry-After when present. For 504 shorten the date range.')],
      ]}/>
    </Card>
  </main>;
}
