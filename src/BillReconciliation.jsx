import {Hint,USD,ageLabel,clockText,originText,ledgerLabels} from './LedgerCells.jsx';
import {movement,ledgerTotal,formatUSD} from './ledgerAmounts.js';
import {finiteValue} from './formatAmounts.js';
import {sessionJson,records} from './sessionFetch.js';
import React, {useEffect,useState} from 'react';
import {Alert, Drawer, Button, Card, DatePicker, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Tag, Tooltip, Typography, message} from 'antd';
import Table from './FitTable.jsx';
import dayjs from 'dayjs';

const {Text} = Typography;
export function MonthTitle({title, month}) {
  return <Space wrap size={10}><span>{title}</span><Tag color="blue">{month}</Tag></Space>;
}

const precise = value => <USD value={value}/>;
export function rollbackCell(ledger) {
  return <USD signed value={movement(ledger).loss} empty={ledger?'待复查':'暂无快照'}/>;
}

function SnapshotDrawer({target,month,close}) {
  const [page,setPage]=useState(1);
  const [result,setResult]=useState(null);
  const [date,setDate]=useState(null);
  useEffect(()=>{
    const controller=new AbortController();
    const params=new URLSearchParams({month,snapshotNetwork:target.networkCode,page});
    if(date)params.set('statDate',date.format('YYYY-MM-DD'));
    if(target.domain) { params.set('domain',target.domain);params.set('channelId',target.channelId); }
    else params.set('account',target.account);
    setResult(null);
    sessionJson('/api/admin/billing/reconciliation?'+params,{signal:controller.signal,cache:'no-store'})
      .then(data=>{if(!controller.signal.aborted)setResult({rows:records(data.items),total:data.total});})
      .catch(()=>{if(!controller.signal.aborted)setResult({error:true});});
    return ()=>controller.abort();
  },[page,target,month,date]);
  const stamp=(day,time,id,origin,amount)=><>
    <div>{formatUSD(amount,false,true)}</div>
    <strong>{ageLabel(day)}</strong> · {originText(origin)}
    <div>{clockText(time)}</div><span className="ledger-sub">批次 #{id}</span>
  </>;
  return <Drawer open onClose={close} width="min(1320px, 96vw)" title={'快照记录 · '+month+' · '+target.networkCode}>
    <Space wrap style={{marginBottom:14}}>
      <DatePicker placeholder="筛选数据日" value={date} defaultPickerValue={dayjs(month+'-01')}
        disabledDate={d=>d.format('YYYY-MM')!==month} onChange={day=>{setDate(day);setPage(1);}}/>
      <Text type="secondary">各节点取账号当地当天最后一次成功快照，缺失留空。较 T+1 仅比较有效快照，关账后观测不改原账。</Text>
    </Space>
    {result?.error?<Alert type="error" message="快照读取失败，请重新打开"/>:
      <Table rowKey="rowId" className="bill-table bill-checkpoints"
        size="small" loading={!result} dataSource={result?.rows||[]}
        pagination={{current:page,pageSize:40,showSizeChanger:false,total:result?.total||0,onChange:setPage}}
        columns={[
          {title:'数据日',dataIndex:'statDate',width:108},
          {title:'域名',dataIndex:'domain',width:200,render:value=><Text ellipsis={{tooltip:true}} className="bill-inline">{value||'未识别域名'}</Text>},
          {title:'渠道',dataIndex:'channel',width:92,render:value=><Text ellipsis={{tooltip:true}} className="bill-inline">{value||'待分配'}</Text>},
          {title:'首次留存',width:100,render:(_,r)=><Tooltip title={stamp(r.firstDay,r.pulledAt,r.batchId,r.origin,r.firstAmount)}>
            <span tabIndex={0} className="bill-inline">{formatUSD(r.firstAmount)}</span></Tooltip>},
          ...[1,3,7,15,30].map(day=>({title:'T+'+day,dataIndex:'day'+day,width:90,render:precise})),
          {title:'有效流水',width:105,render:(_,r)=><Tooltip title={stamp(r.currentDay,r.currentAt,r.currentBatchId,r.currentOrigin,r.currentAmount)}>
            <strong tabIndex={0} className="bill-inline">{formatUSD(r.currentAmount)}</strong></Tooltip>},
          {title:'较 T+1',width:104,render:(_,r)=><USD signed value={r.changeFromDay1} empty={r.day1==null?'缺少基准':'待复查'}/>},
          {title:'最近观测',width:104,render:(_,r)=><Tooltip title={r.observedDate?.slice(0,10)+' · '+formatUSD(r.observedAmount,false,true)}>
            <span tabIndex={0} className="bill-inline">{formatUSD(r.observedAmount)}</span></Tooltip>},
        ]}/>}
  </Drawer>;
}

