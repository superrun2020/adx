import React,{useEffect,useState,useRef} from 'react';
import {Alert,Button,Drawer,Empty,Input,Modal,Popconfirm,Segmented,Space,Spin,Tag,Typography,message} from 'antd';
import {DownloadOutlined,FileTextOutlined,MailOutlined,ReloadOutlined,SendOutlined} from '@ant-design/icons';
import {sessionFetch} from './sessionFetch.js';
import './channelMail.css';

const errors={channel_inactive:'该渠道已停用',mail_read_failed:'暂时无法读取邮箱，请稍后刷新',invalid_channel_email:'请先核对渠道邮箱',mail_busy:'邮箱正在处理其他请求，请稍后再试',
  channel_email_changed:'邮箱已变更，请重新打开渠道管理核对',smtp_not_confirmed:'未确认发送结果，请核对后再试',mail_unavailable:'平台邮箱尚未配置',invalid_message:'请核对主题和正文'};
const stamp=value=>value?new Date(value).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}):'—';

function ChannelInvoices({channelId,refresh}){
  const [items,setItems]=useState(null);
  const [failed,setFailed]=useState(false);
  const [expanded,setExpanded]=useState(false);
  const base='/api/admin/billing/channels/'+channelId;
  useEffect(()=>{
    const controller=new AbortController();
    let loading=false;
    async function load(){
      if(document.hidden||loading||controller.signal.aborted)return;
      loading=true;
      try{
        const response=await sessionFetch(base+'/invoices',{credentials:'include',cache:'no-store',signal:controller.signal});
        if(!response.ok)throw Error();
        const data=await response.json();
        if(!data.ok||!Array.isArray(data.items))throw Error();
        if(!controller.signal.aborted){setItems(data.items);setFailed(false);}
      }catch{
        if(!controller.signal.aborted){setItems(null);setFailed(true);}
      }finally{loading=false;}
    }
    void load();
    const timer=setInterval(load,20000);
    document.addEventListener('visibilitychange',load);
    return ()=>{controller.abort();clearInterval(timer);document.removeEventListener('visibilitychange',load);};
  },[base,refresh]);
  return <section className="mail-invoices" aria-label="渠道发票">
    <div className="mail-invoice-heading">
      <Space size={6}><FileTextOutlined/><strong>渠道发票</strong>{items?.length>0&&<Tag>{items.length}</Tag>}</Space>
      {items?.length>1&&<Button type="link" size="small" aria-expanded={expanded} onClick={()=>setExpanded(!expanded)}>
        {expanded?'收起历史发票':'查看历史发票'}
      </Button>}
      {failed?<Typography.Text type="danger">发票读取失败，请刷新</Typography.Text>:
        !items?<Spin size="small"/>:!items.length?<Typography.Text type="secondary">该渠道尚未上传发票</Typography.Text>:null}
    </div>
    {items?.slice(0,expanded?items.length:1).map(item=>{
      const paid=item.status==='paid';
      const uploadedAt=item.uploadedAt.replace(' ','T').replace(/^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d+)?)$/,'$1Z');
      return <div className="mail-invoice-row" key={item.month}>
        <div className="mail-invoice-info">
          <Space wrap size={6}><strong>{item.month}</strong><Tag color={paid?'green':'orange'}>{paid?'已付款':'待付款'}</Tag></Space>
          <span dir="auto">{item.fileName}</span>
          <time dateTime={uploadedAt}><span>上传时间（北京时间）</span> {stamp(uploadedAt)}</time>
        </div>
        <Button icon={<DownloadOutlined/>} href={base+'/files/invoice?month='+encodeURIComponent(item.month)} target="_blank" rel="noopener noreferrer">下载发票</Button>
      </div>;
    })}
  </section>;
}

