import React, { useEffect, useState } from 'react';
import { Alert, Drawer, Input, Space, Typography } from 'antd';
import Table from './FitTable.jsx';
import {sessionJson, records} from './sessionFetch.js';
import {finiteValue} from './formatAmounts.js';
import {USD} from './LedgerCells.jsx';

export default function BillSource({bill, close}) {
  const [result,setResult] = useState(null);
  const [keyword,setKeyword] = useState('');
  const [page,setPage] = useState(1);
  useEffect(()=>{
    const controller = new AbortController();
    const {signal} = controller;
    sessionJson('/api/admin/billing/'+bill.id+'/source?month='+bill.month,{signal,cache:'no-store'})
      .then(data=>{
        if(signal.aborted)return;
        if(data.month!==bill.month || data.networkCode!==bill.networkCode ||
          finiteValue(data.totalUsd)==null || !Array.isArray(data.items) ||
          records(data.items).some(row=>typeof row.domain!=='string'||finiteValue(row.revenue)==null))throw Error();
        setResult(data);
      }).catch(()=>{if(!signal.aborted)setResult({error:true});});
    return ()=>controller.abort();
  },[bill.id,bill.month,bill.networkCode]);
  const rows = (result?.items||[]).filter(row=>row.domain.toLowerCase().includes(keyword.trim().toLowerCase()));
  return <Drawer open title={<Space wrap><span>GAM 月报原始快照</span>{bill.networkCode} · {bill.month}</Space>} width={680} onClose={close}>
    {result?.error?<Alert showIcon type="error" message="月报快照读取失败，请重新打开"/>:
      <Space direction="vertical" size={14} style={{width:'100%'}}>
        <Typography.Text type="secondary">按原始月报的非零收入记录汇总，包含未分配域名。后续复查、月结核减及渠道分成均未计入。</Typography.Text>
        <Space wrap size="large"><span>月报合计 <USD strong value={result?.totalUsd}/></span><span>账单流水 <USD value={bill.grossUsd}/></span></Space>
        <Input.Search allowClear placeholder="搜索域名" value={keyword} onChange={e=>{setKeyword(e.target.value);setPage(1);}}/>
        <Table rowKey={row=>row.domain||'__unknown'} size="small" loading={!result} dataSource={rows}
          pagination={{current:page,onChange:setPage,pageSize:20,showSizeChanger:false}}
          columns={[{title:'域名',dataIndex:'domain',width:300,render:value=>value||'未识别域名'},
            {title:'月报收入（USD）',dataIndex:'revenue',render:value=><USD value={value}/>}]}/>
      </Space>}
  </Drawer>;
}