export function BillBasis({row,month}) {
  const [open,setOpen]=useState(false);
  const ledger=row.ledger||row;
  if(!ledger.days)return <span className="ledger-empty">暂无快照</span>;
  return <>
    <Tooltip title="查看快照记录"><button className="baseline-link" type="button" onClick={()=>setOpen(true)}>
      <span>查看快照</span> · {ageLabel(ledger.firstDayMin,ledger.firstDayMax)}
    </button></Tooltip>
    <span className="ledger-sub">{originText(ledger.baselineOrigins)}</span>
    {open && <SnapshotDrawer target={row} month={month} close={()=>setOpen(false)}/>}
  </>;
}

export function LedgerValue({ledger,field}) {
  const value=movement(ledger)[field];
  return <USD value={value} strong={field==='current'} signed={['gain','loss','net'].includes(field)}
    empty={!ledger?'暂无快照':ledger.days===ledger.baselineOnly?'待复查':'待核对'}/>;
}

function Rules({close}) {
  return <Drawer open title="数据来源与结算口径" onClose={close} width={520}>
    <div className="ledger-rule"><strong>日表快照</strong>
      GAM REST v1 · AD_EXCHANGE_REVENUE · USD
      <div>账单中心按数据日、账号、域名和渠道取首次留存值。T+0 为当天，T+1 为次日。历史回填和迁移基准无法还原更早的变化。</div>
      <div>数据报告按账号当地 T+1 最后一次成功抓取的快照对比，导入数据取首次导入值。缺少基准的流水不计作回升。</div>
    </div>
    <div className="ledger-rule"><strong>快照变动</strong>
      每条明细先与期初比较，再分别加总增加和减少的部分。扣减已带负号，期初加回升再加扣减等于当前流水。仅有一次记录的明细待复查。合计先汇总再四舍五入。
    </div>
    <div className="ledger-rule"><strong>账单与付款</strong>
      月末满两天后自动拉取 GAM 月报。日表与月账单的差额不等于回退。结算按付款单收入减当月核减，再按各数据日的有效比例分配，不重复扣日表回退。已关账月份保留锁定值。
    </div>
    <div className="ledger-rule"><strong>汇率</strong>
      印尼盾按月末可用的最近一期 ECB 参考汇率折算为美元。具体汇率和日期见账户结算汇总。下发时的美元金额以保存的记录为准。
    </div>
  </Drawer>;
}

