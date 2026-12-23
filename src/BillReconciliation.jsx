import React, {useState} from 'react';
import {Button, Card, DatePicker, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Tag, Typography, message} from 'antd';
import Table from './FitTable.jsx';
import dayjs from 'dayjs';

const {Text} = Typography;
export function MonthTitle({title, month}) {
  return <Space wrap size={10}><span>{title}</span><Tag color="blue">{month}</Tag></Space>;
}

const precise = value => value == null ? '—' : '$' + Number(value).toLocaleString('en-US',{minimumFractionDigits:2,maximumFractionDigits:6});
export function rollbackCell(ledger) {
  if (!ledger || Number(ledger.days) === Number(ledger.baselineOnly)) return '—';
  return <Text strong type={Number(ledger.rollback)>0?'danger':undefined}>{precise(ledger.rollback)}</Text>;
}

export function AccountLedger({data, month, bills}) {
  return <Card title={<MonthTitle title="GAM 流水回退" month={month}/>}>
    <Table className="bill-table" rowKey="account" dataSource={data.accounts || []} pagination={false} columns={[
      {title:'GAM 账户',dataIndex:'networkCode'},
      {title:'首次流水',align:'right',render:(_,r)=>precise(r.first)},
      {title:'回退金额',align:'right',render:(_,r)=>rollbackCell(r)},
      {title:'净变动',align:'right',render:(_,r)=>Number(r.days)===Number(r.baselineOnly)?'—':precise(Number(r.current)-Number(r.first))},
      {title:'回退后原始流水',align:'right',render:(_,r)=><Text strong>{precise(r.current)}</Text>},
      {title:'日表减账单流水',align:'right',render:(_,r)=>{
        const bill=bills.find(b=>b.networkCode===r.networkCode);
        if(!bill)return '—';
        const diff=(Math.round(Number(r.current)*100)-Math.round(Number(bill.grossUsd)*100))/100;
        return <Text type={diff?'warning':undefined}>{precise(diff)}</Text>;
      }},
      ...(data.locked?[{title:'关账后变动',align:'right',render:(_,r)=>precise(Number(r.observed)-Number(r.current))}]:[]),
      {title:'可比记录',align:'right',render:(_,r)=><Space wrap size={4}>
        {Number(r.baselineOnly)>0 && <Tag color="orange">{Number(r.days)===Number(r.baselineOnly)?'仅有基准':'部分可比'}</Tag>}
        {Number(r.days)-Number(r.baselineOnly)} / {r.days}
      </Space>}
    ]}/>
    <div className="recon-note">金额单位为 USD。按数据日、账号、渠道和域名累计较首次快照减少的金额，净变动包含回升。仅有基准的记录无法还原更早的回退。</div>
    <details className="recon-note"><summary>数据来源与结算口径</summary>
      <code>GAM REST v1 · POST networks/…/reports/…:run → GET networks/…/reports/…/results/…:fetchRows · AD_EXCHANGE_REVENUE</code>
      <div>付款单收入取自 Google 月度付款明细。日表与月报的差额不计作回退。月结按付款单收入减全月核减，回退后的流水用于分配权重，不再重复扣款。</div>
    </details>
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
