import { monitorPaths } from './viewReads.js';
import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, Form, Input, InputNumber, Modal, Select, Space, Switch, Table, Tag, Tooltip, Typography, message } from 'antd';
import FitTable from './FitTable.jsx';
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
const followUps = [3, 7, 15];
const sentStates = {
  sent:['已发送','green'], failed:['发送失败','red'], pending:['待发送','blue'],
  disabled:['通知已关'], ownership_suppressed:['归属已变']
};

function AlertReason({row, settings}) {
  const event=sentStates[row.alertStatus];
  if (event) return <Tag color={event[1]}>{event[0]}</Tag>;
  const rate=finiteValue(row.differencePercent);
  let reason='无发送记录';
  if (!row.channelName) reason='待分配';
  else if (settings && finiteValue(row.day1)!=null && row.day1<=settings.minRevenue) reason='基准金额低';
  else if (settings && rate!=null && -rate<settings.minDropPercent-1e-9) reason='降幅未达标';
  else if (settings && (!settings.feishuEnabled || !settings.webhookConfigured)) reason='通知已关';
  return <Tag>{reason}</Tag>;
}

function AlertRules({settings:s}) {
  if(!s) return null;
  const hours=s.dispatchHoursBeijing?.map(h=>String(h).padStart(2,'0')+':00').join(' / ');
  const status=on=><Tag color={on && s.webhookConfigured?'green':'default'}>{!on?'未启用':s.webhookConfigured?'已启用':'未配置机器人'}</Tag>;
  return <div className="monitor-rules">
    <div><strong>收入回退</strong>{status(s.feishuEnabled)}
      <span>T+1 &gt; {money(s.minRevenue)}</span><span><span>降幅</span> ≥ {s.minDropPercent}%</span>
      {hours && <span><span>北京时间</span> {hours} <span>当小时同步成功后发送</span></span>}
    </div>
    <div><strong>覆盖率下降</strong>{status(s.coverageFeishuEnabled)}
      <span><span>当前覆盖率</span> &lt; 70%</span><span><span>下降</span> ≥ {s.minCoverageDropPoints} <span>个百分点</span></span>
      <span><span>请求数门槛 ≥</span> {s.minCoverageRequests}</span><span>同步后检查</span>
    </div>
  </div>;
}