export function AccountLedger({data,month,period,bills,loadError}) {
  const [rules,setRules]=useState(false);
  const accounts=data.accounts||[];
  const total=ledgerTotal(accounts);
  const billByNetwork=new Map(bills.map(b=>[b.networkCode,b]));
  const duplicateNetworks=new Set(accounts.filter((row,i)=>accounts.findIndex(other=>other.networkCode===row.networkCode)!==i).map(r=>r.networkCode));
  const gap=r=>{
    if(duplicateNetworks.has(r.networkCode))return null;
    const bill=billByNetwork.get(r.networkCode);
    const gross=finiteValue(bill?.grossUsd), current=finiteValue(r.current);
    return gross==null||current==null?null:Math.round((current-gross)*1e9)/1e9;
  };
  const gaps=accounts.map(gap);
  const gapTotal=gaps.every(v=>v!=null) && new Set(accounts.map(r=>r.networkCode)).size===accounts.length && accounts.length===bills.length
    ?Math.round(gaps.reduce((a,b)=>a+b,0)*1e9)/1e9:null;
  return <Card title={<MonthTitle title="GAM 流水回退" month={month}/>}
    extra={<Button type="link" onClick={()=>setRules(true)}>数据来源与结算口径</Button>}>
    <Table className="bill-table ledger-overview" rowKey={r=>r.total?'sum':'acct-'+r.account}
      rowClassName={r=>r.total?'ledger-total':''} dataSource={total?[...accounts,total]:[]} pagination={false}
      locale={{emptyText:'本月暂无日表快照'}} columns={[
      {title:'GAM 账户',width:126,render:(_,r)=>r.total?'合计':r.networkCode},
      {title:<Hint label="对比口径" field="basis"/>,width:142,render:(_,r)=>r.total?accounts.length+' 个账号':<BillBasis row={r} month={period}/>},
      ...['first','gain','loss','net','current'].map(key=>({key,title:<Hint label={ledgerLabels[key]} field={key}/>,width:126,
        render:(_,r)=><LedgerValue ledger={r} field={key}/>})),
      {title:<Hint field="gap" label={ledgerLabels.gap}/>,width:138,render:(_,r)=>
        <USD signed value={loadError?null:r.total?gapTotal:gap(r)} empty={loadError?'读取失败':r.total && bills.length?'待齐账':billByNetwork.has(r.networkCode)?'待核对':'待出账'}/>},
      ...(data.locked?[{title:'关账后变动',width:120,render:(_,r)=><USD signed value={r.observed==null?null:Number(r.observed)-Number(r.current)}/> }]:[]),
      {title:'可比记录',width:112,render:(_,r)=><>
        {Number(r.days)-Number(r.baselineOnly)} / {r.days}
        {Number(r.baselineOnly)>0 && <span className="ledger-sub">{Number(r.days)===Number(r.baselineOnly)?'仅有基准':'部分可比'}</span>}
      </>}
    ]}/>
    <p className="ledger-note">此表对比首次留存和有效流水。点击“查看快照”按数据日核对 T+1、T+3、T+7、T+15 和 T+30。月结核减以付款单为准。</p>
    {rules && <Rules close={()=>setRules(false)}/>}
  </Card>;
}

