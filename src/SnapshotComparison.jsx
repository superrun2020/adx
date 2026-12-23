import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Input, Modal, Select, Space, Switch, Tag, Typography } from 'antd';
import Table from './FitTable.jsx';
import NumericSortHeader from './NumericSortHeader.jsx';
import { reportPresetRange } from './reportDatePresets.js';
import ReportDateFilter from './ReportDateFilter.jsx';
import RevenueComparisonNote from './RevenueComparisonNote.jsx';
import { money } from './formatAmounts.js';
import { monitorTime } from './monitorTime.js';

const { Text } = Typography;
const endpoint = '/api/admin/regression/snapshots?';
const dateString = date => date.format('YYYY-MM-DD');
const exact = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 9 });
const compact = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 4 });
function amount(value, signed = false, full = false) {
  if (value == null) return <Text type="secondary">—</Text>;
  const style = signed && value !== 0 ? { color: value < 0 ? '#c63239' : '#137c56', fontWeight: 600 } : {};
  const prefix = value < 0 ? '−$' : signed && value > 0 ? '+$' : '$';
  const abs = Math.abs(value);
  return <span style={{ ...style, fontVariantNumeric: 'tabular-nums' }} title={prefix + exact.format(abs)}>
    {prefix}{(full || abs < 0.0001 ? exact : compact).format(abs)}
  </span>;
}

