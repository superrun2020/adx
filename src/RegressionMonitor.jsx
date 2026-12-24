import React, { useEffect, useRef, useState } from 'react';
import { Alert, Button, Card, Form, Input, InputNumber, Modal, Segmented, Select, Space, Switch, Tag, Tooltip, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import SnapshotComparison from './SnapshotComparison.jsx';
import { ReloadOutlined, SendOutlined, SettingOutlined } from '@ant-design/icons';
import ReportDateFilter from './ReportDateFilter.jsx';
import NumericSortHeader from './NumericSortHeader.jsx';
import { monitorTime } from './monitorTime.js';
import amount from './CheckpointAmount.jsx';
import { records, sessionJson as api } from './sessionFetch.js';

const { Title, Text } = Typography;
const coverageCadences = {two_hours:'2小时',six_hours:'6小时',twelve_hours:'12小时',day:'24小时',three_days:'3天',week:'一周',month:'30天（历史）',hour:'历史小时'};
import { money, finiteValue } from './formatAmounts.js';
function dropRate(value) {
  const n = finiteValue(value);
  if (n === null) return '—';
  return Math.abs(n) < 0.01 ? '<0.01%' : Math.abs(n).toFixed(2) + '%';
}
const traffic = [['请求','requestsDelta'],['展示','impressionsDelta'],['点击','clicksDelta']];
const checkpoints = [1, 3, 7, 30];

export default function RegressionMonitor({ channelMode = false, reportRange, setReportRange }) {
  const [view, setView] = useState('events');
  const [refresh, setRefresh] = useState(0);
  const comparing = !channelMode && view === 'snapshots';
  const [settings, setSettings] = useState(null);
  const [accounts, setAccounts] = useState([]);
  const [channels, setChannels] = useState([]);
  const [rows, setRows] = useState([]);
  const [coverageRows, setCoverageRows] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [coverageLoading,setCoverageLoading]=useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [modal, setModal] = useState(false);
  const [range, setRange] = useState(reportRange || null);
  const [accountId, setAccountId] = useState(null);
  const [channelId, setChannelId] = useState(null);
  const [domain, setDomain] = useState('');
  const [alertsOnly, setAlertsOnly] = useState(false);
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState(null);
  const [form] = Form.useForm();
  const requestId = useRef(0);
  const eventRequest=useRef(null);

  const loadEvents = async () => {
    const id = ++requestId.current;
    eventRequest.current?.abort();
    const controller=new AbortController();
    eventRequest.current=controller;
    setLoading(true);
    setCoverageLoading(true);
    try {
      const q = new URLSearchParams({ page: String(page) });
      if (range?.[0] && range?.[1]) { q.set('start', range[0].format('YYYY-MM-DD')); q.set('end', range[1].format('YYYY-MM-DD')); }
      if (accountId) q.set('accountId', String(accountId));
      if (!channelMode && channelId) q.set('channelId', String(channelId));
      if (domain.trim()) q.set('domain', domain.trim());
      const incomeQuery = new URLSearchParams(q);
      incomeQuery.set('checkpoints', '1');

      if (!channelMode && alertsOnly) incomeQuery.set('alertsOnly', '1');
      if (sort) { incomeQuery.set('sortBy', sort.key); incomeQuery.set('sortDir', sort.direction); }
      const prefix = channelMode ? '/api/channel/regression/' : '/api/admin/regression/';
      await Promise.all([
        api(prefix+'events?'+incomeQuery,{signal:controller.signal,cache:'no-store'})
          .then(result => {
            if (id !== requestId.current) return;
            if (!result.checkpoints || !Number.isSafeInteger(result.total) || result.total < 0) {
              throw new Error('请刷新后重试');
            }
            const items = records(result.items);
            if (!items.length && page > 1) { setPage(1); return; }
            setRows(items);
            setTotal(result.total);
          })
          .catch(error=>{if(id===requestId.current&&!controller.signal.aborted){setRows([]);setTotal(0);message.error('收入监测记录读取失败：'+error.message);}})
          .finally(()=>{if(id===requestId.current)setLoading(false);}),
        api(prefix+'coverage-events?'+q,{signal:controller.signal,cache:'no-store'})
          .then(result=>{if(id===requestId.current)setCoverageRows(result.items||[]);})
          .catch(error=>{if(id===requestId.current&&!controller.signal.aborted){setCoverageRows([]);message.error('覆盖率告警记录读取失败：'+error.message);}})
          .finally(()=>{if(id===requestId.current)setCoverageLoading(false);})
      ]);
    } catch (error) { if (id === requestId.current) message.error('监测记录读取失败：' + error.message); }
    finally { if (id === requestId.current) {setLoading(false);setCoverageLoading(false);} }
  };
  const loadMeta = async () => {
    if (channelMode) { setSettings(null); setAccounts([]); setChannels([]); return; }
    const results = await Promise.allSettled([
      api('/api/admin/regression/settings'), api('/api/admin/gam-accounts'),
      api('/api/admin/regression/channels')
    ]);
    if (results[0].status === 'fulfilled') setSettings(results[0].value.settings);
    if (results[1].status === 'fulfilled') setAccounts(results[1].value.items || []);
    if (results[2].status === 'fulfilled') setChannels(results[2].value.items || []);
    if (results.some(result => result.status === 'rejected')) message.error('部分监测信息读取失败，请刷新重试');
  };
  useEffect(() => { void loadMeta(); }, [channelMode]);
  useEffect(() => { if (comparing) return; const timer = window.setTimeout(loadEvents, domain ? 250 : 0); return () => { window.clearTimeout(timer); requestId.current += 1; eventRequest.current?.abort(); }; }, [comparing, channelMode, page, range?.[0]?.valueOf(), range?.[1]?.valueOf(), accountId, channelId, domain, alertsOnly, sort]);
  const updateFilter = setter => value => { setPage(1); setter(value); };
  const openSettings = () => {
    form.setFieldsValue({ feishuEnabled: Boolean(settings?.feishuEnabled),
      coverageFeishuEnabled: settings?.coverageFeishuEnabled ?? true, minRevenue: settings?.minRevenue ?? 50,
      minDropPercent: settings?.minDropPercent ?? 2,
      minCoverageDropPoints: settings?.minCoverageDropPoints ?? 30,
      minCoverageRequests: settings?.minCoverageRequests ?? 100,
      webhook: '', signingSecret: '', clearWebhook: false, clearSigningSecret: false });
    setModal(true);
  };
  const saveSettings = async values => {
    setSaving(true);
    try {
      const result = await api('/api/admin/regression/settings', { method: 'PUT', body: JSON.stringify(values) });
      setSettings(result.settings);
      setModal(false);
      message.success('通知条件已保存');
    } catch (error) { message.error('保存失败：' + error.message); }
    finally { setSaving(false); }
  };
  const sendTest = async () => {
    setTesting(true);
    try {
      await api('/api/admin/regression/test', { method: 'POST' });
      message.success('已发送示例告警到飞书；示例数据不会写入监测记录');
    } catch (error) { message.error('测试告警发送失败：' + error.message); }
    finally { setTesting(false); }
  };

  const numericTitle = (label, key) => <NumericSortHeader label={label}
    direction={sort?.key === key ? sort.direction : ''}
    onSort={direction => { setPage(1); setSort({ key, direction }); }}/>;
  const columns = [
    {title:channelMode ? '域名' : '域名 / 账号 / 渠道',width:266,render:(_,row)=><div className="table-identity">
      <strong title={row.domain}>{row.domain}</strong>
      {!channelMode && <><span>{row.accountName}</span><span>{row.channelName || '待分配'}</span></>}
    </div>},
    {title:'数据日',className:'rollback-date',width:120,render:(_,row)=><div className="table-identity">
      <strong>{row.statDate}</strong>
      {Number(row.isClosed) === 1 && <span>已关账</span>}
    </div>},
    ...checkpoints.map(day => ({
      title:numericTitle(day === 1 ? 'T+1 基准' : 'T+' + day, 'day' + day),
      dataIndex:'day' + day, width:day === 1 ? 110 : 94,
      render:value=>amount(value)
    })),
    {title:numericTitle('最新复查','latest'),width:115,render:(_,row)=>{
      const time = monitorTime(row.latestAt,row.timeZone);
      return <div className="table-identity" title={time.text + ' · ' + time.zone}>
        <strong>{amount(row.latest)}</strong><span>T+{row.latestDay}</span>
      </div>;
    }},
    {title:numericTitle('回退差额','revenueDelta'),width:116,render:(_,row)=>
      <div className="table-identity">
        <strong>{amount(row.revenueDelta,true)}</strong>
        <span>{numericTitle('降幅','differencePercent')} {dropRate(row.differencePercent)}</span>
      </div>},
    {title:'流量变化',className:'rollback-flow',width:132,render:(_,row)=><div className="rollback-traffic">
      {traffic.map(([label,key]) => {
        const n = finiteValue(row[key]);
        return <div key={key}>{numericTitle(label,key)}<span>{n === null ? '—' : n.toLocaleString('en-US',{signDisplay:'exceptZero'})}</span></div>;
      })}
    </div>},
    ...(channelMode ? [] : [{title:'通知状态',width:95,render:(_,row)=>
      <Tag color={row.alertStatus==='sent'?'green':row.alertStatus==='failed'?'red':row.alertStatus==='pending'?'blue':'default'}>
        {({sent:'已发送',failed:'发送失败',pending:'待发送',disabled:'未启用',ownership_suppressed:'已跳过'})[row.alertStatus] || '未触发'}
      </Tag>}])
  ];
  const coverageColumns = [
    {title:'周期 / 比较区间',width:270,render:(_,row)=><Space direction="vertical" size={2}>
      <Tag>{coverageCadences[row.cadence]||'历史小时'}</Tag>
      <Text>{row.cadence==='hour' ? row.reportDate+' '+String(row.reportHour).padStart(2,'0')+':00' : row.periodStart+' – '+(row.periodEnd||row.reportDate)}</Text>
      {row.baselineStart&&<Text type="secondary"><span>对比</span> {row.baselineStart} – {row.baselineEnd}</Text>}
      <Text type="secondary">{row.timeZone||'UTC'}</Text>
    </Space>},
    {title:'账号',dataIndex:'accountName',width:170},
    {title:'渠道',dataIndex:'channelName',width:120,render:value=>value || '未关联渠道'},
    {title:'子域名 / 广告单元',width:300,render:(_,row)=><Space direction="vertical" size={2}><Text strong>{row.domain}</Text>{row.adUnit&&<Text type="secondary">广告单元：{row.adUnit}{row.adUnitId&&`（ID ${row.adUnitId}）`}</Text>}</Space>},
    {title:'覆盖率',width:175,align:'right',sorter:(a,b)=>Number(a.currentCoverage)-Number(b.currentCoverage),
      render:(_,row)=>Number(row.baselineCoverage || 0).toFixed(2) + '% → ' + Number(row.currentCoverage || 0).toFixed(2) + '%'},
    {title:'下降',width:120,align:'right',sorter:(a,b)=>(a.baselineCoverage-a.currentCoverage)-(b.baselineCoverage-b.currentCoverage),
      render:(_,row)=>(Number(row.baselineCoverage || 0)-Number(row.currentCoverage || 0)).toFixed(2) + ' 个百分点'},
    {title:'请求数',width:160,align:'right',sorter:(a,b)=>a.currentRequests-b.currentRequests,
      render:(_,row)=>Number(row.baselineRequests).toLocaleString() + ' → ' + Number(row.currentRequests).toLocaleString()},
    {title:'通知',dataIndex:'status',width:100,render:value=><Tag color={value==='sent'?'green':value==='failed'?'red':'default'}>{({sent:'已发送',failed:'发送失败',pending:'待发送',recovered:'已恢复',suppressed:'已跳过',hourly_disabled:'已停用'})[value] || value}</Tag>}
  ];
  return <Space direction="vertical" size={16} className="page-stack regression-monitor">
    <div className="page-heading"><div><Title level={2}>{channelMode?'我的数据回退':'数据回退监测'}</Title><Text type="secondary">{channelMode?'仅显示已分配域名的分成后收入回退和覆盖率告警。':'GAM REST · 按账号时区复查同一数据日的收入'}</Text></div>
      <Space><Button icon={<ReloadOutlined/>} loading={!comparing && loading} onClick={() => { if(!channelMode)void loadMeta(); if(comparing) setRefresh(v => v+1); else void loadEvents(); }}>刷新记录</Button>
        {!channelMode&&<Button icon={<SendOutlined/>} loading={testing} disabled={!settings?.webhookConfigured} onClick={sendTest}>发送测试告警</Button>}
        {!channelMode&&<Button type="primary" icon={<SettingOutlined/>} onClick={openSettings}>通知条件设置</Button>}</Space></div>
    {!channelMode && <Segmented value={view} onChange={setView} options={[
      { label:'监测与告警', value:'events' }, { label:'同日流水对照', value:'snapshots' }
    ]}/>}
    {comparing ? <SnapshotComparison range={reportRange} setRange={dates => { setReportRange?.(dates); setRange(dates); setPage(1); }} api={api} accounts={accounts} channels={channels} refresh={refresh}/> : <>
    {!channelMode&&<Alert showIcon type="info" message={
      '回退告警' + (settings?.feishuEnabled ? '已启用' : '未启用') + '；覆盖率告警' + (settings?.coverageFeishuEnabled ? '已启用' : '未启用')
    } description={'回退条件：同一数据日 T+1 基准大于 ' + money(settings?.minRevenue ?? 50) + ' 且下降 ≥ ' + Number(settings?.minDropPercent ?? 2).toFixed(2) + '%。覆盖率按2小时、6小时、12小时、24小时、3天和一周比较前一等长周期。'}/>}
    <Card className="regression-filters"><Space wrap size={12}>
      <ReportDateFilter value={range} onChange={dates => { setPage(1); setRange(dates); if (dates) setReportRange?.(dates); }} allowAll />
      {!channelMode&&<Select allowClear showSearch optionFilterProp="label" placeholder="全部账号" style={{width:210}} value={accountId} onChange={updateFilter(setAccountId)} options={accounts.map(account => ({value:account.id,label:account.name + ' (' + account.networkCode + ')'}))}/>}
      {!channelMode&&<Select allowClear showSearch optionFilterProp="label" aria-label="渠道" placeholder="全部渠道" style={{width:190}} value={channelId} onChange={updateFilter(setChannelId)} options={channels.map(channel => ({value:channel.id,label:channel.name}))}/>}
      <Input allowClear placeholder="域名筛选" style={{width:205}} value={domain} onChange={event => {setPage(1); setDomain(event.target.value);}} onPressEnter={() => page === 1 ? loadEvents() : setPage(1)}/>
      <Button onClick={() => page === 1 ? loadEvents() : setPage(1)}>搜索</Button>
      {!channelMode && <Space><Switch aria-label="仅看已触发" checked={alertsOnly} onChange={updateFilter(setAlertsOnly)}/><Tooltip title="达到收入回退阈值，包含已发送、待发送、发送失败及通知未启用的记录"><Text>仅看已触发</Text></Tooltip></Space>}
      <Button onClick={() => {setRange(null);setAccountId(null);setChannelId(null);setDomain('');setAlertsOnly(false);setSort(null);setPage(1);}}>重置</Button>
    </Space></Card>
    <Card className="regression-table rollback-table" title={'已回退（' + total + '）'}>
      <div className="rollback-hint">T 为数据日。仅显示最新复查低于 T+1 基准的记录，每天取最后一次成功拉取的金额。「—」表示暂无快照。</div>
      <Table rowKey="id" loading={loading} dataSource={rows} columns={columns} size="small"
      pagination={{current:page,pageSize:100,total,showSizeChanger:false,onChange:setPage}} locale={{emptyText:'当前范围暂无低于 T+1 基准的回退记录'}}/></Card>
    <Card className="regression-table" title="覆盖率下降告警（最近 100 条）"><Table rowKey={row=>row.eventKey||row.id} loading={coverageLoading} dataSource={coverageRows}
      columns={coverageColumns} size="small" scroll={{x:1200}} pagination={false} locale={{emptyText:'暂无覆盖率告警；每次 GAM REST 同步成功后自动检测'}}/></Card>
    </>}
    {!channelMode&&<Modal title="数据回退通知条件" open={modal} onCancel={() => setModal(false)} onOk={() => form.submit()} confirmLoading={saving} okText="保存条件" destroyOnHidden>
      <Alert showIcon type="info" style={{marginBottom:16}} message="覆盖率按2小时、6小时、12小时、24小时、3天和一周比较前一等长周期；当前匹配率低于70%，两个周期请求量均需达标。"/>
      <Form form={form} layout="vertical" onFinish={saveSettings}>
        <Form.Item name="feishuEnabled" label="收入回退飞书通知" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item>
        <Form.Item name="coverageFeishuEnabled" label="覆盖率下降飞书通知" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item>
        <Space align="start" style={{display:'flex'}}><Form.Item name="minRevenue" label="T+1 基准大于（美元）" rules={[{required:true}]}><InputNumber min={0} precision={2} style={{width:180}} prefix="$"/></Form.Item>
          <Form.Item name="minDropPercent" label="回退幅度不低于（%）" rules={[{required:true}]}><InputNumber min={0.01} max={100} precision={2} style={{width:180}} suffix="%"/></Form.Item></Space>
        <Space align="start" style={{display:'flex'}}><Form.Item name="minCoverageDropPoints" label="覆盖率下降至少（百分点）" rules={[{required:true}]}><InputNumber min={0.01} max={100} precision={2} style={{width:180}}/></Form.Item>
          <Form.Item name="minCoverageRequests" label="对比两周期各至少请求数" rules={[{required:true}]}><InputNumber min={1} precision={0} style={{width:180}}/></Form.Item></Space>
        <Form.Item name="webhook" label={'飞书机器人 Webhook' + (settings?.webhookConfigured ? '（已配置；留空保持原值）' : '')}><Input.Password placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..." autoComplete="off"/></Form.Item>
        <Form.Item name="signingSecret" label="签名密钥（可选，留空保持原值）"><Input.Password autoComplete="off"/></Form.Item>
        <Form.Item name="clearSigningSecret" label="清除现有签名密钥" valuePropName="checked"><Switch/></Form.Item>
        <Form.Item name="clearWebhook" label="移除现有 Webhook" valuePropName="checked"><Switch/></Form.Item>
      </Form>
    </Modal>}
  </Space>;
}
