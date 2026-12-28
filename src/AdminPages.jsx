import { AccountLabel } from './AccountLabel.jsx';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert, Button, Card, Checkbox, Col, Collapse, DatePicker, Descriptions, Drawer, Dropdown, Empty, Form,
  Input, InputNumber, Modal, Popconfirm, Row, Select, Space, Spin, Statistic, Switch,
  Tabs, Tag, Tooltip, Typography, message
} from 'antd';
import {
  ApiOutlined, BarChartOutlined, CopyOutlined, DashboardOutlined, DollarOutlined, EllipsisOutlined, FileProtectOutlined, KeyOutlined,
  LinkOutlined, LogoutOutlined, PlusOutlined, ReloadOutlined, SafetyOutlined, SyncOutlined, TeamOutlined,
  UploadOutlined, UserSwitchOutlined
} from '@ant-design/icons';
import dayjs from 'dayjs';
import ChannelMail from './ChannelMail.jsx';
import { reportedDomainNames, siteReadIssue } from './link-catalog.mjs';
import GamAdUnitCreator from './GamAdUnitCreator.jsx';
import NumericSortableTable from './NumericSortableTable.jsx';
import { adminPermissionOptions, canVisit } from './navigation.js';
import { reportPresetRange } from './reportDatePresets.js';
import { assignmentSiteStatus, hostname } from './link-catalog.mjs';
import { previewPagePath } from './channelPreview.js';
import { channelCatalogRows, groupCatalogRows } from './channel-domain-catalog.mjs';
import { readCached } from './readCache.js';
import { sessionJson as api } from './sessionFetch.js';
import SignaturePad from './SignaturePad.jsx';
import ChannelApiDocs from './ChannelApiDocs.jsx';
import './channel-registration.css';

const { Title, Text } = Typography;
const Table = NumericSortableTable;
import { money, number } from './formatAmounts.js';
const applicationTimeFormatter = new Intl.DateTimeFormat('sv-SE', {
  timeZone:'Asia/Shanghai', year:'numeric', month:'2-digit', day:'2-digit',
  hour:'2-digit', minute:'2-digit', second:'2-digit', hourCycle:'h23'
});

function formatApplicationTime(value) {
  if (!value) return '—';
  const iso = value.replace(' ', 'T');
  // SQLite CURRENT_TIMESTAMP stores UTC without a zone suffix.
  const date = new Date(/(?:Z|[+-]\d{2}:?\d{2})$/i.test(iso) ? iso : iso + 'Z');
  return Number.isNaN(date.valueOf()) ? '—' : applicationTimeFormatter.format(date);
}


function SettlementConfig() {
  const [accounts,setAccounts]=useState([]),[units,setUnits]=useState([]),[rules,setRules]=useState([]),[channels,setChannels]=useState([]);
  const [loading,setLoading]=useState(true),[loadError,setLoadError]=useState('');
  const [accountForm]=Form.useForm(),[unitForm]=Form.useForm(),[ruleForm]=Form.useForm();
  const load=async()=>{setLoading(true);setLoadError('');const results=await Promise.allSettled([api('/api/admin/upstream-accounts'),api('/api/admin/ad-unit-domains'),api('/api/admin/share-rules'),api('/api/admin/channels')]);const [a,u,r,c]=results; if(a.status==='fulfilled')setAccounts(a.value.items||[]); if(u.status==='fulfilled')setUnits(u.value.items||[]); if(r.status==='fulfilled')setRules(r.value.items||[]); if(c.status==='fulfilled')setChannels(c.value.items||[]); const failed=results.filter(x=>x.status==='rejected'); if(failed.length){const detail=failed.map(x=>x.reason?.message||'请求失败').join('、');setLoadError(`部分配置加载失败：${detail}`);message.error(detail)} setLoading(false)};
  useEffect(()=>{load()},[]);
  const submit=async(path,values,form)=>{try{const payload={...values,effectiveFrom:values.effectiveFrom?.format('YYYY-MM-DD')};await api(path,{method:'POST',body:JSON.stringify(payload)});message.success('已保存并读回');form.resetFields();load()}catch(e){message.error(e.message)}};
  return <Space direction="vertical" size={16} className="page-stack"><div className="page-heading"><div><Title level={2}>结算配置</Title><Text type="secondary">上游账户、广告单元域名和渠道下游比例分开配置，最具体规则优先</Text></div><Button icon={<ReloadOutlined/>} loading={loading} onClick={load}>刷新</Button></div>{loadError&&<Alert type="warning" showIcon message={loadError} action={<Button size="small" onClick={load}>重试</Button>}/>}<Row gutter={[16,16]}><Col xs={24} xl={8}><Card loading={loading} title="上游账户分成"><Form form={accountForm} layout="vertical" onFinish={v=>submit('/api/admin/upstream-accounts',v,accountForm)}><Form.Item name="accountKey" label="上游账户标识" rules={[{required:true}]}><Input placeholder="Ad Manager account"/></Form.Item><Form.Item name="name" label="账户名称" rules={[{required:true}]}><Input/></Form.Item><Form.Item name="sharePercent" label="上游分成比例（%）" rules={[{required:true}]}><InputNumber min={0} max={100} style={{width:'100%'}}/></Form.Item><Button type="primary" htmlType="submit">保存上游账户</Button></Form><Table size="small" pagination={{pageSize:5}} rowKey="id" dataSource={accounts} numericKeys={['sharePercent']} columns={[{title:'账户',dataIndex:'accountKey'},{title:'比例',dataIndex:'sharePercent',render:v=>`${v}%`}]} /></Card></Col><Col xs={24} xl={8}><Card loading={loading} title="广告单元绑定域名"><Form form={unitForm} layout="vertical" onFinish={v=>submit('/api/admin/ad-unit-domains',v,unitForm)}><Form.Item name="adUnit" label="广告单元" rules={[{required:true}]}><Input placeholder="Ad unit name or ID"/></Form.Item><Form.Item name="domain" label="域名" rules={[{required:true}]}><Input placeholder="https://example.com"/></Form.Item><Button type="primary" htmlType="submit">保存域名绑定</Button></Form><Table size="small" pagination={{pageSize:5}} rowKey="id" dataSource={units} columns={[{title:'广告单元',dataIndex:'adUnit'},{title:'域名',dataIndex:'domain'}]} /></Card></Col><Col xs={24} xl={8}><Card loading={loading} title="渠道下游比例"><Form form={ruleForm} layout="vertical" onFinish={v=>submit('/api/admin/share-rules',v,ruleForm)}><Form.Item name="channelId" label="渠道" rules={[{required:true}]}><Select options={channels.map(c=>({value:c.id,label:c.name}))}/></Form.Item><Form.Item name="scopeType" label="规则维度" initialValue="ad_unit"><Select options={[{value:'ad_unit',label:'广告单元'},{value:'account',label:'上游账户'}]}/></Form.Item><Form.Item name="scopeValue" label="匹配值" rules={[{required:true}]}><Input placeholder="广告单元或账户标识"/></Form.Item><Form.Item name="sharePercent" label="下游结算比例（%）" rules={[{required:true}]}><InputNumber min={0} max={100} style={{width:'100%'}}/></Form.Item><Form.Item name="effectiveFrom" label="生效日期" rules={[{required:true}]} initialValue={dayjs()}><DatePicker format="YYYY-MM-DD" style={{width:'100%'}}/></Form.Item><Button type="primary" htmlType="submit">保存下游规则</Button></Form><Table size="small" pagination={{pageSize:5}} rowKey="id" dataSource={rules} numericKeys={['sharePercent']} columns={[{title:'维度',dataIndex:'scopeType'},{title:'匹配值',dataIndex:'scopeValue'},{title:'比例',dataIndex:'sharePercent',render:v=>`${v}%`}]} /></Card></Col></Row></Space>;
}

function AdUnitBuilder() {
  const [file,setFile] = useState(null), [payload,setPayload] = useState(null), [preview,setPreview] = useState(null), [items,setItems] = useState([]), [accounts,setAccounts] = useState([]);
  const [busy,setBusy] = useState(''), [subdomains,setSubdomains] = useState([]), [types,setTypes] = useState([]), [sizes,setSizes] = useState([]);
  const [gamAccountId,setGamAccountId] = useState(null);
  const load = async () => {
    const result = await api('/api/admin/ad-units');
    setItems(result.items || []);
  };
  useEffect(() => {
    const controller = new AbortController();
    const {signal} = controller;
    api('/api/admin/gam-accounts',{signal})
      .then(result => { if (!signal.aborted) setAccounts(result.items || []); })
      .catch(error => { if (!signal.aborted) message.error(error.message); });
    return () => controller.abort();
  }, []);
  const choose = async e => { const picked=e.target.files?.[0]; if(!picked)return; try { setPayload(JSON.parse(await picked.text())); setFile(picked); setPreview(null); } catch { message.error('JSON 文件无法解析'); } };
  const runPreview = async () => {
    if(!payload)return message.warning('请先上传 JSON'); setBusy('preview');
    try { setPreview(await api('/api/admin/ad-units/preview',{method:'POST',body:JSON.stringify({payload,rules:{subdomains,inventoryTypes:types,sizes}})})); }
    catch(e) { message.error(e.message); } finally { setBusy(''); }
  };
  const create = async () => {
    if(!preview?.items?.length)return; setBusy('create');
    try { const result=await api('/api/admin/ad-units/create',{method:'POST',body:JSON.stringify({items:preview.items})}); message.success('已保存 '+result.created+' 个创建任务'); setPreview(null); await load(); }
    catch(e) { message.error(e.message); } finally { setBusy(''); }
  };
  const publish = async item => {
    if(!gamAccountId)return message.warning('请选择 REST 账户');
    setBusy('publish:'+item.id);
    try { const result=await api('/api/admin/ad-units/'+item.id+'/publish',{method:'POST',body:JSON.stringify({gamAccountId})}); message.success('已通过 REST 创建顶级广告单元：'+result.name); await load(); }
    catch(e) { message.error(e.message); await load(); } finally { setBusy(''); }
  };
  const download = () => {
    const rows=(preview?.items||items).map(x=>[x.code,x.name,x.size,x.description,x.adsenseEnabled?'是':'否',x.placement,x.targetWindow,x.label,x.status||'planned',x.providerId||'']);
    const csv='\ufeff'+[['代码','名称','大小','说明','AdSense','刊登位置','目标窗口','标签','状态','REST 资源名'],...rows].map(row=>row.map(v=>'"'+String(v??'').replaceAll('"','""')+'"').join(',')).join('\n');
    const url=URL.createObjectURL(new Blob([csv],{type:'text/csv;charset=utf-8'})); const a=document.createElement('a'); a.href=url; a.download='ad-units.csv'; a.click(); URL.revokeObjectURL(url);
  };
  const options=(values,setter)=><Select mode="tags" allowClear value={values} onChange={setter} style={{width:'100%'}} tokenSeparators={[',','，']} placeholder="可输入多个值"/>;
  return <Space direction="vertical" size={16} className="page-stack">
    <GamAdUnitCreator accounts={accounts}/>
    <Collapse onChange={keys => { if (keys.includes('legacy')) load().catch(e=>message.error(e.message)); }}
      items={[{key:'legacy',label:'旧版 JSON 导入与创建任务',children:<Space direction="vertical" size={16} style={{width:'100%'}}>
    <Alert type="info" showIcon message="JSON 导入兼容模式" description="已有 JSON 任务仍可在下方发布。新建广告单元推荐使用上方的 GAM Sites 域名和尺寸模板批量同步。"/>
    <Card title="JSON 任务生成规则"><Row gutter={[16,16]}><Col xs={24} md={8}><Text strong>子域名</Text>{options(subdomains,setSubdomains)}</Col><Col xs={24} md={8}><Text strong>广告位类型</Text>{options(types,setTypes)}</Col><Col xs={24} md={8}><Text strong>尺寸</Text>{options(sizes,setSizes)}</Col></Row>
      <Space wrap style={{marginTop:16}}><label className="file-button"><UploadOutlined/> {file?.name||'上传广告单元表 JSON'}<input type="file" accept="application/json,.json" onChange={choose}/></label><Button type="primary" loading={busy==='preview'} disabled={!payload} onClick={runPreview}>预览广告单元</Button></Space>
    </Card>
    {preview&&<Card title={'预览结果：'+preview.total+' 个'} extra={<Space><Button onClick={download}>下载</Button><Button type="primary" loading={busy==='create'} onClick={create}>保存创建任务</Button></Space>}>
      <Alert type={preview.duplicates?.length?'warning':'success'} showIcon message={preview.duplicates?.length?'发现 '+preview.duplicates.length+' 个重复项，将跳过':'未发现重复项'}/>
      <Table rowKey="code" dataSource={preview.items} pagination={{pageSize:20}} scroll={{x:1100}} columns={[
        {title:'名称',dataIndex:'name'},{title:'编码',dataIndex:'code'},{title:'尺寸',dataIndex:'size'},{title:'说明',dataIndex:'description'},
        {title:'AdSense',dataIndex:'adsenseEnabled',render:v=>v?'是':'否'},{title:'刊登位置',dataIndex:'placement'},{title:'目标窗口',dataIndex:'targetWindow'}
      ]}/>
    </Card>}
    <Card title="JSON 任务 REST 发布设置"><Space wrap>
      <Select style={{minWidth:230}} placeholder="选择 REST 账户" value={gamAccountId} onChange={setGamAccountId} options={accounts.filter(x=>x.status==='active').map(x=>({value:x.id,label:x.name+'（'+x.networkCode+'）'}))}/>
      <Text type="secondary">发布时自动使用该账号的网络根单元，创建顶级广告单元。</Text>
    </Space></Card>
    <Card title="原有 JSON 创建任务" extra={<Button onClick={download} disabled={!items.length}>导出 CSV</Button>}><Table rowKey="id" dataSource={items} scroll={{x:1300}} columns={[
      {title:'编码',dataIndex:'code'},{title:'名称',dataIndex:'name'},{title:'尺寸',dataIndex:'size'},
      {title:'状态',dataIndex:'status',render:v=><Tag color={v==='created'?'green':v==='failed'?'red':'orange'}>{v==='created'?'已创建':v==='failed'?'失败':'待发布'}</Tag>},
      {title:'REST 资源名',dataIndex:'providerId',ellipsis:true},{title:'错误',dataIndex:'publishError',ellipsis:true},
      {title:'操作',render:(_,r)=>r.status==='created'?null:<Popconfirm title={'确认将 '+r.code+' 发布到所选 REST 账户？'} onConfirm={()=>publish(r)}><Button size="small" type="primary" loading={busy==='publish:'+r.id}>发布</Button></Popconfirm>}
    ]}/></Card>
    </Space>}]} />
  </Space>;
}