export function ReconciliationControls({data, month, label, details, complete, submit}) {
  const [open,setOpen]=useState(false);
  const [saving,setSaving]=useState(false);
  const [form]=Form.useForm();
  const lines=details.filter(r=>r.channelId>0 && Number(r.siteGross)>0);
  const save=async values=>{
    setSaving(true);
    try {
      await submit(values);
      setOpen(false);
      form.resetFields();
      message.success('已保存');
    } catch(error) {
      const errors={duplicate_reference:'凭证号已使用',apply_month_locked:'入账月份已关账',adjustment_exceeds_source:'累计扣减超过原账金额',deduction_must_be_negative:'扣减金额必须为负数',bill_statement_required:'待补录付款单',invalid_close_month:'仅可关闭已结束的账期'};
      message.error(errors[error.message] || error.message);
    } finally {setSaving(false);}
  };
  const adjust=({line,applyMonth,...values})=>{
    const {billId,channelId,domain}=lines[line];
    return save({...values,action:'adjust',billId,channelId,domain,applyMonth:applyMonth.format('YYYY-MM')});
  };
  return <Card title={<MonthTitle title="回退告警与跨月调账" month={label}/>}>
    <Space wrap size={[18,12]}>
      <Form layout="inline" key={data.threshold} initialValues={{threshold:Number(data.threshold)}} onFinish={v=>save({...v,action:'threshold'})}>
        <Form.Item name="threshold" label="渠道日流水下降超过" rules={[{required:true}]}><InputNumber min={0} max={100} precision={4} suffix="%"/></Form.Item>
        <Button htmlType="submit" loading={saving}>保存全局阈值</Button>
      </Form>
      {data.locked?<><Tag color="blue">已关账</Tag><Button onClick={()=>setOpen(true)} disabled={!lines.length}>新增跨月调整</Button></>:
        <Popconfirm title={<MonthTitle title="确认关账" month={label}/>} description="关账后原账金额冻结，后续变动只能跨月调整。" onConfirm={()=>save({action:'close'})}>
          <Button disabled={!complete || saving || month>=dayjs().format('YYYY-MM')}>关账</Button>
        </Popconfirm>}
    </Space>
    <div className="recon-note">首次下发会锁定整月。调整单只计入入账月份，未核实的关账后变动不会自动扣款。</div>
    {data.alerts?.length>0 && <Table className="bill-table" rowKey="id" dataSource={data.alerts} pagination={{pageSize:5,hideOnSinglePage:true}} columns={[
      {title:'数据日',dataIndex:'statDate'},{title:'渠道',dataIndex:'channel'},{title:'批次',dataIndex:'batchId'},
      {title:'上次流水',dataIndex:'previousRevenue',align:'right',render:precise},{title:'本次流水',dataIndex:'currentRevenue',align:'right',render:precise},
      {title:'下降比例',align:'right',render:(_,r)=><Tag color="red">{((1-Number(r.currentRevenue)/Number(r.previousRevenue))*100).toFixed(2)}% &gt; {Number(r.thresholdPercent)}%</Tag>}
    ]}/>}
    {data.entries?.length>0 && <Table className="bill-table" rowKey="id" dataSource={data.entries} pagination={{pageSize:5,hideOnSinglePage:true}} columns={[
      {title:'原账月 → 入账月',render:(_,r)=><>{r.originalMonth} → <Text strong={r.applyMonth===month}>{r.applyMonth}</Text></>},
      {title:'渠道 / 域名',render:(_,r)=><>{r.channel}<br/>{r.domain}<br/>{r.account}</>},
      {title:'类型 / 凭证号',render:(_,r)=><>{r.adjustmentType}<br/>{r.referenceNo}</>},
      ...[['流水变动','rawDiff'],['上游变动','upstreamDiff'],['渠道变动','channelDiff']].map(([title,dataIndex])=>({title,dataIndex,align:'right',render:precise})),
      {title:'备注',dataIndex:'remark'}
    ]}/>}
    <Modal title={<MonthTitle title="新增跨月调整" month={label}/>} open={open} onCancel={()=>setOpen(false)} onOk={()=>form.submit()} confirmLoading={saving} okText="确认入账" cancelText="取消">
      <Form form={form} layout="vertical" onFinish={adjust} initialValues={{adjustmentType:'日常清洗'}}>
        <Form.Item label="原账域名" name="line" rules={[{required:true}]}>
          <Select showSearch optionFilterProp="label" options={lines.map((r,value)=>({value,label:[r.networkCode,r.channelName,r.domain].join(' · ')}))}/>
        </Form.Item>
        <Form.Item label="入账月份" name="applyMonth" rules={[{required:true}]}><DatePicker picker="month" disabledDate={d=>d.format('YYYY-MM')<=month}/></Form.Item>
        <Form.Item label="调整类型" name="adjustmentType"><Select options={['日常清洗','月结回扣','坏账','手动调账'].map(value=>({value,label:value}))}/></Form.Item>
        <Form.Item label="流水变动（USD，扣减填负数）" name="rawDiff" rules={[{required:true,pattern:/^-?\d{1,12}(\.\d{1,6})?$/}]}><Input/></Form.Item>
        <Form.Item label="唯一凭证号" name="referenceNo" rules={[{required:true,whitespace:true}]}><Input maxLength={160}/></Form.Item>
        <Form.Item label="备注" name="remark" rules={[{required:true,whitespace:true}]}><Input.TextArea maxLength={1000} rows={2}/></Form.Item>
      </Form>
    </Modal>
  </Card>;
}
