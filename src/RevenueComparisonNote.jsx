import React from 'react';
import { Typography } from 'antd';

export default function RevenueComparisonNote({ summary }) {
  if (!summary?.ledgerCount) return null;
  return <div className="recon-note">
    <Typography.Text strong>可比记录</Typography.Text> {summary.comparedCount} / {summary.ledgerCount}
    {' · '}<span>已有次日基准</span> {summary.baselineCount} / {summary.ledgerCount}
    <div>按 GAM 账号时区，次日基准取 T+1 最后一次成功拉取的值，次日结束前会更新。回退金额只加总较基准下降的部分，净变动包含回升。</div>
    {summary.comparedCount < summary.ledgerCount && <div>基准只汇总有次日记录的明细。缺少基准或后续复查的明细不计入回退和净变动，报表流水仍包含全部收入。</div>}
  </div>;
}