const channelDomainCache = new Map();
const channelRowsCache = new Map();

async function allChannelGamSites(accountId, signal, onFirstPage, force) {
  const items = [], seen = new Set();
  let pageToken = '';
  do {
    if (seen.has(pageToken)) throw new Error('GAM 网站分页重复');
    seen.add(pageToken);
    const query = '?' + new URLSearchParams({ ...(pageToken ? {pageToken} : {}), ...(force ? {refresh:'1'} : {}) });
    const result = await api('/api/admin/gam-accounts/' + accountId + '/sites' + query, { signal, cache:'no-store' });
    items.push(...(result.items || []));
    if (seen.size === 1 && result.nextPageToken) onFirstPage?.([...items]);
    pageToken = result.nextPageToken || '';
  } while (pageToken);
  return items;
}

function ChannelDomainModal({ channel, domains, ownerNames, issues, busy, onClose }) {
  const rows = domains.get(channel?.id) || [];
  return <Modal title={channel?.name} open={Boolean(channel)} width={820}
    onCancel={onClose} footer={<Button onClick={onClose}>关闭</Button>}>
    <Space direction="vertical" style={{width:'100%'}}>
      {busy && <Text type="secondary">正在后台更新。</Text>}
      {issues.length>0&&<Alert type="warning" showIcon message={issues.join('；')}/>}
      <Table size="small" rowKey="key" dataSource={rows} pagination={{pageSize:10}} scroll={{x:680}} columns={[
        {title:'域名',dataIndex:'domain',width:230},
        {title:'GAM 账号',dataIndex:'accountName',width:130},
        {title:'Network',dataIndex:'networkCode',width:100},
        {title:'GAM 来源',dataIndex:'source',width:110},
        {title:'渠道归属',width:125,render:(_,row)=>ownerNames.get(row.assignedOwner)||'待分配'}
      ]}/>
    </Space>
  </Modal>;
}

function PartyASignatureSettings({ user, onSaved }) {
  const [open,setOpen]=useState(false),[template,setTemplate]=useState(null),[loading,setLoading]=useState(false),[saving,setSaving]=useState(false);
  const readTemplate=async()=>{
    setLoading(true);
    try { const result=await api('/api/admin/contract-signature'); setTemplate(result.item||null); onSaved?.(result.item||null); }
    catch(error){ message.error('甲方签名模板读取失败：'+error.message); }
    finally { setLoading(false); }
  };
  const saveFile=async event=>{
    const file=event.target.files?.[0]; event.target.value='';
    if(!file)return;
    if(file.type!=='image/png')return message.warning('请上传从签署协议中提取的 PNG 签名图片');
    const signatureData=await new Promise(resolve=>{
      const reader=new FileReader(); reader.onload=()=>resolve(String(reader.result||'')); reader.onerror=()=>resolve(''); reader.readAsDataURL(file);
    });
    if(!signatureData)return message.error('签名文件读取失败');
    setSaving(true);
    try{
      const result=await api('/api/admin/contract-signature',{method:'PUT',body:JSON.stringify({signerName:'Haijun Lyu',signerTitle:'Director',signatureData})});
      setTemplate(result.item);onSaved?.(result.item);message.success('Haijun Lyu 甲方签名模板已保存');
    }catch(error){message.error('甲方签名模板保存失败：'+error.message)}
    finally{setSaving(false)}
  };
  return <>
    <Button onClick={()=>{setOpen(true);void readTemplate()}}>甲方签名模板</Button>
    <Modal title="JUNGLELABS LTD 甲方签名" open={open} onCancel={()=>setOpen(false)} footer={<Button onClick={()=>setOpen(false)}>关闭</Button>} width={600}>
      <Spin spinning={loading||saving}>
        <Space direction="vertical" style={{width:'100%'}} size={12}>
          <Alert type="info" showIcon message="固定签署人：Haijun Lyu · Director" description="此模板用于 JUNGLELABS LTD 当前版合同。上传后只保存在运营后台数据库，不进入源码仓库。" />
          {template?.signatureData&&<div className="party-signature-template"><img src={template.signatureData} alt="Haijun Lyu 甲方签名"/><Text type="secondary">SHA-256：{template.signatureHash}</Text></div>}
          {user?.isSuperAdmin&&<label className="party-signature-upload"><UploadOutlined/> {template?'替换签名 PNG':'上传 PDF 中提取的签名 PNG'}<input type="file" accept="image/png" onChange={saveFile}/></label>}
          {!user?.isSuperAdmin&&<Text type="secondary">仅最高管理员可以首次配置或替换固定签名。</Text>}
        </Space>
      </Spin>
    </Modal>
  </>;
}

function ChannelRegistrationReview({ registration, accounts, user, onClose, onDone }) {
  const [detail,setDetail]=useState(null),[loading,setLoading]=useState(false),[saving,setSaving]=useState(false);
  const [mapping,setMapping]=useState({}),[channelName,setChannelName]=useState(''),[sharePercent,setSharePercent]=useState(null);
  const [effectiveFrom,setEffectiveFrom]=useState(dayjs()),[reviewNote,setReviewNote]=useState('');
  const [reviewerTitle,setReviewerTitle]=useState(''),[signatureData,setSignatureData]=useState('');
  const [reviewerAccepted,setReviewerAccepted]=useState(false),[signatureTemplate,setSignatureTemplate]=useState(null);
  useEffect(()=>{
    let active=true;
    setDetail(null);setSignatureData('');setReviewNote('');setReviewerTitle('');setReviewerAccepted(false);setSignatureTemplate(null);
    if(!registration)return undefined;
    setChannelName(registration.companyName||registration.contactName||'');
    setSharePercent(null);setEffectiveFrom(dayjs());
    setLoading(true);
    Promise.all([
      api('/api/admin/channel-registrations/'+registration.id),
      api('/api/admin/contract-signature').catch(()=>({item:null}))
    ]).then(([result,templateResult])=>{
      if(!active)return;
      const item=result.item;setDetail(item);
      const template=templateResult.item||null;setSignatureTemplate(template);
      if(item.contractVersion==='junglelabs-electronic-v2'&&template){setSignatureData(template.signatureData);setReviewerTitle(template.signerTitle)}
      const next={};for(const row of item.domains||[])next[row.domain]=row.gamAccountId;
      setMapping(next);
    }).catch(error=>message.error('注册申请加载失败：'+error.message)).finally(()=>{if(active)setLoading(false)});
    return()=>{active=false};
  },[registration?.id]);
  const approve=async()=>{
    const domains=(detail?.domains||[]).filter(row=>mapping[row.domain]).map(row=>({domain:row.domain,gamAccountId:Number(mapping[row.domain])}));
    if(domains.length!==(detail?.domains||[]).length)return message.warning('请为每个已有申请域名匹配一个 GAM 账号');
    if(sharePercent===null||sharePercent===undefined)return message.warning('请明确填写渠道结算比例');
    const fixedSignature=detail?.contractVersion==='junglelabs-electronic-v2';
    if(fixedSignature&&!signatureTemplate)return message.warning('请先由最高管理员设置 Haijun Lyu 的甲方签名模板');
    if(!signatureData||!reviewerTitle.trim()||!reviewerAccepted)return message.warning('请完成甲方签署确认');
    setSaving(true);
    try{
      await api('/api/admin/channel-registrations/'+registration.id+'/approve',{method:'POST',body:JSON.stringify({
        channelName,sharePercent,effectiveFrom:effectiveFrom.format('YYYY-MM-DD'),domains,reviewNote,
        reviewerSignatureName:user?.name||'',reviewerSignatureTitle:reviewerTitle,reviewerSignatureData:signatureData,reviewerAccepted,contractVersion:detail?.contractVersion
      })});
      message.success('平台签署完成，渠道账号已开通；网站可随后在运营后台关联');
      onDone();
    }catch(error){message.error('审核失败：'+error.message)}
    finally{setSaving(false)}
  };
  const reject=()=>Modal.confirm({title:'拒绝该渠道申请',content:<Input.TextArea id="registration-reject-note" rows={3} placeholder="填写拒绝原因"/>,okText:'确认拒绝',okButtonProps:{danger:true},
    onOk:async()=>{const note=document.getElementById('registration-reject-note')?.value||'';await api('/api/admin/channel-registrations/'+registration.id+'/reject',{method:'POST',body:JSON.stringify({reviewNote:note})});message.success('申请已拒绝');onDone()}});
  return <Modal open={Boolean(registration)} width={960} title={registration?'注册申请 · '+registration.companyName:''} onCancel={onClose}
    footer={registration?.status==='signed'?<Space><Button onClick={onClose}>取消</Button><Button danger onClick={reject}>拒绝</Button><Button type="primary" loading={saving} onClick={approve}>复核并双方签署</Button></Space>:<Space>{registration?.status==='approved' && detail?.counterSignatureData && <Button type="primary" href={'/api/admin/channel-registrations/'+registration.id+'/pdf'} download>下载双方签署 PDF</Button>}<Button onClick={onClose}>关闭</Button></Space>}>
    <Spin spinning={loading||saving}>{registration&&detail&&<Space direction="vertical" style={{width:'100%'}} size={14}>
      <Alert type="info" showIcon message="渠道方已签署合同；平台复核主体资料、明确分成并签署后开通账号。网站和 GAM 账号可在运营后台另行关联。" />
      <Descriptions size="small" bordered column={{xs:1,sm:2}} items={[
        {key:'contact',label:'联系人',children:detail.contactName},{key:'email',label:'邮箱',children:detail.email},
        {key:'company',label:'公司',children:detail.companyName},{key:'number',label:'注册编号',children:detail.registrationNumber},
        {key:'country',label:'注册国家',children:detail.country},{key:'address',label:'注册地址',children:detail.registeredAddress},
        {key:'phone',label:'电话',children:detail.phone},{key:'signed',label:'渠道方签署时间',children:detail.signedAt}
      ]}/>
      {registration.status==='approved' && (detail.emailDeliveries||[]).length>0 && <Alert type="info" showIcon
        message="双方签署 PDF 邮件状态"
        description={<Space direction="vertical" size={2}>{detail.emailDeliveries.map(item=><span key={item.purpose}>
          {item.purpose==='party_a'?'甲方':'渠道方'}：{item.recipient} · {item.status==='sent'?'已提交发送':item.status==='failed'?(item.attempts>=8?'邮件发送失败，可下载 PDF':'发送失败，系统会重试'):'等待发送'}
        </span>)}</Space>}/>}
      {(detail.domains||[]).map(row=><Card size="small" key={row.domain} title={row.domain} extra={<Tag color={row.currentChannelId?'orange':'blue'}>{row.currentChannelName||'未分配'}</Tag>}>
        <Text strong>提交的 adx.txt</Text><pre className="channel-txt-preview">{row.adxTxt||'未提交'}</pre>
        <label className="registration-admin-field">对应 GAM 账号<Select allowClear showSearch optionFilterProp="label" value={mapping[row.domain]} onChange={value=>setMapping(current=>({...current,[row.domain]:value}))} options={accounts.filter(account=>account.status==='active'&&Number(account.enabled)).map(account=>({value:Number(account.id),label:account.name+' · '+account.networkCode}))}/></label>
      </Card>)}
      {!(detail.domains||[]).length&&<Alert type="warning" showIcon message="渠道方未提交网站；审核通过后请在运营后台为渠道关联真实 GAM 账号和域名。"/>}
      <Row gutter={12}><Col xs={24} md={8}><label className="registration-admin-field">渠道名称<Input value={channelName} onChange={event=>setChannelName(event.target.value)}/></label></Col>
        <Col xs={24} md={8}><label className="registration-admin-field">渠道分成比例（%）<InputNumber min={0} max={100} precision={2} value={sharePercent} onChange={value=>setSharePercent(value)} style={{width:'100%'}}/></label></Col>
        <Col xs={24} md={8}><label className="registration-admin-field">数据归属生效日<DatePicker value={effectiveFrom} onChange={setEffectiveFrom} style={{width:'100%'}}/></label></Col></Row>
      <label className="registration-admin-field">审核备注<Input.TextArea rows={2} value={reviewNote} onChange={event=>setReviewNote(event.target.value)}/></label>
      <Card size="small" title={<Space><FileProtectOutlined/>渠道方已签署合同全文</Space>}>
        <div className="contract-signatures">
          <div><Text strong>渠道方签名：{detail.signerName}（{detail.signerTitle}）</Text><img src={detail.signatureData} alt="渠道方手写签名"/></div>
          <Text type="secondary">签署时间：{detail.signedAt} · 内容 SHA-256：{detail.contractHash}</Text>
        </div>
        <pre className="contract-preview admin-contract-preview">{detail.contractText}</pre>
      </Card>
      {registration.status==='signed'&&<Card size="small" title="甲方复核签署">
        <label className="registration-admin-field">审核操作人<Input value={user?.name||''} disabled/></label>
        {detail.contractVersion==='junglelabs-electronic-v2' ? <>
          {signatureTemplate ? <div className="party-signature-preview"><div><Text strong>甲方固定签署人：{signatureTemplate.signerName} · {signatureTemplate.signerTitle}</Text><img src={signatureTemplate.signatureData} alt="Haijun Lyu 甲方签名"/></div></div> :
            <Alert type="warning" showIcon message="未配置 Haijun Lyu 甲方签名模板" description={user?.isSuperAdmin?<PartyASignatureSettings user={user} onSaved={template=>{setSignatureTemplate(template);setSignatureData(template?.signatureData||'');setReviewerTitle(template?.signerTitle||'')}}/>:'请联系最高管理员设置甲方签名模板。'}/>}
          <Checkbox checked={reviewerAccepted} onChange={event=>setReviewerAccepted(event.target.checked)}>我已核对本次合同主体和内容，并确认获授权使用 Haijun Lyu 的甲方签名。</Checkbox>
        </> : <>
          <label className="registration-admin-field">甲方签署职务<Input value={reviewerTitle} onChange={event=>setReviewerTitle(event.target.value)}/></label>
          <SignaturePad title="甲方授权代表手写签名" onChange={setSignatureData}/>
          <Checkbox checked={reviewerAccepted} onChange={event=>setReviewerAccepted(event.target.checked)}>本人确认有权代表协议所列甲方签署此协议。</Checkbox>
        </>}
        <Alert style={{marginTop:12}} type="warning" showIcon message="平台签署后渠道账户才能查看业务数据；若尚未关联网站，报表仍为空。"/>
      </Card>}
    </Space>}</Spin>
  </Modal>;
}