function useSnapshots(api, query, refresh, delay = 0) {
  const [result, setResult] = useState({});
  useEffect(() => {
    if (!query) { setResult({}); return; }
    const controller = new AbortController();
    setResult({ loading: true });
    const timer = window.setTimeout(async () => {
      try {
        const data = await api(endpoint + query, { signal: controller.signal, cache: 'no-store' });
        if (!controller.signal.aborted) setResult(data);
      } catch {
        if (!controller.signal.aborted) setResult({ error: true });
      }
    }, delay);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [api, query, refresh, delay]);
  return result;
}

const errorAlert = <Alert showIcon type="error" message="快照读取失败，请刷新重试"/>;
export default function SnapshotComparison({ api, accounts, channels, refresh, range: selectedRange, setRange: onRangeChange }) {
  const [localRange, setLocalRange] = useState(() => reportPresetRange('monthToDate'));
  const range = selectedRange || localRange;
  const setRange = dates => { setLocalRange(dates); onRangeChange?.(dates); setPage(1); };
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const reload = () => { if (!document.hidden) setRevision(n => n + 1); };
    const timer = setInterval(reload, 120000);
    document.addEventListener('visibilitychange', reload);
    return () => { clearInterval(timer); document.removeEventListener('visibilitychange', reload); };
  }, []);
  const [filters, setFilters] = useState({});
  const [page, setPage] = useState(1);
  const [detail, setDetail] = useState(null);
  const update = patch => { setPage(1); setFilters(prev => ({ ...prev, ...patch })); };
  const dates = { start: dateString(range[0]), end: dateString(range[1]) };
  const query = new URLSearchParams({ ...dates, page, currentLinks:'1' });
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, String(value).trim());
  }
  const tooLong = range[1].diff(range[0], 'day') > 365;
  const result = useSnapshots(api, tooLong ? '' : query.toString(), refresh + revision, filters.domain ? 250 : 0);
  const history = useSnapshots(api, detail ? new URLSearchParams({ ...dates, keyId: detail.keyId }).toString() : '', refresh);
  const metric = (label, key, signed = false) => ({
    title: <NumericSortHeader label={label} direction={filters.sortBy === key ? filters.sortDir : ''}
      onSort={sortDir => update({ sortBy: key, sortDir })}/>,
    width: 108, align: 'right', dataIndex: key, render: value => amount(value, signed)
  });
  const columns = [
    { title: '数据日期', width: 120, render: (_, row) => <div className="table-identity">
      <strong>{row.statDate}</strong>{!!row.isClosed && <span><Tag>已关账</Tag></span>}
    </div> },
    { title: '域名 / 账号 / 渠道', width: 242, render: (_, row) => <div className="table-identity">
      <strong>{row.domain}</strong><span>{row.accountName} {row.networkCode}</span>
      <span>{row.channelName || (row.channelId ? '#' + row.channelId : '待分配')}</span>
    </div> },
    metric('当天末次', 'day0'), metric('T+1', 'day1'), metric('T+3', 'day3'), metric('T+7', 'day7'), metric('T+30', 'day30'),
    { ...metric('最新流水', 'latest'), width: 130, render: (value, row) => <div>
      {amount(value)}{row.latestDay != null && <div><Text type="secondary">T+{row.latestDay}</Text></div>}
    </div> },
    metric('报表流水', 'reportRevenue'), metric('净变动', 'reportChange', true),
    { ...metric('回退金额', 'rollbackRevenue'), render: value => <Text type={value > 0 ? 'danger' : undefined}>{amount(value)}</Text> },
    { title: '复查记录', width: 110, render: (_, row) => <div>
      {row.day1 == null ? <Tag>缺少基准</Tag> : row.reportChange == null ? <Tag>待复查</Tag> : null}
      {!!row.drops && <Tag color="red">曾下降</Tag>}
      <Button type="link" size="small" onClick={() => setDetail(row)}>查看明细</Button>
    </div> }
  ];
  return <Card title="同日流水对照（USD）">
    <Space direction="vertical" size={14} style={{ width: '100%' }}>
      <Text type="secondary">与数据报告共用日期范围。最新流水显示最近一次复查结果，回退金额和净变动按报表流水与次日基准计算。已关账月份按锁定金额对比。</Text>
      <Space wrap size={10}>
        <ReportDateFilter value={range} onChange={setRange}/>
        <Select allowClear showSearch optionFilterProp="label" placeholder="全部账号" style={{width:210}}
          value={filters.accountId} onChange={accountId => update({accountId})}
          options={accounts.map(a => ({value:a.id, label:a.name + ' (' + a.networkCode + ')'}))}/>
        <Select allowClear showSearch optionFilterProp="label" placeholder="全部渠道" style={{width:160}}
          value={filters.channelId} onChange={channelId => update({channelId})}
          options={channels.map(c => ({value:c.id, label:c.name}))}/>
        <Input allowClear placeholder="域名筛选" style={{width:190}} maxLength={253} value={filters.domain || ''}
          onChange={event => update({ domain:event.target.value })}/>
        <Space><Switch aria-label="仅看报表回退" checked={!!filters.rollbackOnly} onChange={on => update({rollbackOnly:on ? 1 : 0})}/>仅看报表回退</Space>
        <Space><Switch aria-label="仅看曾下降" checked={!!filters.dropsOnly} onChange={on => update({dropsOnly:on ? 1 : 0})}/>仅看曾下降</Space>
        <Button onClick={() => { setRange(reportPresetRange('monthToDate')); setFilters({}); setPage(1); }}>重置</Button>
      </Space>
      {result.summary && <>
        <Space wrap size={22}>
          {['次日基准','回退金额','净变动','报表流水'].map((label, index) => {
            const value = result.summary[['firstRevenue','rollbackRevenue','diffAmount','revenue'][index]];
            return <div key={label}><Text type="secondary">{label}</Text><div><Text strong type={index===1 && value>0 ? 'danger' : undefined}>{value==null?'—':money(value)}</Text></div></div>;
          })}
        </Space>
        <RevenueComparisonNote summary={result.summary}/>
      </>}
      {tooLong ? <Alert type="info" showIcon title="请选择不超过 366 天的数据日期范围"/> : result.error ? errorAlert : <Table rowKey="keyId" columns={columns} dataSource={result.items || []} loading={result.loading}
        locale={{emptyText:'所选范围暂无 GAM 快照'}} size="small"
        pagination={{current:page, pageSize:50, total:result.total || 0, showSizeChanger:false, onChange:setPage}}/>}
    </Space>
    <Modal title="历次复查明细" open={!!detail} width={820} footer={null} onCancel={() => setDetail(null)}>
      {detail && <Space direction="vertical" size={12} style={{width:'100%'}}>
        <Text strong>{detail.statDate} · {detail.domain} · {detail.accountName} · {detail.channelName || (detail.channelId ? '#' + detail.channelId : '待分配')}</Text>
        <Text type="secondary">{detail.timeZone || 'UTC'} · GAM REST · USD</Text>
        {!!detail.isClosed && <Alert type="info" showIcon message="本月已关账，后续复查不会改写原账单。"/>}
        {history.error ? errorAlert : <Table locale={{emptyText:'所选范围暂无 GAM 快照'}} rowKey="ageDays" size="small" dataSource={history.items || []}
          loading={history.loading} pagination={{pageSize:10,showSizeChanger:false,hideOnSinglePage:true}} columns={[
            {title:'拉取时间', width:210, render:(_, row) => monitorTime(row.pulledAt, detail.timeZone || 'UTC').text},
            {title:'复查日', width:100, render:(_, row) => 'T+' + row.ageDays},
            {title:'原始流水', align:'right', width:155, render:(_, row) => amount(row.amount, false, true)},
            {title:'较上次', align:'right', width:155, render:(_, row) => amount(row.changeAmount, true, true)},
            {title:'来源', width:110, render:(_, row) => row.origin === 'history' ? '历史监测' : 'GAM REST'}
          ]}/>}
        <Text type="secondary">流水下降可能来自报表修订，具体核减原因以 Google 付款单为准。对照差额不会重复扣款。</Text>
      </Space>}
    </Modal>
  </Card>;
}
