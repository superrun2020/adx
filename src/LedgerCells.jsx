import React from 'react';
import {Tooltip} from 'antd';
import {QuestionCircleOutlined} from '@ant-design/icons';
import {finiteValue} from './formatAmounts.js';
import {formatUSD} from './ledgerAmounts.js';
import {monitorTime} from './monitorTime.js';
import './ledgerCells.css';

export const ledgerLabels={first:'期初快照流水',gain:'回升/补录金额',loss:'快照回退',net:'较期初净变动',current:'当前最新流水',gap:'预估与账单差额'};
const hints={
  first:'每个数据日、账号、域名和渠道首次留存的预估金额之和。',
  gain:'只加总高于期初快照的可比明细，包含回升和补录。',
  loss:'只加总低于期初快照的可比明细，扣减显示为负数。',
  net:'回升与扣减相加后的净结果，红色表示下降，绿色表示上升。',
  current:'期初快照加净变动，已关账月份取锁定值。不是最终结算金额。',
  gap:'日表预估流水减去 GAM 月账单流水（USD），差额不等于月结核减。',
  basis:'T 是账号当地的数据日。点击查看各数据日的快照时间、来源和批次。',
};
export function Hint({label,field,report=false,baseline=1}) {
  const tip=report && field==='first'?'GAM 取账号当地 T+'+baseline+' 最后一次成功抓取的预估金额，导入数据取首次导入值。':
    report && field==='current'?'可比明细按期初快照加净变动计算，另含未参与对比的金额。已关账部分取锁定值。':hints[field];
  return <span className="ledger-heading">{label}{tip && <Tooltip title={tip} trigger={['hover','focus','click']}>
    <button type="button" className="ledger-help" aria-label={label+'说明'}><QuestionCircleOutlined/></button>
  </Tooltip>}</span>;
}
export function USD({value,signed=false,empty='—',strong=false}) {
  const n=finiteValue(value);
  if(n==null)return <span className="ledger-empty">{empty}</span>;
  const tone=signed && n!==0?(n<0?' loss':' gain'):'';
  return <Tooltip title={formatUSD(n,signed,true)} trigger={['hover','focus','click']}>
    <span className={'ledger-money'+tone+(strong?' strong':'')} tabIndex={0}>{formatUSD(n,signed)}</span>
  </Tooltip>;
}
export const origins={gam:'GAM 自动抓取',history:'历史快照回填',baseline:'迁移基准',import:'报表导入'};
export const originText=value=>String(value||'').split(',').map(key=>origins[key]||'来源未知').join('、');
export const clockText=value=>monitorTime(value,'Asia/Shanghai').text;
export function ageLabel(min,max=min) {
  if(min==null || max==null)return '时间未知';
  const t=n=>'T'+(Number(n)>=0?'+':'')+n;
  return Number(min)===Number(max)?t(min):t(min)+'～'+t(max);
}

export function ReportBasis({row,admin}) {
  const {firstAtMin,firstAtMax,firstBatchMin,firstBatchMax,baselineOrigins}=row;
  const mixed=baselineOrigins?.includes('import');
  const label=row.firstRevenue==null?'缺少基准':mixed?(baselineOrigins==='import'?'首次导入':'混合基准'):'T+'+(row.baselineDay||1);
  const comparison=row.firstRevenue==null?'缺少基准':row.rollbackRevenue==null?'待复查':
    row.baselineIncomplete||Number(row.baselineOnly)>0?'部分可比':'';
  const info=<div className="snapshot-tip">
    {comparison && <div>{comparison}</div>}
    <div>{row.comparedCount} / {row.ledgerCount} 条可比</div>
    {admin && baselineOrigins && <div>{originText(baselineOrigins)}</div>}
    {admin && firstAtMin && <div>期初时间（北京时间） {clockText(firstAtMin)}{firstAtMax!==firstAtMin?' ～ '+clockText(firstAtMax):''}</div>}
    {admin && firstBatchMin!=null && <div>{firstBatchMin===firstBatchMax?'批次 #'+firstBatchMin:'多批次，按日期、账号和域名细分查看'}</div>}
    {admin && row.currentDayMin!=null && <div>当前快照 {ageLabel(row.currentDayMin,row.currentDayMax)}</div>}
    {row.uncomparedAmount!=null && <div>未参与对比 {formatUSD(row.uncomparedAmount,true,true)}</div>}
  </div>;
  return <Tooltip title={info} trigger={['hover','focus','click']}><button type="button" className="baseline-link">{label}</button></Tooltip>;
}