function Channels({ user }) {
  const accountIdsFor=row=>{try{const ids=typeof row?.gamAccountIds==='string'?JSON.parse(row.gamAccountIds):row?.gamAccountIds;return Array.isArray(ids)?ids.map(Number):[]}catch{return []}};
  const cacheKey = user?.id || user?.email;
  const initialDomainCache = cacheKey ? channelDomainCache.get(cacheKey) : null;
  const [items,setItems]=useState(()=>channelRowsCache.get(cacheKey) || []); const [open,setOpen]=useState(false); const [editing,setEditing]=useState(null); const [form]=Form.useForm();
  const [gamAccounts,setGamAccounts]=useState(()=>initialDomainCache?.accounts || []);
  const [domainsByChannel,setDomainsByChannel]=useState(()=>initialDomainCache?.domains || new Map());
  const [domainIssues,setDomainIssues]=useState([]),[domainBusy,setDomainBusy]=useState(true);
  const [linkOptions,setLinkOptions]=useState(()=>initialDomainCache?.options || []);
  const pendingLinks=useMemo(()=>linkOptions.filter(row=>!row.assignedOwner),[linkOptions]);
  const [pendingChannel,setPendingChannel]=useState(null);
  const [pendingBusy,setPendingBusy]=useState(null);
  const directory = useMemo(()=>groupCatalogRows(linkOptions,true),[linkOptions]);
  const [assignTo,setAssignTo]=useState(null);
  const [selectedLinks,setSelectedLinks]=useState([]);
  const [linkTxt,setLinkTxt]=useState({});
  const [batchEnabled,setBatchEnabled]=useState(false);
  const [batchText,setBatchText]=useState('');
  const [batchResult,setBatchResult]=useState(null);
  const [assignBusy,setAssignBusy]=useState(false);
  const [mailChannel,setMailChannel]=useState(null);
  const [domainModalChannel,setDomainModalChannel]=useState(null);
  const [registrations,setRegistrations]=useState([]);
  const [registrationLoading,setRegistrationLoading]=useState(false);
  const [reviewingRegistration,setReviewingRegistration]=useState(null);
  const domainRequest=useRef(null);
  const lastDomainAttempt=useRef(0);
  const registrationRequest=useRef(0);
  const load=()=>api('/api/admin/channels').then(result=>{
    const rows=result.items || [];
    setItems(rows);
    setDomainModalChannel(current=>current&&rows.some(row=>row.id===current.id)?current:null);
    if(cacheKey)channelRowsCache.set(cacheKey,rows);
  }).catch(e=>message.error(e.message));
  const loadRegistrations=async()=>{
    const request=++registrationRequest.current;
    setRegistrationLoading(true);
    try{
      const result=await api('/api/admin/channel-registrations');
      if(request===registrationRequest.current)setRegistrations(result.items||[]);
    }catch(error){
      if(request===registrationRequest.current)message.error('渠道注册申请读取失败：'+error.message);
    }finally{
      if(request===registrationRequest.current)setRegistrationLoading(false);
    }
  };
  const loadDomains=async(force=false)=>{
    domainRequest.current?.abort();
    const controller=new AbortController(); domainRequest.current=controller;
    lastDomainAttempt.current=Date.now();
    setDomainBusy(true); setDomainIssues([]);
    try {
      const [gam,links]=await Promise.all([
        api('/api/admin/gam-accounts',{signal:controller.signal,cache:'no-store'}).then(result=>{
          if(!controller.signal.aborted)setGamAccounts(result.items || []);
          return result;
        }),
        api('/api/admin/link-metadata',{signal:controller.signal,cache:'no-store'})
      ]);
      const accounts=gam.items || [], metadata=links.items || [], assignments=links.assignments || [], domainAssignments=links.domainAssignments || [];
      const previous=(cacheKey && channelDomainCache.get(cacheKey)) || readCached(user,'/ui/link-catalog-v2')?.data?.snapshot;
      const previousAccounts=new Map((previous?.accounts || []).map(account=>[account.id,account]));
      const sites={},reported={},issues=[];
      for(const account of accounts){
        if(previousAccounts.get(account.id)?.networkCode!==account.networkCode)continue;
        if(Array.isArray(previous?.sites?.[account.id]))sites[account.id]=previous.sites[account.id];
        if(Array.isArray(previous?.reported?.[account.id]))reported[account.id]=previous.reported[account.id];
      }
      let next=0;
      const publish=()=>{
        if(controller.signal.aborted)return;
        const catalog=channelCatalogRows(accounts,sites,reported,metadata,assignments,domainAssignments);
        const domains=groupCatalogRows(catalog);
        const options=catalog.filter(row=>row.isSubdomain).map(row=>({
            ...row,owner:row.assignedOwner,
            label:row.domain+' · '+row.accountName+' ('+row.networkCode+')',value:row.key
          }));
        setLinkOptions(options);
        setDomainsByChannel(domains); setDomainIssues([...issues]);
        if(cacheKey)channelDomainCache.set(cacheKey,{accounts,sites:{...sites},reported:{...reported},options,domains});
      };
      publish();
      let frame;
      const schedule=()=>{
        if (frame || controller.signal.aborted) return;
        frame=requestAnimationFrame(()=>{frame=null;publish();});
      };
      const activeAccounts=accounts.filter(account=>account.status==='active' && account.operationStatus!=='unavailable');
      const worker=async()=>{
        while(next<activeAccounts.length && !controller.signal.aborted){
          const account=activeAccounts[next++];
          await Promise.all([
            allChannelGamSites(account.id,controller.signal,firstPage=>{
              if(!controller.signal.aborted && !sites[account.id]){sites[account.id]=firstPage;schedule();}
            },force).then(allSites=>{if(!controller.signal.aborted){sites[account.id]=allSites;schedule();}})
              .catch(error=>{if(!controller.signal.aborted){delete sites[account.id];issues.push(siteReadIssue(account,error));schedule();}}),
            api('/api/admin/gam-accounts/'+account.id+'/site-domains'+(force?'?refresh=1':''),{signal:controller.signal,cache:'no-store'})
              .then(result=>{if(!controller.signal.aborted){reported[account.id]=reportedDomainNames(result);schedule();}})
              .catch(error=>{if(!controller.signal.aborted){delete reported[account.id];issues.push(account.networkCode+'：REST 报表子域名读取失败（'+error.message+'）');schedule();}})
          ]);
        }
      };
      await Promise.all(Array.from({length:Math.min(4,activeAccounts.length)},worker));
      if(frame) cancelAnimationFrame(frame);
      publish();
      if(!controller.signal.aborted){
        const updated=await api('/api/admin/link-metadata',{signal:controller.signal,cache:'no-store'});
        if(!controller.signal.aborted){metadata.splice(0,metadata.length,...updated.items);publish();}
      }
    }catch(error){if(!controller.signal.aborted)setDomainIssues([error.message]);}
    finally{if(!controller.signal.aborted){setDomainBusy(false);domainRequest.current=null;}}
  };
  useEffect(()=>{
    void load(); void loadRegistrations(); void loadDomains();
    const refresh=()=>{
      if(!document.hidden && !domainRequest.current && Date.now()-lastDomainAttempt.current>=300000)void loadDomains();
    };
    const timer=window.setInterval(refresh,30000);
    document.addEventListener('visibilitychange',refresh);
    return ()=>{window.clearInterval(timer);document.removeEventListener('visibilitychange',refresh);registrationRequest.current++;domainRequest.current?.abort();};
  },[]);
  const save=async values=>{try{const payload={...values,effectiveFrom:values.effectiveFrom?.format('YYYY-MM-DD')};await api(editing?`/api/admin/channels/${editing.id}`:'/api/admin/channels',{method:editing?'PUT':'POST',body:JSON.stringify(payload)});message.success('渠道和账号归属已更新');setOpen(false);await load();void loadDomains()}catch(e){message.error(e.message)}};
  const show=item=>{const effectiveFrom=dayjs(applicationTimeFormatter.format(new Date()).slice(0,10));setEditing(item||null);form.resetFields();form.setFieldsValue(item?{...item,gamAccountIds:accountIdsFor(item),effectiveFrom}:{sharePercent:80,status:'active',effectiveFrom,gamAccountIds:[]});setOpen(true)};
  const assignmentLimit = 50;
  const assignPending=async row=>{
    if(!pendingChannel || pendingBusy)return;
    setPendingBusy(row.key);
    try{
      await api('/api/admin/channels/'+pendingChannel+'/link',{method:'PUT',body:JSON.stringify({
        gamAccountId:row.accountId,domain:row.domain,siteName:row.siteName,pendingOnly:true
      })});
      message.success('网站分配已保存');
    }catch(error){message.error(error.message.includes('link_already_assigned')?'链接已被分配，请刷新':error.message);}
    finally{await loadDomains();setPendingBusy(null);}
  };
  const openAssignment = channel => {
    setAssignTo(channel);
    setSelectedLinks([]);
    setLinkTxt({});
    setBatchEnabled(false);
    setBatchText('');
    setBatchResult(null);
    if (!domainRequest.current) void loadDomains();
  };
  const addBatchLinks = () => {
    const entries = [...new Set(batchText.trim().split(/[\s,，;；]+/).filter(Boolean))];
    const catalog = new Map();
    for (const row of linkOptions) {
      const matches = catalog.get(row.domain) || [];
      matches.push(row);
      catalog.set(row.domain, matches);
    }
    const next = new Map(selectedLinks.map(row => [row.key,row]));
    const unmatched = [], ambiguous = [], excess = [];
    for (const entry of entries) {
      const matches = catalog.get(hostname(entry)) || [];
      if (!matches.length) { unmatched.push(entry); continue; }
      if (matches.length > 1) { ambiguous.push(entry); continue; }
      const [row] = matches;
      if (next.has(row.key)) continue;
      if (next.size >= assignmentLimit) { excess.push(entry); continue; }
      next.set(row.key, row);
    }
    setSelectedLinks([...next.values()]);
    setBatchResult({unmatched, ambiguous, excess});
  };
  const saveAssignment=async()=>{
    if(!selectedLinks.length||!assignTo||assignBusy)return;
    setAssignBusy(true);
    try{
      const links=selectedLinks.map(row=>({
        gamAccountId:row.accountId,domain:row.domain,siteName:row.siteName,adxTxt:linkTxt[row.key]
      }));
      await api('/api/admin/channels/'+assignTo.id+'/link',{method:'PUT',body:JSON.stringify({
        links
      })});
      message.success('网站分配已保存');setAssignTo(null);void loadDomains();void loadRegistrations();
    }catch(error){
      const index=Number(error.message.match(/\(item (\d+)\)$/)?.[1]);
      const link=selectedLinks[index-1];
      message.error(link ? `${link.domain} (${link.networkCode}) · ${error.message}` : error.message);
    }finally{setAssignBusy(false)}
  };
  const deleteChannel=row=>Modal.confirm({
    title:'删除渠道 '+row.name+'？',
    content:'删除后该渠道将从列表移除，登录和 API 访问立即停用。历史报表与已签合同保留。',
    okText:'删除渠道',okButtonProps:{danger:true},cancelText:'取消',
    onOk:async()=>{
      try{
        await api('/api/admin/channels/'+row.id,{method:'DELETE'});
        message.success('渠道已删除');await load();void loadRegistrations();void loadDomains();
      }catch(error){
        message.error(error.message==='channel_has_gam_accounts'?'此渠道仍关联 GAM 账号，请先将账号转移到其他渠道后删除':error.message);
        throw error;
      }
    }
  });
  const deletePendingRegistration=row=>Modal.confirm({
    title:row.status==='signed'?'删除待复核申请？':'删除待签署申请？',
    content:<><div>{row.companyName} · {row.email}</div><p>{row.status==='signed'
      ? '确认后会删除注册账号和渠道方已提交的合同签名，并退出已有登录。该邮箱可以重新注册。'
      : '确认后会删除此注册账号并退出已有登录。该邮箱可以重新注册。'}</p></>,
    okText:'删除申请',okButtonProps:{danger:true},cancelText:'取消',
    onOk:async()=>{
      try{
        await api('/api/admin/channel-registrations/pending/'+row.userId+'?status='+row.status,{method:'DELETE'});
      }catch(error){
        if(error.message==='channel_registration_not_deletable'){
          message.warning('申请状态已变化，列表已刷新。');
          await loadRegistrations();
          return;
        }
        message.error(error.message);
        throw error;
      }
      setRegistrations(previous=>previous.filter(item=>item.id!==row.id));
      message.success('渠道申请已删除');
      await loadRegistrations();
    }
  });
  const resetPassword=row=>{
    let password='';
    Modal.confirm({
      title:'重置 '+(row.email||row.name)+' 的登录密码',
      content:<Input.Password autoComplete="new-password" placeholder="输入新密码" onChange={event=>{password=event.target.value}}/>,
      okText:'确认重置',cancelText:'取消',
      onOk:async()=>{
        if(!password){message.warning('请输入新密码');throw new Error('password_required')}
        await api('/api/admin/channels/'+row.id+'/password',{method:'POST',body:JSON.stringify({password})});
        message.success('密码已更新，旧会话已退出');
      }
    });
  };
  const rotateSecret=async r=>{const {secret}=await api(`/api/admin/channels/${r.id}/api-secret`,{method:'POST'});Modal.info({title:'新的渠道 API 密钥',width:620,content:<><Alert type="warning" showIcon message="密钥已同步至渠道后台「我的 API Key」。请通过安全方式交付，并妥善保存"/><Input.TextArea value={secret} readOnly autoSize style={{marginTop:16}}/></>});load()};
  const domainColumn={key:'domains',title:'已分配链接',width:265,className:'channel-list-sites',
    render:(_,row)=>{const domains=directory.get(row.id)||[];
      if(!domains.length)return <><span className="inventory-cell-label">已分配链接</span><Text type="secondary">{domainBusy?'正在后台更新。':domainIssues.length?'部分数据暂不可用':'0'}</Text></>;
      const names=[...new Set(domains.map(item=>item.domain))];
      return <div className="channel-site-stack">
        <span className="inventory-cell-label">已分配链接</span>
        {names.slice(0,2).map(name=><span className="channel-site-name" key={name}>{name}</span>)}
        <button className="channel-sites-link" type="button" onClick={()=>setDomainModalChannel(row)}><span>查看域名</span> <span>({domains.length})</span></button>
      </div>;
    }};
  const accountNames=new Map(gamAccounts.map(account=>[Number(account.id),account.name]));
  const ownerNames=new Map(items.map(row=>[Number(row.id),row.name]));
  const accountOptions=gamAccounts.map(account=>({value:Number(account.id),label:account.name+' · Network '+account.networkCode+(account.channelId?' · 当前 '+(ownerNames.get(Number(account.channelId))||'其他渠道'):''),disabled:account.status!=='active'||!Number(account.enabled)||!Number(account.reportConfigured)||Boolean(editing&&Number(account.channelId)===Number(editing.id))}));
  const accountColumn={title:'关联 GAM 账号',width:205,className:'channel-list-account',render:(_,row)=>{
    const ids=accountIdsFor(row);
    return <div className="channel-site-stack"><span className="inventory-cell-label">关联 GAM 账号</span>
      {ids.length ? ids.map(id=><span className="channel-site-name" key={id}>{accountNames.get(id)||('账号 '+id)}</span>) : <Text type="secondary">未关联</Text>}
    </div>;
  }};
  const previewAction = (userId, pending = false) => userId > 0 ? [{key:'preview',label:<a href={previewPagePath(pending ? '/my-contract' : '/', userId)} target="_blank" rel="noopener noreferrer">只读预览</a>}] : [];
  const channelMore = row => [
    ...(row.status==='active' ? previewAction(row.userId) : []),
    ...(!row.internalOnly ? [
      {key:'password',label:'重置密码',onClick:()=>resetPassword(row)},
      {key:'api',label:'轮换 API 密钥',onClick:()=>rotateSecret(row)},
      {type:'divider'}
    ] : []),
    {key:'delete',label:'删除渠道',danger:true,onClick:()=>deleteChannel(row)}
  ];
  const moreActions = actions => actions.length > 0 && <Dropdown trigger={['click']} menu={{items:actions}}>
    <Button size="small" icon={<EllipsisOutlined/>} title="更多操作" aria-label="更多操作"/>
  </Dropdown>;
  const channelIdentity = row => <div className="table-identity"><strong>{row.name||row.companyName}</strong>
    <Tooltip title={row.email}><span className="table-contact">{row.email||'仅内部管理'}</span></Tooltip></div>;
  const columns=[
    {title:'渠道 / 联系方式',key:'identity',width:250,className:'inventory-identity-cell',render:(_,row)=>channelIdentity(row)},
    accountColumn,
    domainColumn,
    {title:'分成',dataIndex:'sharePercent',width:100,align:'right',render:value=><><span className="inventory-cell-label">分成</span>{value}%</>},
    {title:'状态',width:130,render:(_,row)=><div className="inventory-status">
      <Tag color={row.status==='active'?'green':'default'}>{row.status==='active'?'启用':'停用'}</Tag>
      {!row.internalOnly&&<Text type="secondary">{row.apiConfigured?'API 已配置':'API 未生成'}</Text>}
    </div>},
    {title:'操作',width:255,className:'inventory-actions-cell',render:(_,row)=><div className="inventory-row-actions">
      <Button size="small" onClick={()=>show(row)}>编辑</Button>
      <Button size="small" type="text" disabled={row.status!=='active'} onClick={()=>openAssignment(row)}>分配链接</Button>
      {!row.internalOnly&&row.email&&<Button size="small" type="text" onClick={()=>setMailChannel(row)}>邮件</Button>}
      {moreActions(channelMore(row))}
    </div>}
  ];
  const registrationActions = row => {
    const pending = row.status==='registered' || row.status==='signed';
    const channel = {id:Number(row.channelId),name:row.channelName||row.companyName,email:row.email};
    const actions = pending || row.status==='approved' && row.channelId ? previewAction(row.userId, pending) : [];
    if (pending) actions.push({key:'delete',label:'删除申请',danger:true,onClick:()=>deletePendingRegistration(row)});
    if (row.status==='approved' && row.channelId) actions.push(
      {key:'password',label:'重置密码',onClick:()=>resetPassword(channel)},
      {type:'divider'},
      {key:'delete',label:'删除渠道',danger:true,onClick:()=>deleteChannel(channel)}
    );
    return <div className="inventory-row-actions">
      {row.status==='registered' ? <Text type="secondary">等待签署</Text> : <Button size="small" onClick={()=>setReviewingRegistration(row)}>{row.status==='signed'?'复核并签署':'查看合同'}</Button>}
      {row.status==='approved' && row.channelId ? <Button size="small" type="text" onClick={()=>openAssignment(channel)}>分配链接</Button> : null}
      {moreActions(actions)}
    </div>;
  };
  const channelForm = (<Form form={form} layout="vertical" onFinish={save}>
        <Form.Item name="name" label="渠道名称" rules={[{required:true}]}><Input/></Form.Item>
        <Form.Item name="gamAccountIds" label="关联 GAM 账号" extra="选中后，该账号的主域名、子域名、链接、广告单元和报表从生效日期起归当前渠道；原渠道历史数据保留。要转移账号，请在目标渠道选中它。"><Select mode="multiple" showSearch optionFilterProp="label" maxTagCount="responsive" placeholder="选择已接入的 Ad Manager 账号" options={accountOptions}/></Form.Item>
        <Form.Item name="email" label="登录邮箱（可选）" rules={[{type:'email'}]} extra="留空则仅用于后台归属，不创建渠道登录账号"><Input disabled={Boolean(editing)}/></Form.Item>
        {!editing&&<Form.Item noStyle shouldUpdate={(before,after)=>before.email!==after.email}>{({getFieldValue})=>getFieldValue('email')?<Form.Item name="password" label="初始密码" preserve={false} rules={[{required:true,min:10}]}><Input.Password/></Form.Item>:null}</Form.Item>}
        <Form.Item name="sharePercent" label="渠道默认分成比例（%）" rules={[{required:true}]}><InputNumber min={0} max={100} precision={2} style={{width:'100%'}}/></Form.Item>
        <Form.Item name="effectiveFrom" label="分成及账号归属生效日期" rules={[{required:true,message:'请选择生效日期'}]} extra="按报表日期生效，包含当天。之前的分成和归属沿用历史记录。"><DatePicker format="YYYY-MM-DD" style={{width:'100%'}}/></Form.Item>
        <Form.Item name="status" label="状态"><Select options={[{value:'active',label:'启用'},{value:'disabled',label:'停用'}]}/></Form.Item>
        <Button type="primary" htmlType="submit">保存并读回</Button>
      </Form>);
  return <Space direction="vertical" size={16} className="page-stack channels-workspace">
    <div className="page-heading"><div><Title level={2}>渠道管理</Title></div><Space wrap><PartyASignatureSettings user={user}/><Button type="primary" icon={<PlusOutlined/>} onClick={()=>show(null)}>新建渠道</Button></Space></div>
    <Card className="channel-directory-card" title="现有渠道" extra={<Button size="small" icon={<ReloadOutlined/>} loading={domainBusy} onClick={()=>void loadDomains(true)}>刷新 GAM 域名</Button>}>
      {domainIssues.length > 0 && <Alert type="warning" showIcon message={domainIssues.join('；')}/>}
      <Table className="channel-directory-table inventory-mobile-table" size="small" rowKey="id" dataSource={items}
        numericKeys={['sharePercent']} columns={columns} pagination={{pageSize:10,hideOnSinglePage:true}}/>
    </Card>
    <Card title={<Space><span>待分配链接</span><Tag>{pendingLinks.length}</Tag></Space>}>
      {pendingLinks.length>0 && <Select showSearch optionFilterProp="label" placeholder="选择目标渠道" aria-label="选择目标渠道" style={{width:220,maxWidth:'100%',marginBottom:12}}
        value={pendingChannel??undefined} onChange={setPendingChannel} disabled={Boolean(pendingBusy)} options={items.filter(item=>item.status==='active').map(item=>({value:item.id,label:item.name}))}/>}
      <Table size="small" rowKey="key" dataSource={pendingLinks} loading={domainBusy && !pendingLinks.length} pagination={{pageSize:10,hideOnSinglePage:true}}
        locale={{emptyText:domainIssues.length?'部分数据暂不可用':'暂无待分配链接'}} columns={[
          {title:'子域名',dataIndex:'domain'},{title:'GAM 账号',dataIndex:'accountName'},{title:'Network',dataIndex:'networkCode'},
          {title:'操作',render:(_,row)=><Button size="small" loading={pendingBusy===row.key} disabled={!pendingChannel||Boolean(pendingBusy)||domainBusy} onClick={()=>assignPending(row)}>确认分配</Button>}
        ]}/>
    </Card>
    <Card className="channel-review-card" title="渠道注册与合同审核" extra={<Button size="small" icon={<ReloadOutlined/>} loading={registrationLoading} onClick={()=>void loadRegistrations()}>刷新申请</Button>}>
      <div className="channel-review-counts">
        <Tag color="blue"><span>待签约</span> {registrations.filter(row=>row.status==='registered').length}</Tag>
        <Tag color="gold"><span>待复核</span> {registrations.filter(row=>row.status==='signed').length}</Tag>
      </div>
      <Table className="channel-review-table inventory-mobile-table" size="small" rowKey="id" dataSource={registrations}
        loading={registrationLoading} pagination={{pageSize:8,showSizeChanger:false,hideOnSinglePage:true}} columns={[
        {title:'渠道主体 / 联系方式',key:'identity',width:280,className:'inventory-identity-cell',render:(_,row)=><div className="table-identity">
          <strong>{row.companyName}</strong>{row.contactName && row.contactName !== row.companyName && <span>{row.contactName}</span>}
          <Tooltip title={row.email}><span className="table-contact">{row.email}</span></Tooltip>
          {row.channelName && row.channelName !== row.companyName && <span>{row.channelName}</span>}
        </div>},
        {title:'已分配网站',key:'sites',width:300,render:(_,row)=>{
          const domains = [...new Set((row.assignedDomains || '').split(',').map(name=>name.trim()).filter(Boolean))];
          return <div className="channel-site-stack"><span className="inventory-cell-label">已分配网站</span>
            {domains.slice(0,2).map(name=><span className="channel-site-name" key={name}>{name}</span>)}
            {domains.length === 0 && <Text type="secondary">—</Text>}
            {domains.length > 2 && <details className="channel-sites-details"><summary><span>其余域名</span> ({domains.length - 2})</summary>
              {domains.slice(2).map(name=><span className="channel-site-name" key={name}>{name}</span>)}
            </details>}
          </div>;
        }},
        {title:'申请时间（北京时间）',dataIndex:'createdAt',width:168,render:value=><><span className="inventory-cell-label">申请时间（北京时间）</span><span className="table-timestamp">{formatApplicationTime(value)}</span></>},
        {title:'状态',dataIndex:'status',width:130,render:value=><Tag color={value==='approved'?'green':value==='rejected'?'red':value==='registered'?'blue':'gold'}>{value==='approved'?'已开通':value==='rejected'?'已拒绝':value==='registered'?'待渠道签约':'待平台复核'}</Tag>},
        {title:'操作',width:205,className:'inventory-actions-cell',render:(_,row)=>registrationActions(row)}
      ]}/>
    </Card>
    <ChannelRegistrationReview registration={reviewingRegistration} accounts={gamAccounts} user={user} onClose={()=>setReviewingRegistration(null)} onDone={()=>{setReviewingRegistration(null);void loadRegistrations();void load();void loadDomains()}}/>
    <Modal open={Boolean(assignTo)} title={<Space>分配链接<Tag>{assignTo?.name}</Tag></Space>} okText="保存分配" width={680}
      onOk={saveAssignment} okButtonProps={{disabled:!selectedLinks.length}} cancelButtonProps={{disabled:assignBusy}} confirmLoading={assignBusy} onCancel={()=>{if(!assignBusy)setAssignTo(null)}}>
      <Form layout="vertical">
        <Space wrap size={12} style={{marginBottom:12}}>
          <Button size="small" icon={<ReloadOutlined/>} loading={domainBusy} onClick={()=>void loadDomains(true)}>刷新 GAM 域名</Button>
          <Text type="secondary" role="status">{domainBusy?'正在刷新域名…':domainIssues.length?'部分数据暂不可用':null}</Text>
        </Space>
        <Form.Item label={<Space wrap><span>网站与 GAM 账号</span><Tag><span>候选域名</span> {linkOptions.length}</Tag><Text type="secondary"><span>本次已选</span> {selectedLinks.length} / {assignmentLimit}</Text></Space>}>
          <Select mode="multiple" showSearch={{filterOption:(input,option)=>{
            const query = input.trim().toLowerCase();
            const search = /^https?:\/\//.test(query) ? hostname(query) || query : query;
            return option.label.toLowerCase().includes(search);
          }}} maxCount={assignmentLimit} maxTagCount={3} aria-label="网站与 GAM 账号"
            placeholder="搜索域名或 GAM 账号" value={selectedLinks.map(row=>row.key)} disabled={assignBusy}
            loading={domainBusy} options={linkOptions} onChange={(_,rows)=>setSelectedLinks(rows)}
            optionRender={option=><Space wrap size={6}><span>{option.label}</span><Tag>{option.data.source==='GAM Sites'&&<><span>广告审核</span> · </>}<span>{assignmentSiteStatus(option.data)}</span></Tag></Space>}
            notFoundContent={domainBusy ? <Spin size="small"/> : '没有匹配的网站'}/>
        </Form.Item>
        {domainIssues.length>0&&<Alert showIcon type="warning" style={{marginBottom:16}}
          message={domainIssues.join('；')}/>}
        <Form.Item>
          <Checkbox checked={batchEnabled} onChange={event=>setBatchEnabled(event.target.checked)}>批量分配</Checkbox>
        </Form.Item>
        {batchEnabled && <>
          <Form.Item label="批量输入域名" extra="每行一个域名或网址，支持逗号分隔。">
            <Input.TextArea rows={4} value={batchText} maxLength={20000} disabled={assignBusy}
              onChange={event=>{setBatchText(event.target.value);setBatchResult(null);}}
              placeholder="粘贴子域名" aria-label="批量输入域名"/>
          </Form.Item>
          <Form.Item>
            <Button disabled={assignBusy || domainBusy || !batchText.trim()} loading={domainBusy} onClick={addBatchLinks}>匹配并加入所选</Button>
          </Form.Item>
          {batchResult && (batchResult.unmatched.length + batchResult.ambiguous.length + batchResult.excess.length > 0) &&
            <Alert type="warning" showIcon style={{marginBottom:16,overflowWrap:'anywhere'}} message={<div>
              {batchResult.unmatched.length > 0 && <div><span>未找到</span> · {batchResult.unmatched.join('、')}</div>}
              {batchResult.ambiguous.length > 0 && <div><span>有多个 GAM 账号，请在上方搜索后选择</span> · {batchResult.ambiguous.join('、')}</div>}
              {batchResult.excess.length > 0 && <div><span>已达到 50 条上限</span> · {batchResult.excess.join('、')}</div>}
            </div>}/>}
        </>}
        {selectedLinks.length>0&&<>
          <Alert showIcon style={{marginBottom:16}} type={selectedLinks.some(row=>row.owner&&row.owner!==assignTo?.id)?'warning':'info'}
            message="保存后，所选域名在对应 GAM 账号下的历史报表和回退记录对目标渠道可见。"/>
          <div style={{maxHeight:'45vh',overflowY:'auto'}}>
            <Collapse size="small" items={selectedLinks.map(row=>({
              key:row.key,
              label:<Space wrap><Text strong>{row.domain}</Text><Text type="secondary">{row.accountName} ({row.networkCode})</Text>
                <Tag color={row.owner&&row.owner!==assignTo?.id?'orange':undefined}><span>当前归属</span> · {ownerNames.get(row.owner)||'未分配'}</Tag></Space>,
              children:<Form.Item label="网站广告授权 TXT" style={{marginBottom:0}}>
                <Input.TextArea rows={3} maxLength={16000} value={linkTxt[row.key]??row.txt??''} disabled={assignBusy}
                  onChange={event=>setLinkTxt(previous=>({...previous,[row.key]:event.target.value}))}
                  placeholder="粘贴对应账号的 TXT，每行一条"/>
              </Form.Item>
            }))}/>
          </div>
        </>}
      </Form>
    </Modal>
    {mailChannel&&<ChannelMail key={mailChannel.id} channel={mailChannel} canViewBills={canVisit(user,'settlement')} onClose={()=>setMailChannel(null)}/>}
    <ChannelDomainModal channel={domainModalChannel} domains={directory} ownerNames={ownerNames} issues={domainIssues} busy={domainBusy} onClose={()=>setDomainModalChannel(null)}/>
    <Drawer title={editing?'编辑渠道':'新建渠道'} open={open} onClose={()=>setOpen(false)} width={520} destroyOnClose>
      {editing ? <Tabs key={editing.id} items={[
        { key:'details', label:'渠道资料', children:<Space direction="vertical" size={16} className="page-stack">
          {channelForm}
          <Collapse items={[{ key:'shares', label:'账号与域名分成例外', children:
            <ChannelShareEditor key={editing.id} channel={editing} assignedDomains={domainsByChannel.get(editing.id) || []}/>
          }]}/>
        </Space> },
        { key:'upstream', label:'上游结算', children:
          canVisit(user, 'gam') || canVisit(user, 'settlement')
            ? <UpstreamAccountEditor gamAccounts={gamAccounts}/>
            : <Alert showIcon type="info" message="上游配置需要账号管理或账单中心权限。"/>
        },
      ]}/> : channelForm}
    </Drawer>
  </Space>;
}