export default function ChannelMail({channel,onClose,canViewBills}){
  const [folder,setFolder]=useState('inbox'),[before,setBefore]=useState([]),[box,setBox]=useState(null);
  const [detail,setDetail]=useState(null),[error,setError]=useState(''),[busy,setBusy]=useState(false);
  const [draft,setDraft]=useState(null),[sending,setSending]=useState(false),[refresh,setRefresh]=useState(0);
  const [updated,setUpdated]=useState(null);
  const reading=useRef(null);
  const path='/api/admin/channels/'+channel.id+'/mail';
  const reload=()=>setRefresh(n=>n+1);
  async function request(query,options={}){
    const response=await sessionFetch(path+query,{credentials:'include',cache:'no-store',...options});
    const body=await response.json();
    if(!response.ok||!body.ok)throw Error(errors[body.error]||'邮件请求失败');
    if(body.peer&&body.peer.toLowerCase()!==channel.email.trim().toLowerCase())throw Error(errors.channel_email_changed);
    return body;
  }
  useEffect(()=>{
    const controller=new AbortController();
    let loading=false;
    async function load(){
      if(loading||controller.signal.aborted)return;
      loading=true;
      setBusy(true);
      try{
        const result=await request('?folder='+folder+(before.length?'&before='+before.at(-1):''),{signal:controller.signal});
        if(!controller.signal.aborted){setBox(result);setUpdated(new Date());setError('');}
      }catch(e){if(!controller.signal.aborted)setError(e.message);}
      finally{loading=false;if(!controller.signal.aborted)setBusy(false);}
    }
    void load();
    const tick=()=>{if(!document.hidden&&!before.length)void load();};
    const timer=setInterval(tick,20000);
    document.addEventListener('visibilitychange',tick);
    return ()=>{controller.abort();clearInterval(timer);document.removeEventListener('visibilitychange',tick);};
  },[folder,before,refresh]);
  useEffect(()=>()=>reading.current?.abort(),[]);
  const read=async row=>{
    reading.current?.abort();
    const controller=reading.current=new AbortController();
    setDetail({...row,loading:true});
    try{
      const data=await request('?folder='+folder+'&uid='+row.uid,{signal:controller.signal});
      if(!controller.signal.aborted)setDetail(data.items[0]||{...row,error:'该邮件已移除或无法查看'});
    }catch(e){if(!controller.signal.aborted)setDetail({...row,error:e.message});}
  };
  const change=(next,history=[])=>{reading.current?.abort();setDetail(null);setFolder(next);setBox(null);setBefore(history);setUpdated(null);setError('');};
  const compose=(row)=>setDraft({subject:row?'Re: '+row.subject.replace(/^(Re:\s*)+/i,'').slice(0,176):'',body:'',inReplyTo:row?.messageId||''});
  const send=async()=>{
    if(sending)return;
    setSending(true);
    try{
      const result=await request('',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({...draft,expectedEmail:channel.email.trim()})});
      setDraft(null);change('sent');
      if(result.copySaved)message.success('邮件已提交至发件服务器');
      else message.warning('邮件已发出，但保存副本失败，请勿重复发送');
    }catch(e){message.error(Object.values(errors).includes(e.message)?e.message:errors.smtp_not_confirmed);}
    finally{setSending(false);}
  };
  const close=()=>{if(!sending){if(draft&&(draft.subject||draft.body))Modal.confirm({title:'放弃当前草稿？',onOk:onClose});else onClose();}};
  return <Drawer open onClose={close} size={720} title={<Space><MailOutlined/>渠道邮件</Space>} className="channel-mail">
    <div className="mail-contact"><strong>{channel.name}</strong><Typography.Text copyable>{channel.email}</Typography.Text>
      {box?.sender&&<span>平台邮箱　{box.sender}</span>}</div>
    {canViewBills&&<ChannelInvoices key={channel.id} channelId={channel.id} refresh={refresh}/>}
    <div className="mail-actions">
      <Segmented value={folder} options={[{value:'inbox',label:'收件箱'},{value:'sent',label:'已发送'}]} onChange={v=>change(v)}/>
      <Space><Button onClick={reload} icon={<ReloadOutlined/>} loading={busy}>刷新</Button>
        <Button type="primary" disabled={!!draft||channel.status!=='active'} onClick={()=>compose()} icon={<SendOutlined/>}>写邮件</Button></Space>
    </div>
    {draft&&<div className="mail-compose">
      <Typography.Text>收件人　{channel.email}</Typography.Text>
      <Input aria-label="主题" placeholder="主题" maxLength={180} value={draft.subject} disabled={sending} onChange={e=>setDraft({...draft,subject:e.target.value})}/>
      <Input.TextArea aria-label="正文" placeholder="输入邮件正文" autoSize={{minRows:6,maxRows:14}} maxLength={20000} value={draft.body} disabled={sending} onChange={e=>setDraft({...draft,body:e.target.value})}/>
      <Space><Popconfirm title="确认发送邮件？" description={channel.email} onConfirm={send} okText="发送" cancelText="取消">
        <Button type="primary" loading={sending} disabled={!draft.subject.trim()||!draft.body.trim()}>发送</Button></Popconfirm>
        <Button disabled={sending} onClick={()=>setDraft(null)}>取消</Button></Space>
    </div>}
    {error&&<Alert type="warning" showIcon message={error}/>}
    {updated&&<Typography.Text type="secondary">北京时间 {stamp(updated)} 更新{!before.length?'，每 20 秒自动刷新':''}</Typography.Text>}
    {detail?<article className="mail-reader">
      <Space><Button onClick={()=>{reading.current?.abort();setDetail(null);}}>返回列表</Button>
        {!draft&&!detail.loading&&!detail.error&&folder==='inbox'&&channel.status==='active'&&<Button type="primary" onClick={()=>compose(detail)}>回复</Button>}</Space>
      <h3>{detail.subject||'无主题'}</h3><time>{stamp(detail.date)}</time>
      {detail.loading?<Spin/>:detail.error?<Alert type="error" message={detail.error}/>:<><div className="mail-text">{detail.body||'无可显示的正文'}</div>
        {detail.truncated&&<Alert type="info" message="仅显示部分正文，请在原邮箱查看完整邮件"/>}</>}
    </article>:<>
      {!box&&busy&&<div className="mail-loading"><Spin/></div>}
      {box?.items?.length===0&&<Empty description="暂无往来邮件"/>}
      {box?.items?.map(row=><button key={row.uid} type="button" className="mail-subject" onClick={()=>read(row)}>
        <strong>{row.subject||'无主题'}</strong><time>{stamp(row.date)}</time></button>)}
      {(before.length>0||box?.before>0)&&<Space>
        <Button disabled={!before.length||busy} onClick={()=>change(folder,before.slice(0,-1))}>上一页</Button>
        <Button disabled={!box?.before||busy} onClick={()=>change(folder,[...before,box.before])}>下一页</Button>
      </Space>}
    </>}
  </Drawer>;
}