export default function RegressionMonitor({ channelMode = false, reportRange, setReportRange }) {
  const [settings, setSettings] = useState(null);
  const [accounts, setAccounts] = useState([]);
  const [channels, setChannels] = useState([]);
  const [rows, setRows] = useState([]);
  const [coverageRows, setCoverageRows] = useState([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState(false);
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
  const [refresh, setRefresh] = useState(0);
  const [submitted, setSubmitted] = useState('');
  const [metaRevision, setMetaRevision] = useState(0);
  const typing = domain !== submitted;
  useEffect(() => {
    if (!typing) return;
    const timer = setTimeout(() => { setPage(1); setSubmitted(domain); }, 220);
    return () => clearTimeout(timer);
  }, [domain,typing]);
  const search = () => {
    setPage(1);
    setSubmitted(domain);
  };
  const [incomePath, coveragePath] = monitorPaths(channelMode, {
    start:range?.[0]?.format('YYYY-MM-DD'), end:range?.[1]?.format('YYYY-MM-DD'),
    accountId,channelId,domain:submitted,page,sort,alertsOnly
  });
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setLoading(true);
    setLoadError(false);
    api(incomePath,{signal,cache:'no-store'}).then(result => {
      if (signal.aborted) return;
      if (!result.checkpoints || !Number.isSafeInteger(result.total) || result.total < 0) {
        throw new Error('请刷新后重试');
      }
      const items = records(result.items);
      if (!items.length && page > 1) { setPage(1); return; }
      setRows(items);
      setTotal(result.total);
    }).catch(error => {
      if (signal.aborted) return;
      setRows([]); setTotal(0); setLoadError(true);
      message.error('收入监测记录读取失败：'+error.message);
    }).finally(() => { if (!signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [incomePath, refresh]);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    setCoverageLoading(true);
    api(coveragePath,{signal,cache:'no-store'}).then(result => {
      if (!signal.aborted) setCoverageRows(records(result.items));
    }).catch(error => {
      if (signal.aborted) return;
      setCoverageRows([]);
      message.error('覆盖率告警记录读取失败：'+error.message);
    }).finally(() => { if (!signal.aborted) setCoverageLoading(false); });
    return () => controller.abort();
  }, [coveragePath, refresh]);

  useEffect(() => {
    if (channelMode) return;
    const controller = new AbortController();
    const { signal } = controller;
    const resources = [
      ['regression/settings', result => setSettings(result.settings)],
      ['gam-accounts', result => setAccounts(records(result.items))],
      ['regression/channels', result => setChannels(records(result.items))]
    ];
    let warned = false;
    for (const [path,apply] of resources) {
      api('/api/admin/'+path,{signal}).then(result => {
        if (!signal.aborted) apply(result);
      }).catch(() => {
        if (!signal.aborted && !warned) message.error('部分监测信息读取失败，请刷新重试');
        warned = true;
      });
    }
    return () => controller.abort();
  }, [channelMode, metaRevision]);
  const updateFilter = setter => value => { setPage(1); setter(value); };
  const openSettings = () => {
    form.setFieldsValue({ feishuEnabled: Boolean(settings?.feishuEnabled),
      coverageFeishuEnabled: settings?.coverageFeishuEnabled ?? true, minRevenue: settings?.minRevenue ?? 20,
      minDropPercent: settings?.minDropPercent ?? 5,
      minCoverageDropPoints: settings?.minCoverageDropPoints ?? 15,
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
  const identity = (title,dataIndex,limit) => ({
    title, dataIndex, render:value=><Tooltip title={value} trigger={['hover','click']}>
      <span className="monitor-label" style={{maxWidth:limit}}>{value || '—'}</span>
    </Tooltip>
  });
  const columns = [
    {...identity('域名','domain',185),fixed:'left'},
    ...(channelMode ? [] : [identity('账号','accountName',142),identity('渠道','channelName',110)]),
    {title:'数据日',render:(_,row)=><>{row.statDate} {Number(row.isClosed)===1 && <Tag>已关账</Tag>}</>},
    {title:numericTitle('T+1 基准','day1'),dataIndex:'day1',render:v=>amount(v)},
    {title:numericTitle('最新复查','latest'),render:(_,row)=>{
      const time=monitorTime(row.latestAt,row.timeZone);
      return <Tooltip title={time.text+' · '+time.zone} trigger={['hover','click']}>
        <span><strong>{amount(row.latest)}</strong> <Text type="secondary">T+{row.latestDay}</Text></span>
      </Tooltip>;
    }},
    {title:numericTitle('回退差额','revenueDelta'),dataIndex:'revenueDelta',render:v=>amount(v,true)},
    {title:numericTitle('降幅','differencePercent'),dataIndex:'differencePercent',render:dropRate},
    ...(channelMode ? [] : [{title:'飞书通知',render:(_,row)=><AlertReason row={row} settings={settings}/>}]),
    ...followUps.map(day=>({
      title:numericTitle('T+'+day,'day'+day),dataIndex:'day'+day,
      render:(v,row)=>v!=null?amount(v):<Text type="secondary">{row.latestDay>=day?'无快照':'—'}</Text>
    })),
    ...[['请求变化','requestsDelta'],['展示变化','impressionsDelta'],['点击变化','clicksDelta']].map(([label,key])=>({
      title:numericTitle(label,key),dataIndex:key,
      render:v=>finiteValue(v)?.toLocaleString('en-US',{signDisplay:'exceptZero'}) ?? '—'
    }))
  ].map(column=>({...column,align:'center'}));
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
      <Space><Button icon={<ReloadOutlined/>} loading={loading} onClick={() => { setMetaRevision(n => n+1); setSubmitted(domain); if (typing) setPage(1); setRefresh(n => n+1); }}>刷新记录</Button>
        {!channelMode&&<Button icon={<SendOutlined/>} loading={testing} disabled={!settings?.webhookConfigured} onClick={sendTest}>发送测试告警</Button>}
        {!channelMode&&<Button type="primary" icon={<SettingOutlined/>} disabled={!settings} onClick={openSettings}>通知条件设置</Button>}</Space></div>
    {!channelMode&&<AlertRules settings={settings}/>}
    <Card className="regression-filters"><Space wrap size={12}>
      <ReportDateFilter value={range} onChange={dates => { setPage(1); setRange(dates); if (dates) setReportRange?.(dates); }} allowAll />
      {!channelMode&&<Select allowClear showSearch optionFilterProp="label" placeholder="全部账号" style={{width:210}} value={accountId} onChange={updateFilter(setAccountId)} options={accounts.map(account => ({value:account.id,label:account.name + ' (' + account.networkCode + ')'}))}/>}
      {!channelMode&&<Select allowClear showSearch optionFilterProp="label" aria-label="渠道" placeholder="全部渠道" style={{width:190}} value={channelId} onChange={updateFilter(setChannelId)} options={channels.map(channel => ({value:channel.id,label:channel.name}))}/>}
      <Input allowClear placeholder="域名筛选" style={{width:205}} value={domain} onChange={event => setDomain(event.target.value)} onPressEnter={search}/>
      <Button onClick={search}>搜索</Button>
      {!channelMode && <Space><Switch aria-label="仅看回退告警" checked={alertsOnly} onChange={updateFilter(setAlertsOnly)}/><Tooltip title="仅显示本次复查有告警记录的收入回退"><Text>仅看回退告警</Text></Tooltip></Space>}
      <Button onClick={() => {setRange(null);setAccountId(null);setChannelId(null);setDomain('');setSubmitted('');setAlertsOnly(false);setSort(null);setPage(1);}}>重置</Button>
    </Space></Card>
    <Card className="regression-table rollback-table" title={<><span>已回退</span>（{total}）</>}>
      <div className="rollback-hint">同一数据日的最新收入低于 T+1 才记为回退。各日取最后一次成功快照，空缺不按零计算。</div>
      <Table tableLayout="auto" scroll={{x:'max-content'}} rowKey="id" loading={loading} dataSource={rows} columns={columns} size="small"
      pagination={{current:page,pageSize:100,total,showSizeChanger:false,onChange:setPage}} locale={{emptyText:loadError?'读取失败，请刷新重试':'当前范围暂无低于 T+1 基准的回退记录'}}/></Card>
    <Card className="regression-table" title="覆盖率下降告警（最近 100 条）"><FitTable rowKey={row=>row.eventKey||row.id} loading={coverageLoading} dataSource={coverageRows}
      columns={coverageColumns} size="small" scroll={{x:1200}} pagination={false} locale={{emptyText:'暂无覆盖率告警；每次 GAM REST 同步成功后自动检测'}}/></Card>
    {!channelMode&&<Modal title="飞书告警设置" open={modal} onCancel={() => setModal(false)} onOk={() => form.submit()} confirmLoading={saving} okText="保存条件" destroyOnHidden>
      <Alert showIcon type="info" style={{marginBottom:16}} message="回退需同时满足基准金额和降幅。覆盖率按 2、6、12、24 小时及 3、7 天分别对比上一等长周期，当前低于 70% 才提醒。当前请求量达到门槛且匹配率低于 70% 时立即提醒。"/>
      <Form form={form} layout="vertical" onFinish={saveSettings}>
        <Form.Item name="feishuEnabled" label="收入回退飞书通知" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item>
        <Form.Item name="coverageFeishuEnabled" label="覆盖率下降飞书通知" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item>
        <Space wrap align="start" style={{display:'flex'}}><Form.Item name="minRevenue" label="T+1 基准大于（美元）" rules={[{required:true}]}><InputNumber min={0} precision={2} style={{width:180}} prefix="$"/></Form.Item>
          <Form.Item name="minDropPercent" label="回退幅度不低于（%）" rules={[{required:true}]}><InputNumber min={0.01} max={100} precision={2} style={{width:180}} suffix="%"/></Form.Item></Space>
        <Space wrap align="start" style={{display:'flex'}}><Form.Item name="minCoverageDropPoints" label="覆盖率下降至少（百分点）" rules={[{required:true}]}><InputNumber min={0.01} max={100} precision={2} style={{width:180}}/></Form.Item>
          <Form.Item name="minCoverageRequests" label="低匹配率告警最低请求数" rules={[{required:true}]}><InputNumber min={1} precision={0} style={{width:180}}/></Form.Item></Space>
        <Form.Item name="webhook" label={'飞书机器人 Webhook' + (settings?.webhookConfigured ? '（已配置；留空保持原值）' : '')}><Input.Password placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..." autoComplete="off"/></Form.Item>
        <Form.Item name="signingSecret" label="签名密钥（可选，留空保持原值）"><Input.Password autoComplete="off"/></Form.Item>
        <Form.Item name="clearSigningSecret" label="清除现有签名密钥" valuePropName="checked"><Switch/></Form.Item>
        <Form.Item name="clearWebhook" label="移除现有 Webhook" valuePropName="checked"><Switch/></Form.Item>
      </Form>
    </Modal>}
  </Space>;
}