function DataImport() {
  const [channels,setChannels]=useState([]),[runs,setRuns]=useState([]),[channelId,setChannelId]=useState(),[file,setFile]=useState(null),[payload,setPayload]=useState(null),[preview,setPreview]=useState(null),[busy,setBusy]=useState(false);
  const load=()=>Promise.all([api('/api/admin/channels'),api('/api/admin/imports')]).then(([c,r])=>{setChannels(c.items);setRuns(r.items)});useEffect(()=>{load().catch(e=>message.error(e.message))},[]);
  const choose=async e=>{const picked=e.target.files?.[0];if(!picked)return;try{setPayload(JSON.parse(await picked.text()));setFile(picked);setPreview(null)}catch{message.error('JSON 文件无法解析')}};
  const preflight=async()=>{if(!channelId||!payload)return message.warning('请选择渠道并上传 JSON');setBusy(true);try{setPreview(await api('/api/admin/imports/preview',{method:'POST',body:JSON.stringify({channelId,fileName:file.name,payload})}))}catch(e){message.error(e.message)}finally{setBusy(false)}};
  const commit=async()=>{setBusy(true);try{const r=await api('/api/admin/imports',{method:'POST',body:JSON.stringify({channelId,fileName:file.name,payload})});message.success(`导入完成：成功 ${r.accepted} 条，拒绝 ${r.rejected} 条`);setPreview(null);setPayload(null);setFile(null);load()}catch(e){message.error(e.message)}finally{setBusy(false)}};
  return <Space direction="vertical" size={16} className="page-stack"><div className="page-heading"><div><Title level={2}>JSON 数据导入</Title><Text type="secondary">按 Google Ad Manager API 字段口径预检，重复数据按维度键更新</Text></div></div><Alert type="info" showIcon message="Google Ad Manager 字段说明" description={<span>API 专用维度与指标需要在互动式报告中开启“访问 API 字段”后才能显示；部分维度与指标不可组合。系统会标准化核心字段，并完整保留其他原始字段。</span>}/><Card title="上传数据"><Space wrap><Select placeholder="选择所属渠道" value={channelId} onChange={setChannelId} style={{width:260}} options={channels.map(c=>({value:c.id,label:c.name}))}/><label className="file-button"><UploadOutlined/> {file?.name||'选择 JSON 文件'}<input type="file" accept="application/json,.json" onChange={choose}/></label><Button type="primary" loading={busy} disabled={!payload||!channelId} onClick={preflight}>预检字段</Button></Space>{preview&&<div className="import-preview"><Alert type={preview.rejected?'warning':'success'} showIcon message={`共 ${preview.totalRows} 条；通过 ${preview.accepted} 条，拒绝 ${preview.rejected} 条`} description={<Space direction="vertical" size={4}><span>字段映射：{preview.fieldMappings.map(v=>`${v.source} → ${v.field}`).join('、')||'未识别'}</span>{preview.missingRequiredFields.length>0&&<Text type="danger">缺少核心字段：{preview.missingRequiredFields.join('、')}</Text>}{preview.preservedFields.length>0&&<span>仅保留原值：{preview.preservedFields.join('、')}</span>}</Space>}/><Button type="primary" danger={preview.rejected>0} disabled={!preview.accepted} loading={busy} onClick={commit}>确认导入</Button></div>}</Card><Card title="导入记录"><Table rowKey="id" dataSource={runs} numericKeys={['totalRows','acceptedRows','rejectedRows']} columns={[{title:'时间',dataIndex:'createdAt'},{title:'渠道',dataIndex:'channelName'},{title:'文件',dataIndex:'sourceFile',ellipsis:true},{title:'总数',dataIndex:'totalRows'},{title:'成功',dataIndex:'acceptedRows'},{title:'拒绝',dataIndex:'rejectedRows'},{title:'状态',dataIndex:'status'}]}/></Card></Space>;
}

