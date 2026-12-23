import React, { useEffect, useRef, useState } from 'react';
import { Alert, Button, Card, Form, Input, InputNumber, Modal, Segmented, Select, Space, Switch, Tag, Tooltip, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import SnapshotComparison from './SnapshotComparison.jsx';
import { ReloadOutlined, SendOutlined, SettingOutlined } from '@ant-design/icons';
import ReportDateFilter from './ReportDateFilter.jsx';
import NumericSortHeader from './NumericSortHeader.jsx';
import { monitorTime } from './monitorTime.js';
import { sessionFetch } from './sessionFetch.js';

const { Title, Text } = Typography;
const cadenceNames = { two_hours:'2小时', six_hours:'6小时', twelve_hours:'12小时', day:'24小时', three_days:'3天', week:'一周', month:'近30天（历史）' };
const coverageCadences = {two_hours:'2小时',six_hours:'6小时',twelve_hours:'12小时',day:'24小时',three_days:'3天',week:'一周',month:'30天（历史）',hour:'历史小时'};
import { money } from './formatAmounts.js';
const signedMoney = value => (Number(value) > 0 ? '+' : Number(value) < 0 ? '-' : '') + money(Math.abs(Number(value || 0)));
const signed = (value, suffix = '') => (Number(value) > 0 ? '+' : '') + Number(value || 0).toLocaleString('en-US', { maximumFractionDigits: suffix ? 2 : 0 }) + suffix;


async function api(path, options = {}) {
  const response = await sessionFetch(path, { credentials: 'include', ...options, headers: { 'Content-Type': 'application/json', ...(options.headers || {}) } });
  const data = await response.json().catch(() => ({}));
  if (!response.ok || data.ok === false) throw new Error(data.error || 'http_' + response.status);
  return data;
}

export default function RegressionMonitor({ channelMode = false, reportRange, setReportRange }) {
  const [view, setView] = useState('events');
  const [refresh, setRefresh] = useState(0);
  const comparing = !channelMode && view === 'snapshots';
  const [settings, setSettings] = useState(null);
  const [accounts, setAccounts] = useState([]);
  const [channels, setChannels] = useState([]);
  const [runs, setRuns] = useState([]);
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
  const [cadence, setCadence] = useState(null);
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
      if (cadence) q.set('cadence', cadence);
      if (domain.trim()) q.set('domain', domain.trim());
      if (alertsOnly) q.set('alertsOnly', '1');
      if (sort) { q.set('sortBy', sort.key); q.set('sortDir', sort.direction); }
      const prefix = channelMode ? '/api/channel/regression/' : '/api/admin/regression/';
      await Promise.all([
        api(prefix+'events?'+q,{signal:controller.signal,cache:'no-store'})
          .then(result=>{if(id===requestId.current){setRows(result.items||[]);setTotal(result.total||0);}})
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
    if (channelMode) { setSettings(null); setAccounts([]); setChannels([]); setRuns([]); return; }
    const results = await Promise.allSettled([
      api('/api/admin/regression/settings'), api('/api/admin/gam-accounts'), api('/api/admin/regression/runs'),
      api('/api/admin/regression/channels')
    ]);
    if (results[0].status === 'fulfilled') setSettings(results[0].value.settings);
    if (results[1].status === 'fulfilled') setAccounts(results[1].value.items || []);
    if (results[2].status === 'fulfilled') setRuns(results[2].value.items || []);
    if (results[3].status === 'fulfilled') setChannels(results[3].value.items || []);
    if (results.some(result => result.status === 'rejected')) message.error('部分监测信息读取失败，请刷新重试');
  };
  useEffect(() => { void loadMeta(); }, [channelMode]);
  useEffect(() => { if (comparing) return; const timer = window.setTimeout(loadEvents, domain ? 250 : 0); return () => { window.clearTimeout(timer); requestId.current += 1; eventRequest.current?.abort(); }; }, [comparing, channelMode, page, range?.[0]?.valueOf(), range?.[1]?.valueOf(), accountId, channelId, cadence, domain, alertsOnly, sort]);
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
  const deltaColor = value => Number(value)<0?'#bd5359':Number(value)>0?'#268064':'#748095';
  const metricPair = (row,key,label,format) => <div className="metric-pair" key={key}>
    <span>{numericTitle(label,key)}</span><strong style={{color:deltaColor(key.includes('Delta')||key==='differencePercent'?row[key]:0)}}>{format(row[key])}</strong>
  </div>;
  const columns = [
    {title:'域名 / 账号',width:255,render:(_,row)=><div className="table-identity"><strong>{row.domain}</strong><span>{row.accountName}</span></div>},
    {title:'监测时间',width:165,render:(_,row)=><div className="table-identity">
      <span className="table-timestamp">{monitorTime(row.createdAt,row.timeZone).text}</span><span>{monitorTime(row.createdAt,row.timeZone).zone}</span>
    </div>},
    {title:'对比区间',width:245,render:(_,row)=><div className="table-identity">
      <strong>{row.periodStart===row.periodEnd?row.periodEnd:row.periodStart+' ~ '+row.periodEnd}</strong>
      <span>{row.baselineStart&&row.baselineEnd?'对比 '+row.baselineStart+' ~ '+row.baselineEnd:'对比同日上次快照'}</span>
      <span>{cadenceNames[row.cadence]}</span>
      <span>最早确认下修日：{row.dropStartDate||'—'}</span>
    </div>},
    {title:'收益对比',width:190,render:(_,row)=><div className="metric-stack">
      {metricPair(row,'oldRevenue','原收入',money)}
      {metricPair(row,'newRevenue','新收入',money)}
      {metricPair(row,'revenueDelta','收入变化',signedMoney)}
      {metricPair(row,'differencePercent','差异率',value=>signed(value,'%'))}
    </div>},
    {title:'流量变化',width:170,render:(_,row)=><div className="metric-stack">
      {metricPair(row,'requestsDelta','请求数',value=>signed(value))}
      {metricPair(row,'impressionsDelta','展示数',value=>signed(value))}
      {metricPair(row,'clicksDelta','点击数',value=>signed(value))}
    </div>},
    {title:'通知状态',width:120,render:(_,row)=><Space direction="vertical" size={6}>
      <Tag title={row.alertError||''} color={row.alertStatus==='sent'?'green':row.alertStatus==='failed'?'red':row.alertStatus==='pending'?'blue':'default'}>
        {({sent:'已发送',failed:'发送失败',pending:'待发送',disabled:'未启用',duplicate:'已去重',paused_suppressed:'停投影响，未推送',ownership_suppressed:'渠道已转移，未推送',not_triggered:'未触发'})[row.alertStatus]||row.alertStatus}
      </Tag><Text type="secondary">GAM REST</Text>
    </Space>}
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
  const latest = runs.find(run => run.status === 'success');
  return <Space direction="vertical" size={16} className="page-stack regression-monitor">
    <div className="page-heading"><div><Title level={2}>{channelMode?'我的数据回退':'数据回退监测'}</Title><Text type="secondary">{channelMode?'仅显示已分配到本渠道域名的收入回退与覆盖率告警。':'比较真实 GAM REST 报表，按账号时区计算日期；登录可直接查看最近监测结果'}</Text></div>
      <Space><Button icon={<ReloadOutlined/>} loading={!comparing && loading} onClick={() => { if(!channelMode)void loadMeta(); if(comparing) setRefresh(v => v+1); else void loadEvents(); }}>刷新记录</Button>
        {!channelMode&&<Button icon={<SendOutlined/>} loading={testing} disabled={!settings?.webhookConfigured} onClick={sendTest}>发送测试告警</Button>}
        {!channelMode&&<Button type="primary" icon={<SettingOutlined/>} onClick={openSettings}>通知条件设置</Button>}</Space></div>
    {!channelMode && <Segmented value={view} onChange={setView} options={[
      { label:'监测与告警', value:'events' }, { label:'同日流水对照', value:'snapshots' }
    ]}/>}
    {comparing ? <SnapshotComparison range={reportRange} setRange={dates => { setReportRange?.(dates); setRange(dates); setPage(1); }} api={api} accounts={accounts} channels={channels} refresh={refresh}/> : <>
    {!channelMode&&<Alert showIcon type="info" message={
      '收入告警' + (settings?.feishuEnabled ? '已启用' : '未启用') + '；覆盖率告警' + (settings?.coverageFeishuEnabled ? '已启用' : '未启用')
    } description={'收入条件：原收入 > ' + money(settings?.minRevenue ?? 50) + ' 且下降 ≥ ' + Number(settings?.minDropPercent ?? 2).toFixed(2) + '%。覆盖率按2小时、6小时、12小时、24小时、3天和一周比较前一等长周期；当前匹配率低于70%，下降 ≥ ' + Number(settings?.minCoverageDropPoints ?? 30).toFixed(2) + ' 个百分点，且两个周期各有 ≥ ' + Number(settings?.minCoverageRequests ?? 100) + ' 次请求时报警。周期按账号时区计算，完整数据同步后按子域名和广告单元发送，归档单元不计入。'}/>}
    {!channelMode&&latest && <Text type="secondary">最近完成：{latest.accountName} · {cadenceNames[latest.cadence]} · {monitorTime(latest.finishedAt, latest.timeZone).text}（{monitorTime(latest.finishedAt, latest.timeZone).zone}）</Text>}
    {runs[0]?.status === 'failed' && <Alert type="warning" showIcon message={'最近一次监测失败：' + runs[0].accountName + ' · ' + cadenceNames[runs[0].cadence]} description={runs[0].detail || '请检查 GAM 账号同步状态'} />}
    {runs[0]?.status === 'skipped' && <Alert type="info" showIcon message={'最近一次监测暂未比较：' + runs[0].accountName + ' · ' + cadenceNames[runs[0].cadence]} description={runs[0].detail || '等待 GAM 返回可比较的完整数据'} />}
    <Card className="regression-filters"><Space wrap size={12}>
      <ReportDateFilter value={range} onChange={dates => { setPage(1); setRange(dates); if (dates) setReportRange?.(dates); }} allowAll />
      {!channelMode&&<Select allowClear showSearch optionFilterProp="label" placeholder="全部账号" style={{width:210}} value={accountId} onChange={updateFilter(setAccountId)} options={accounts.map(account => ({value:account.id,label:account.name + ' (' + account.networkCode + ')'}))}/>}
      {!channelMode&&<Select allowClear showSearch optionFilterProp="label" aria-label="渠道" placeholder="全部渠道" style={{width:190}} value={channelId} onChange={updateFilter(setChannelId)} options={channels.map(channel => ({value:channel.id,label:channel.name}))}/>}
      <Select allowClear placeholder="全部时间段" style={{width:190}} value={cadence} onChange={updateFilter(setCadence)} options={Object.entries(cadenceNames).map(([value,label]) => ({value,label}))}/>
      <Input allowClear placeholder="域名筛选" style={{width:205}} value={domain} onChange={event => {setPage(1); setDomain(event.target.value);}} onPressEnter={loadEvents}/>
      <Button onClick={() => {setPage(1); loadEvents();}}>搜索</Button>
      <Space><Switch aria-label="仅看已触发" checked={alertsOnly} onChange={updateFilter(setAlertsOnly)}/><Tooltip title="达到收入回退阈值，包含已发送、待发送、发送失败及通知未启用的记录"><Text>仅看已触发</Text></Tooltip></Space>
      <Button onClick={() => {setRange(null);setAccountId(null);setChannelId(null);setCadence(null);setDomain('');setAlertsOnly(false);setSort(null);setPage(1);}}>重置</Button>
    </Space></Card>
    <Card className="regression-table" title={'监测记录（' + total + '）'}><Table rowKey="id" loading={loading} dataSource={rows} columns={columns} size="middle" scroll={{x:1850}}
      pagination={{current:page,pageSize:100,total,showSizeChanger:false,onChange:setPage}} locale={{emptyText:'暂无可比较的变化记录；首次同步会先建立基准快照'}}/></Card>
    <Card className="regression-table" title="覆盖率下降告警（最近 100 条）"><Table rowKey={row=>row.eventKey||row.id} loading={coverageLoading} dataSource={coverageRows}
      columns={coverageColumns} size="small" scroll={{x:1200}} pagination={false} locale={{emptyText:'暂无覆盖率告警；每次 GAM REST 同步成功后自动检测'}}/></Card>
    </>}
    {!channelMode&&<Modal title="数据回退通知条件" open={modal} onCancel={() => setModal(false)} onOk={() => form.submit()} confirmLoading={saving} okText="保存条件" destroyOnHidden>
      <Alert showIcon type="info" style={{marginBottom:16}} message="覆盖率按2小时、6小时、12小时、24小时、3天和一周比较前一等长周期；当前匹配率低于70%，两个周期请求量均需达标。"/>
      <Form form={form} layout="vertical" onFinish={saveSettings}>
        <Form.Item name="feishuEnabled" label="收入回退飞书通知" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item>
        <Form.Item name="coverageFeishuEnabled" label="覆盖率下降飞书通知" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item>
        <Space align="start" style={{display:'flex'}}><Form.Item name="minRevenue" label="原收入大于（美元）" rules={[{required:true}]}><InputNumber min={0} precision={2} style={{width:180}} prefix="$"/></Form.Item>
          <Form.Item name="minDropPercent" label="收入下降幅度不低于（%）" rules={[{required:true}]}><InputNumber min={0.01} max={100} precision={2} style={{width:180}} suffix="%"/></Form.Item></Space>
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