const operationStatuses = [
  { value:'normal', label:'正常', color:'green' },
  { value:'limited', label:'限流', color:'gold' },
  { value:'unavailable', label:'不可用（含封禁）', shortLabel:'不可用', color:'red' },
  { value:'unknown', label:'未设置', color:'default' }
];
const operationOptions = operationStatuses.map(({value,label}) => ({value,label}));

function operationTag(value) {
  const status = operationStatuses.find(item => item.value === value) ?? operationStatuses.find(item => item.value === 'unknown');
  const tag = <Tag className="state-tag" color={status.color}>{status.shortLabel || status.label}</Tag>;
  return status.shortLabel ? <Tooltip title={status.label}>{tag}</Tooltip> : tag;
}

function GamAccounts() {
  const [items,setItems] = useState([]), [channels,setChannels] = useState([]), [upstream,setUpstream] = useState([]), [runs,setRuns] = useState([]);
  const [loadError,setLoadError] = useState('');
  const [filters,setFilters] = useState({});
  const [busy,setBusy] = useState(''), [editing,setEditing] = useState(null), [reportAccount,setReportAccount] = useState(null);
  const [file,setFile] = useState(null), [credentials,setCredentials] = useState(null), [preview,setPreview] = useState(null);
  const [dates,setDates] = useState(null);
  const [form] = Form.useForm(), [filterForm] = Form.useForm(), [reportForm] = Form.useForm();
  const accountRequest = useRef(null);
  const load = async () => {
    accountRequest.current?.abort();
    const controller = new AbortController();
    accountRequest.current = controller;
    const { signal } = controller;
    const resources = [['gam-accounts',setItems],['channels',setChannels],
      ['upstream-accounts',setUpstream],['gam-sync/runs',setRuns]];
    setLoadError('');
    const results = await Promise.allSettled(resources.map(async ([resource,apply]) => {
      const data = await api('/api/admin/'+resource,{signal});
      if (!signal.aborted) apply(data.items || []);
    }));
    if (signal.aborted) return;
    if (results[0].status === 'rejected') {
      setLoadError('账号列表加载失败：' + results[0].reason.message);
      throw results[0].reason;
    }
    if (results.some(result => result.status === 'rejected')) {
      setLoadError('部分辅助信息加载失败，账号列表仍可使用；请刷新重试。');
    }
  };
  useEffect(() => {
    load().catch(e => message.error(e.message));
    return () => accountRequest.current?.abort();
  }, []);
  const choose = async e => {
    const picked = e.target.files?.[0]; if (!picked) return;
    try { const json = JSON.parse(await picked.text()); if (!json.client_email || !json.private_key) throw new Error('invalid'); setCredentials(json); setFile(picked); }
    catch { setCredentials(null); setFile(null); message.error('服务账号 JSON 缺少 client_email 或 private_key'); }
  };
  const openCreate = () => {
    form.resetFields(); form.setFieldsValue({advertiserSharePercent:0,operationStatus:'normal',enabled:true});
    setCredentials(null); setFile(null); setEditing({id:null});
  };
  const openEdit = item => {
    form.setFieldsValue({name:item.name,accountEmail:item.accountEmail,networkCode:item.networkCode,advertiser:item.advertiser || upstreamField(item,'advertiser').replace('—',''),bd:item.bd || upstreamField(item,'bd').replace('—',''),advertiserSharePercent:item.advertiserSharePercent || 0,operationStatus:item.operationStatus || 'normal',enabled:item.enabled !== 0,notes:item.notes});
    setCredentials(null); setFile(null); setEditing(item);
  };
  const save = async values => {
    if (!editing?.id && !credentials) return message.warning('新建账户需要上传服务账号 JSON');
    if (!editing?.id && items.some(item=>item.networkCode===values.networkCode?.trim())) return message.error('Network Code 已存在，请用编辑操作');
    setBusy('save');
    try {
      const payload = {...values,enabled:Boolean(values.enabled),...(credentials?{credentials}:{})};
      const saved = await api(editing?.id?'/api/admin/gam-accounts/'+editing.id:'/api/admin/gam-accounts', {method:editing?.id?'PUT':'POST',body:JSON.stringify(payload)});
      if (payload.enabled && (!editing?.id || credentials)) {
        try {
          const connected = await api('/api/admin/gam-accounts/'+saved.item.id+'/test', {method:'POST',body:'{}'});
          if (connected.syncSetup?.status === 'failed' || connected.siteSync?.status === 'failed') {
            message.warning('账号已保存，部分同步配置失败，请点击测试连接重试');
          } else message.success('账号已保存并完成同步配置');
        } catch (error) { message.warning('账号已保存，连接验证失败：' + error.message); }
      } else message.success(editing?.id?'账号已更新':'账户已保存，请测试连接');
      form.resetFields(); setCredentials(null); setFile(null); setEditing(null); await load();
    }
    catch(e) { message.error(e.message); } finally { setBusy(''); }
  };
  const invoke = async (id, action, body, label) => {
    setBusy(id + ':' + action);
    try {
      const response = await api('/api/admin/gam-accounts/' + id + '/' + action, {method:'POST',body:JSON.stringify(body || {})});
      if (action === 'preview') setPreview({account:items.find(x => x.id === id), ...response.preview});
      if (action === 'test' && (response.syncSetup?.status === 'failed' || response.siteSync?.status === 'failed')) {
        message.warning('连接成功，部分同步配置失败：' + (response.syncSetup?.error || response.siteSync?.error));
      } else message.success(label);
      await load(); return true;
    } catch(e) { message.error(e.message); if (action === 'test') await load().catch(() => {}); return false; } finally { setBusy(''); }
  };
  const openReport = item => { setReportAccount(item); reportForm.setFieldsValue({channelId:item.channelId || undefined,upstreamAccountId:item.upstreamAccountId || undefined,moneyDivisor:item.moneyDivisor || 1}); };
  const configure = async values => { if (await invoke(reportAccount.id,'report',values,'REST 报表已配置，请先预览并核对金额')) { setReportAccount(null); setPreview(null); } };
  const selectedDates = () => dates ? {start:dates[0].format('YYYY-MM-DD'),end:dates[1].format('YYYY-MM-DD')} : {};
  const previewReport = item => invoke(item.id,'preview',selectedDates(),'报表预览完成');
  const syncNow = item => invoke(item.id,'sync-now',selectedDates(),'REST 数据已写入本地报表');
  const upstreamField = (item, field) => [...new Set(upstream.filter(account => account.gamAccountId === item.id).map(account => account[field]).filter(Boolean))].join('、') || '—';
  const filteredItems = items.filter(item => {
    const search = String(filters.search || '').trim().toLowerCase();
    return (!search || [item.name,item.accountEmail,item.networkCode].some(value=>String(value||'').toLowerCase().includes(search))) &&
      (!filters.advertiser || (item.advertiser || upstreamField(item,'advertiser')) === filters.advertiser) &&
      (!filters.bd || (item.bd || upstreamField(item,'bd')) === filters.bd) &&
      (!filters.operationStatus || item.operationStatus === filters.operationStatus) &&
      (filters.enabled === undefined || Boolean(item.enabled) === filters.enabled);
  });
  const advertiserOptions = [...new Set(items.map(item=>item.advertiser || upstreamField(item,'advertiser')).filter(value=>value && value!=='—'))].map(value=>({value,label:value}));
  const bdOptions = [...new Set(items.map(item=>item.bd || upstreamField(item,'bd')).filter(value=>value && value!=='—'))].map(value=>({value,label:value}));
  const accountActions = item => [
    {key:'test',label:'测试 REST 连接'},
    {key:'report',label:'配置报表',disabled:item.status!=='active'||!item.enabled},
    {key:'preview',label:'预览报表',disabled:!item.reportName||!item.enabled},
    {key:item.syncEnabled?'pause':'activate',label:item.syncEnabled?'暂停自动同步':'启用自动同步',disabled:!item.syncEnabled&&(!item.lastPreviewAt||!item.enabled)},
    {key:'sync',label:'立即同步',disabled:!item.syncEnabled||!item.enabled}
  ];
  const accountAction = (item, key) => {
    if (key==='test') return void invoke(item.id,'test',{},'连接成功');
    if (key==='report') return openReport(item);
    if (key==='preview') return void previewReport(item);
    if (key==='pause') return void invoke(item.id,'pause',{},'自动入库已暂停');
    if (key==='activate') return Modal.confirm({title:'已核对金额单位及新旧报表口径？',onOk:()=>invoke(item.id,'activate',{},'自动入库已启用')});
    if (key==='sync') return Modal.confirm({title:'确认将所选日期范围写入本地报表？',content:dates?'使用上方手选日期。':'默认按此账号网络时区读取昨日到今日。',onOk:()=>syncNow(item)});
  };
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>账号管理</Title><Text type="secondary">管理 Ad Manager 账号、授权密钥与数据同步</Text></div><Button type="primary" icon={<PlusOutlined/>} onClick={openCreate}>新增账号</Button></div>
    {loadError && <Alert type="warning" showIcon message={loadError} action={<Button size="small" onClick={() => load().catch(e => message.error(e.message))}>重试</Button>}/>}
    <Card className="account-filter-card"><Form form={filterForm} onFinish={setFilters} className="account-filter-form">
      <Form.Item name="search"><Input allowClear placeholder="账号名称 / 邮箱"/></Form.Item>
      <Form.Item name="advertiser"><Select allowClear placeholder="广告主" options={advertiserOptions}/></Form.Item>
      <Form.Item name="bd"><Select allowClear placeholder="BD" options={bdOptions}/></Form.Item>
      <Form.Item name="operationStatus"><Select allowClear placeholder="运营状态" options={operationOptions}/></Form.Item>
      <Form.Item name="enabled"><Select allowClear placeholder="启用状态" options={[{value:true,label:'已启用'},{value:false,label:'已停用'}]}/></Form.Item>
      <Form.Item><Space><Button type="primary" htmlType="submit">搜索</Button><Button onClick={()=>{filterForm.resetFields();setFilters({});}}>重置</Button></Space></Form.Item>
    </Form></Card>
    <Card className="account-table-card"><Table rowKey="id" dataSource={filteredItems} locale={{emptyText:'暂无账号'}} pagination={{pageSize:10,showSizeChanger:false}} scroll={{x:1135}} columns={[
      {title:'账号',width:210,render:(_,item)=><div className="account-identity"><strong><AccountLabel value={item.name}/></strong>{item.accountEmail !== item.name && (item.accountEmail || !item.name?.includes('@')) && <small><AccountLabel value={item.accountEmail || '未填写账号邮箱'}/></small>}</div>},
      {title:'Network Code',width:145,render:(_,item)=><div className="account-identity">{item.networkCode}<small>{item.timeZone||'时区待测试'}</small></div>},
      {title:'广告主',width:125,ellipsis:true,render:(_,item)=>item.advertiser || upstreamField(item,'advertiser')},
      {title:'BD',width:95,ellipsis:true,render:(_,item)=>item.bd || upstreamField(item,'bd')},
      {title:'运营状态',dataIndex:'operationStatus',width:95,render:operationTag},
      {title:'启用',dataIndex:'enabled',width:85,render:value=><Tag className="state-tag" color={value?'green':'default'}>{value?'已启用':'已停用'}</Tag>},
      {title:'配置',width:230,render:(_,item)=><Space size={[4,4]} wrap><Tag className="account-status-tag" icon={<KeyOutlined/>} color={item.credentialConfigured?'blue':'red'}>{item.credentialConfigured?'密钥已配':'缺少密钥'}</Tag><Tag className="account-status-tag" icon={<LinkOutlined/>} color={item.status==='active'?'green':item.status==='error'?'red':'orange'}>{item.status==='active'?'连接可用':item.status==='error'?'连接失败':'待测试'}</Tag><Tag className="account-status-tag" icon={<SyncOutlined/>} color={item.syncEnabled?'green':'default'}>{item.syncEnabled?'同步启用':'同步暂停'}</Tag></Space>},
      {title:'操作',width:150,render:(_,item)=><Space size={4}><Button type="link" onClick={()=>openEdit(item)}>编辑</Button><Dropdown menu={{items:accountActions(item),onClick:({key})=>accountAction(item,key)}} trigger={['click']}><Button size="small">更多</Button></Dropdown></Space>}
    ]}/></Card>
    <Alert type="warning" showIcon message="先核对新旧报表的财务口径" description="REST 的 AD_EXCHANGE_REVENUE 与旧报表的行项目级收入不可直接视为相同。请先选择渠道、上游账户和金额单位，预览核对后再启用自动入库。"/>
    <Card title="日期范围（预览或手动同步）"><Space wrap><DatePicker.RangePicker value={dates} onChange={setDates} presets={[{label:'今天',value:() => reportPresetRange('today')},{label:'昨天',value:() => reportPresetRange('yesterday')}]} placeholder={['账号时区：昨日','账号时区：今日']}/><Text type="secondary">留空时按每个 Ad Manager 账号自身时区读取昨日到今日；快捷或手选日期则按指定日期。</Text></Space></Card>
    {preview&&<Card title={'预览：'+preview.account?.name+' / '+preview.start+' 至 '+preview.end}><Descriptions items={[
      {key:'rows',label:'行数',children:preview.rows},{key:'revenue',label:'收入（USD）',children:Number(preview.revenue).toFixed(2)},
      {key:'divisor',label:'金额除数',children:preview.moneyDivisor}
    ]}/><Table size="small" rowKey={(_,i)=>i} dataSource={preview.sample||[]} numericKeys={['hour','requests','impressions','revenue']} scroll={{x:1000}} columns={[
      {title:'日期',dataIndex:'reportDate'},{title:'小时',dataIndex:'hour'},{title:'域名',dataIndex:'domain'},{title:'广告单元',dataIndex:'adUnit'},
      {title:'国家',dataIndex:'country'},{title:'请求',dataIndex:'requests'},{title:'展示',dataIndex:'impressions'},{title:'收入',dataIndex:'revenue'}
    ]}/></Card>}
    <Card title="同步记录"><Table size="small" rowKey="id" dataSource={runs} numericKeys={['rowsRead','rowsWritten']} columns={[
      {title:'账户',dataIndex:'gamAccountName'},{title:'开始',dataIndex:'windowStart'},{title:'结束',dataIndex:'windowEnd'},
      {title:'状态',dataIndex:'status'},{title:'读取',dataIndex:'rowsRead'},{title:'写入',dataIndex:'rowsWritten'},{title:'错误',dataIndex:'error',ellipsis:true}
    ]}/></Card>
    <Modal title={editing?.id?'编辑 Ad Manager 账号':'新增 Ad Manager 账号'} open={Boolean(editing)} onCancel={()=>setEditing(null)} footer={null} width={760} maskClosable={false} forceRender styles={{body:{maxHeight:'calc(100vh - 190px)',overflowY:'auto'}}}>
      <Form form={form} layout="vertical" onFinish={save}>
        <Row gutter={16}>
          <Col xs={24} md={12}><Form.Item name="name" label="账号名称" rules={[{required:true,message:'请输入账号名称'}]}><Input maxLength={200}/></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name="accountEmail" label="账号邮箱" rules={[{type:'email',message:'邮箱格式不正确'}]}><Input type="email"/></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name="networkCode" label="Network Code" extra={editing?.id?'创建后不可更改；更换网络请新增账号':null} rules={[{required:true,pattern:/^\d{6,}$/,message:'请输入至少 6 位数字'}]}><Input readOnly={Boolean(editing?.id)}/></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name="bd" label="BD"><Input maxLength={200}/></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name="advertiser" label="广告主"><Input maxLength={200}/></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name="advertiserSharePercent" label="广告主分成比例（%）"><InputNumber min={0} max={100} precision={2} style={{width:'100%'}}/></Form.Item></Col>
        </Row>
        <Form.Item label={editing?.id?'替换 Google JSON 密钥（可选）':'Google JSON 密钥'} required={!editing?.id}>
          <label className="account-key-upload"><UploadOutlined/> <span>{file?.name|| (editing?.id?'留空保留当前密钥，上传则替换':'点击上传服务账号 JSON')}</span><input type="file" accept="application/json,.json" onChange={choose}/></label>
          <Text type="secondary">密钥仅在服务器加密保存，页面不会回显明文。替换密钥或 Network Code 后，需重新测试和启用同步。</Text>
        </Form.Item>
        <Row gutter={16}>
          <Col xs={24} md={12}><Form.Item name="operationStatus" label="运营状态"><Select options={operationOptions}/></Form.Item></Col>
          <Col xs={24} md={12}><Form.Item name="enabled" label="启用状态" valuePropName="checked"><Switch checkedChildren="启用" unCheckedChildren="停用"/></Form.Item></Col>
        </Row>
        <Form.Item name="notes" label="备注"><Input.TextArea rows={2} maxLength={2000} showCount/></Form.Item>
        <div className="account-proxy-note"><strong>代理配置（可选）</strong><Text type="secondary">当前 REST 连接沿用服务器网络代理配置。</Text></div>
        <Text type="secondary">账号资料中的广告主比例仅用于记录；实际结算以「账单中心」为准。停用账号会暂停自动同步。</Text>
        <div className="account-modal-actions"><Button onClick={()=>setEditing(null)}>取消</Button><Button type="primary" htmlType="submit" loading={busy==='save'}>保存账号</Button></div>
      </Form>
    </Modal>
    <Drawer title="配置 REST 报表" open={Boolean(reportAccount)} onClose={()=>setReportAccount(null)} width={560} destroyOnClose>
      <Form form={reportForm} layout="vertical" onFinish={configure}>
        <Form.Item name="channelId" label="收入所属渠道" rules={[{required:true}]}><Select options={channels.filter(x=>x.status==='active').map(x=>({value:x.id,label:x.name}))}/></Form.Item>
        <Form.Item name="upstreamAccountId" label="上游结算账户" rules={[{required:true}]}><Select options={upstream.filter(x=>x.gamAccountId===reportAccount?.id && x.status==='active').map(x=>({value:x.id,label:x.name}))}/></Form.Item>
        <Form.Item name="moneyDivisor" label="REST 金额单位" rules={[{required:true}]}><Select options={[{value:1,label:'API 值为 USD'},{value:1000000,label:'API 值为 micros（除以 1,000,000）'}]}/></Form.Item>
        <Alert type="info" showIcon message="保存配置会暂停自动入库，直到重新预览并启用" style={{marginBottom:16}}/>
        <Button type="primary" htmlType="submit" loading={busy===reportAccount?.id+':report'}>保存报表配置</Button>
      </Form>
    </Drawer>
  </Space>;
}

function AdminUsers({user}){
  const [items,setItems]=useState([]),[editing,setEditing]=useState(null),[open,setOpen]=useState(false),[loading,setLoading]=useState(true),[saving,setSaving]=useState(false);
  const [form]=Form.useForm();
  const isSuper=Form.useWatch('isSuperAdmin',form);
  const load=async()=>{setLoading(true);try{setItems((await api('/api/admin/users')).items||[])}catch(e){message.error('管理员账户加载失败：'+e.message)}finally{setLoading(false)}};
  useEffect(()=>{load()},[]);
  const openCreate=()=>{setEditing(null);form.resetFields();form.setFieldsValue({isSuperAdmin:false,sidebarPermissions:['dashboard','reports']});setOpen(true)};
  const openEdit=item=>{setEditing(item);form.setFieldsValue({name:item.name,status:item.status,isSuperAdmin:item.isSuperAdmin,sidebarPermissions:item.sidebarPermissions});setOpen(true)};
  const save=async values=>{setSaving(true);try{const path=editing?'/api/admin/users/'+editing.id:'/api/admin/users';await api(path,{method:editing?'PUT':'POST',body:JSON.stringify(values)});message.success(editing?'管理员权限已更新；该账号需重新登录':'管理员已创建');setOpen(false);await load()}catch(e){message.error('保存失败：'+e.message)}finally{setSaving(false)}};
  const reset=item=>Modal.confirm({title:'重置 '+item.name+' 的密码',content:<Input.Password id="admin-new-password" placeholder="至少10位"/>,onOk:async()=>{const password=document.getElementById('admin-new-password')?.value||'';try{await api('/api/admin/users/'+item.id+'/password',{method:'POST',body:JSON.stringify({password})});message.success('密码已更新，旧会话已退出')}catch(e){message.error('重置失败：'+e.message);throw e}}});
  const remove=async item=>{try{await api('/api/admin/users/'+item.id,{method:'DELETE'});message.success('管理员已删除，旧会话已失效');await load()}catch(e){message.error('删除失败：'+e.message)}};
  return <Space direction="vertical" size={16} className="page-stack">
    <div className="page-heading"><div><Title level={2}>管理员账户</Title><Text type="secondary">最高管理员可授权菜单并管理其他管理员；权限同时在后端接口校验</Text></div><Button type="primary" icon={<PlusOutlined/>} onClick={openCreate}>新增管理员</Button></div>
    <Card><Table loading={loading} rowKey="id" dataSource={items} scroll={{x:1100}} columns={[
      {title:'姓名',dataIndex:'name',width:130},{title:'邮箱',dataIndex:'email',width:250},
      {title:'身份',dataIndex:'isSuperAdmin',width:130,render:value=><Tag color={value?'gold':'blue'}>{value?'最高管理员':'普通管理员'}</Tag>},
      {title:'可访问菜单',dataIndex:'sidebarPermissions',render:(views,row)=>row.isSuperAdmin?'全部菜单':(views||[]).map(view=>adminPermissionOptions.find(option=>option.value===view)?.label||view).join('、')},
      {title:'状态',dataIndex:'status',width:100,render:value=><Tag color={value==='active'?'green':'default'}>{value==='active'?'启用':'停用'}</Tag>},
      {title:'操作',width:250,render:(_,item)=><Space><Button type="link" onClick={()=>openEdit(item)}>编辑授权</Button><Button type="link" onClick={()=>reset(item)}>重置密码</Button><Popconfirm title={'删除 '+item.email+'？'} description="账户及登录会话将立即删除" onConfirm={()=>remove(item)} disabled={item.id===user.id}><Button type="link" danger disabled={item.id===user.id}>删除</Button></Popconfirm></Space>}
    ]}/></Card>
    <Drawer title={editing?'编辑管理员授权':'新增管理员'} open={open} onClose={()=>setOpen(false)} width={560} destroyOnClose={false}>
      <Form form={form} layout="vertical" onFinish={save}>
        <Form.Item name="name" label="姓名" rules={[{required:true}]}><Input/></Form.Item>
        {!editing&&<Form.Item name="email" label="登录邮箱" rules={[{required:true,type:'email'}]}><Input/></Form.Item>}
        {!editing&&<Form.Item name="password" label="初始密码" rules={[{required:true,min:10}]}><Input.Password/></Form.Item>}
        {editing&&<Form.Item name="status" label="账户状态" rules={[{required:true}]}><Select options={[{value:'active',label:'启用'},{value:'disabled',label:'停用'}]} disabled={editing.id===user.id}/></Form.Item>}
        <Form.Item name="isSuperAdmin" label="最高管理员" valuePropName="checked"><Switch disabled={editing?.id===user.id} /></Form.Item>
        <Alert type="info" showIcon style={{marginBottom:16}} message={isSuper?'最高管理员可访问全部菜单，并可管理和删除其他管理员':'勾选普通管理员可以访问的侧边栏菜单；管理员账户仅最高管理员可访问'}/>
        <Form.Item name="sidebarPermissions" label="侧边栏访问权限" rules={[{type:'array',min:1,message:'请至少勾选一个菜单'}]}><Checkbox.Group options={adminPermissionOptions} disabled={Boolean(isSuper)} style={{display:'grid',gridTemplateColumns:'repeat(2,minmax(0,1fr))',gap:10}}/></Form.Item>
        <Button type="primary" htmlType="submit" loading={saving}>{editing?'保存授权':'创建账户'}</Button>
      </Form>
    </Drawer>
  </Space>;
}
function ReportApiKeys(){
  const [items,setItems]=useState([]),[loading,setLoading]=useState(true),[name,setName]=useState('账户日报查询');
  const load=async()=>{setLoading(true);try{setItems((await api('/api/admin/report-api-keys')).items||[])}catch(e){message.error(`日报 Key 加载失败：${e.message}`)}finally{setLoading(false)}};
  useEffect(()=>{load()},[]);
  const create=async()=>{try{const r=await api('/api/admin/report-api-keys',{method:'POST',body:JSON.stringify({name})});await navigator.clipboard?.writeText(r.key);Modal.success({title:'账户日报 API Key 已生成',content:<Space direction="vertical"><Text>完整 Key 只显示这一次，已尝试复制到剪贴板：</Text><Input value={r.key} readOnly addonAfter={<Button icon={<CopyOutlined/>} onClick={()=>navigator.clipboard.writeText(r.key)}>复制</Button>}/></Space>});load()}catch(e){message.error(e.message)}};
  const revoke=async id=>{try{await api(`/api/admin/report-api-keys/${id}/revoke`,{method:'POST'});message.success('Key 已撤销');load()}catch(e){message.error(e.message)}};
  return <Space direction="vertical" size={16} className="page-stack"><div className="page-heading"><div><Title level={2}>账户日报 API Key</Title><Text type="secondary">只读查询每日账户数据，不需要网页登录；Key 仅显示一次，请妥善保存。</Text></div></div><Card title="生成只读 Key"><Space><Input value={name} onChange={e=>setName(e.target.value)} placeholder="Key 名称" style={{width:260}}/><Button type="primary" icon={<KeyOutlined/>} onClick={create} disabled={!name.trim()}>生成 Key</Button></Space></Card><Card title="已生成的 Key"><Table loading={loading} rowKey="id" dataSource={items} columns={[{title:'名称',dataIndex:'name'},{title:'Key 前缀',dataIndex:'keyPrefix'},{title:'权限',dataIndex:'scope'},{title:'状态',dataIndex:'status',render:v=><Tag color={v==='active'?'green':'default'}>{v==='active'?'启用':'已撤销'}</Tag>},{title:'创建时间',dataIndex:'createdAt'},{title:'操作',render:(_,r)=>r.status==='active'&&<Popconfirm title="撤销后不可恢复，确认？" onConfirm={()=>revoke(r.id)}><Button danger type="link">撤销</Button></Popconfirm>}]}/></Card><Card title="调用方式"><pre>{`GET /api/public/account/revenue?start=2026-10-01&end=2026-10-21\nAuthorization: Bearer YOUR_REPORT_API_KEY`}</pre></Card></Space>;
}

function ApiDocs({ user }) {
  return <ChannelApiDocs user={user}/>;
}

function UpstreamAccountEditor({ gamAccounts }) {
  const [accounts, setAccounts] = useState([]);
  const [policy, setPolicy] = useState(null);
  const [savingShare, setSavingShare] = useState(false);
  const [savingAccount, setSavingAccount] = useState(false);
  const [editingUp, setEditingUp] = useState(null);
  const [shareForm] = Form.useForm();
  const [upForm] = Form.useForm();
  const load = async () => {
    const [accountData, current] = await Promise.all([
      api('/api/admin/upstream-accounts'),
      api('/api/admin/upstream-share'),
    ]);
    setAccounts(accountData.items || []);
    setPolicy(current);
    shareForm.setFieldsValue({
      sharePercent: current.sharePercent == null ? undefined : Number(current.sharePercent),
      effectiveFrom: dayjs(applicationTimeFormatter.format(new Date()).slice(0, 10)),
    });
  };
  useEffect(() => { load().catch(error => message.error(error.message)); }, []);
  const saveShare = values => {
    const effectiveFrom = values.effectiveFrom.format('YYYY-MM-DD');
    Modal.confirm({
      title:'更新所有上游账户的结算比例？',
      content:<Space direction="vertical"><span>{policy.accountCount} <span>个上游账户</span> · {values.sharePercent}%</span><span><span>报表生效日期</span> · {effectiveFrom}</span></Space>,
      onOk:async () => {
        setSavingShare(true);
        try {
          await api('/api/admin/upstream-share', { method:'PUT', body:JSON.stringify({ sharePercent:values.sharePercent, effectiveFrom }) });
        } catch (error) {
          message.error(error.message === 'invalid_upstream_share' ? '请输入有效比例，生效日期请选择今天或之后。' : error.message);
          throw error;
        } finally {
          setSavingShare(false);
        }
        message.success('统一结算比例已保存');
        void load().catch(error => message.error(error.message));
      },
    });
  };
  const saveUp = async values => {
    setSavingAccount(true);
    try {
      const path = '/api/admin/upstream-accounts' + (editingUp ? '/' + editingUp.id : '');
      await api(path, { method: editingUp ? 'PUT' : 'POST', body: JSON.stringify(values) });
      message.success('上游配置已保存');
      upForm.resetFields();
      setEditingUp(null);
      await load();
    } catch (error) {
      message.error(error.message);
    } finally {
      setSavingAccount(false);
    }
  };
  return <Space direction="vertical" size={16} className="page-stack">
    <Card size="small" title="统一上游结算比例">
      <p><Text type="secondary">适用于所有上游账户。按报表日期生效，包含当天，历史日期沿用原比例。</Text></p>
      {policy && <p><Text strong>当前比例</Text> · {policy.sharePercent != null ? policy.sharePercent + '%' : policy.accountCount ? '各账号比例不同' : '暂无上游账户'}</p>}
      {policy?.scheduledThrough && <p><Text type="secondary">已排期至</Text> {policy.scheduledThrough}</p>}
      <Form form={shareForm} layout="vertical" onFinish={saveShare} disabled={!policy?.accountCount || savingShare}>
        <Row gutter={12}>
          <Col xs={24} sm={12}><Form.Item name="sharePercent" label="上游结算比例（%）" rules={[{required:true}]}><InputNumber min={0} max={100} precision={2} style={{width:'100%'}}/></Form.Item></Col>
          <Col xs={24} sm={12}><Form.Item name="effectiveFrom" label="报表生效日期" rules={[{required:true}]}><DatePicker style={{width:'100%'}} disabledDate={date => date.format('YYYY-MM-DD') < applicationTimeFormatter.format(new Date()).slice(0, 10)}/></Form.Item></Col>
        </Row>
        <Button type="primary" htmlType="submit" loading={savingShare}>保存统一比例</Button>
      </Form>
    </Card>
    <Card size="small" title={editingUp?'编辑上游账户':'新增上游账户'}><Form form={upForm} layout="vertical" onFinish={saveUp} disabled={savingAccount}>
        <Form.Item name="gamAccountId" label="Google Ad Manager REST 账户" rules={[{required:true}]}><Select options={gamAccounts.map(x=>({value:x.id,label:x.name+'（'+x.networkCode+'）'}))}/></Form.Item>
        <Form.Item name="accountKey" label="上游账户标识" rules={[{required:true}]}><Input disabled={Boolean(editingUp)}/></Form.Item>
        <Form.Item name="name" label="账户名称" rules={[{required:true}]}><Input/></Form.Item>
        <Form.Item name="advertiser" label="广告主"><Input maxLength={200}/></Form.Item>
        <Form.Item name="bd" label="BD"><Input maxLength={200}/></Form.Item>
        <Space><Button type="primary" htmlType="submit" loading={savingAccount}>保存上游配置</Button>{editingUp&&<Button onClick={()=>{setEditingUp(null);upForm.resetFields()}}>取消编辑</Button>}</Space>
      </Form><Table size="small" rowKey="id" dataSource={accounts} numericKeys={['sharePercent']} columns={[
        {title:'账户',dataIndex:'name'},{title:'REST 账户',dataIndex:'gamAccountName'},
        {title:'广告主',dataIndex:'advertiser'},{title:'BD',dataIndex:'bd'},
        {title:'比例',dataIndex:'sharePercent',render:v=>v+'%'},
        {title:'操作',render:(_,r)=><Button type="link" disabled={savingAccount} onClick={()=>{setEditingUp(r);upForm.setFieldsValue(r)}}>编辑</Button>}
      ]}/></Card>
  </Space>;
}

function ChannelShareEditor({ channel, assignedDomains }) {
  const [accounts, setAccounts] = useState([]);
  const [rules, setRules] = useState([]);
  const [editing, setEditing] = useState(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  const selectedAccount = Form.useWatch('upstreamAccountId', form);
  const today = () => dayjs(applicationTimeFormatter.format(new Date()).slice(0, 10));
  const load = async signal => {
    setLoading(true);
    setLoadError('');
    try {
      const [accountsResult, rulesResult] = await Promise.all([
        api('/api/admin/upstream-accounts', { signal }),
        api('/api/admin/domain-share-rules?channelId=' + channel.id, { signal }),
      ]);
      if (signal?.aborted) return;
      setAccounts(accountsResult.items || []);
      setRules(rulesResult.items || []);
    } catch (error) {
      if (!signal?.aborted) setLoadError(error.message);
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  };
  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    return () => controller.abort();
  }, [channel.id]);
  const reset = () => {
    setEditing(null);
    form.resetFields();
    form.setFieldValue('effectiveFrom', today());
  };
  const edit = rule => {
    setEditing(rule);
    const effectiveDate = dayjs(rule.effectiveFrom);
    const date = effectiveDate.isAfter(today(), 'day') ? effectiveDate : today();
    form.setFieldsValue({ ...rule, effectiveFrom: date });
  };
  const save = async values => {
    setSaving(true);
    try {
      const path = '/api/admin/domain-share-rules' + (editing ? '/' + editing.id : '');
      await api(path, {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify({ ...values, channelId: channel.id, effectiveFrom: values.effectiveFrom.format('YYYY-MM-DD') }),
      });
      message.success('分成规则已保存');
      reset();
      await load();
    } catch (error) {
      const errors = {
        domain_share_rule_exists: '这个账号和域名在该日期已有规则，请编辑现有规则。',
        invalid_share_rule_revision: '请选择原规则生效日或之后的日期。',
      };
      message.error(errors[error.message] || error.message);
    } finally {
      setSaving(false);
    }
  };
  const network = accounts.find(account => account.id === selectedAccount)?.networkCode;
  const domains = [...new Set([
    ...assignedDomains.filter(site => !network || site.networkCode === network).map(site => site.domain),
    ...rules.filter(rule => rule.upstreamAccountId === selectedAccount && rule.domain).map(rule => rule.domain),
  ])].sort();

  return <Space direction="vertical" size={14} className="page-stack">
    <Alert showIcon type="info" message="按报表日期计算分成。所选日期（含当天）起使用新比例，之前的数据沿用旧比例。域名规则优先于账号规则，未设置时使用渠道默认比例。"/>
    {loadError && <Alert showIcon type="error" message={loadError} action={<Button onClick={() => void load()}>重试</Button>}/>}
    <Form form={form} layout="vertical" onFinish={save} initialValues={{ effectiveFrom: today() }} disabled={loading || Boolean(loadError) || saving}>
      <Form.Item name="upstreamAccountId" label="上游账户" rules={[{ required:true }]}>
        <Select disabled={Boolean(editing)} showSearch optionFilterProp="label" onChange={() => form.setFieldValue('domain', undefined)}
          options={accounts.map(account => ({ value:account.id, label:account.name + (account.networkCode ? ' · ' + account.networkCode : '') }))}/>
      </Form.Item>
      <Form.Item name="domain" label="下游域名（可选）">
        <Select disabled={Boolean(editing)} allowClear showSearch placeholder="不选择表示全部域名"
          options={domains.map(domain => ({ value:domain, label:domain }))}/>
      </Form.Item>
      <Row gutter={12}>
        <Col xs={24} sm={12}><Form.Item name="sharePercent" label="下游结算比例（%）" rules={[{ required:true }]}>
          <InputNumber min={0} max={100} precision={2} style={{ width:'100%' }}/>
        </Form.Item></Col>
        <Col xs={24} sm={12}><Form.Item name="effectiveFrom" label="生效日期" rules={[{ required:true }]}>
          <DatePicker style={{ width:'100%' }} disabledDate={date => Boolean(editing && date.isBefore(dayjs(editing.effectiveFrom), 'day'))}/>
        </Form.Item></Col>
      </Row>
      <Space>
        <Button type="primary" htmlType="submit" loading={saving}>{editing ? '保存比例变更' : '新增分成规则'}</Button>
        {editing && <Button onClick={reset}>取消编辑</Button>}
      </Space>
    </Form>
    <Table size="small" rowKey="id" loading={loading} dataSource={rules} pagination={{ pageSize:6, hideOnSinglePage:true }}
      numericKeys={['sharePercent']} columns={[
        { title:'上游账户', dataIndex:'upstreamAccountName', ellipsis:true },
        { title:'域名', dataIndex:'domain', ellipsis:true, render:value => value || '全部域名' },
        { title:'比例', dataIndex:'sharePercent', render:value => value + '%' },
        { title:'生效日期', dataIndex:'effectiveFrom' },
        { title:'操作', render:(_,rule) => <Button type="link" disabled={saving} onClick={() => edit(rule)}>调整比例</Button> },
      ]}/>
  </Space>;
}

export default function AdminPages({ view, user }) {
  if (view === 'channels') return <Channels key={user?.id || user?.email} user={user}/>;
  if (view === 'imports') return <DataImport/>;
  if (view === 'gam') return <GamAccounts/>;
  if (view === 'ad-units') return <AdUnitBuilder/>;
  if (view === 'admins') return <AdminUsers user={user}/>;
  if (view === 'report-keys') return <ReportApiKeys/>;
  return <ApiDocs user={user}/>;
}
