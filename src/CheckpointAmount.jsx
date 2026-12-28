import React from 'react';
import { Tooltip, Typography } from 'antd';
import { finiteValue } from './formatAmounts.js';

const { Text } = Typography;
const exact = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 9 });
const compact = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 4 });
export default function amount(input, signed = false, full = false) {
  const value = finiteValue(input);
  if (value == null) return <Text type="secondary">—</Text>;
  const style = signed && value !== 0 ? { color: value < 0 ? '#c63239' : '#137c56', fontWeight: 600 } : {};
  const prefix = value < 0 ? '−$' : signed && value > 0 ? '+$' : '$';
  const abs = Math.abs(value);
  return <Tooltip title={prefix + exact.format(abs)} trigger={['hover','focus','click']}>
    <span style={{ ...style, fontVariantNumeric: 'tabular-nums' }}>
    {prefix}{(full || abs < 0.0001 ? exact : compact).format(abs)}
    </span>
  </Tooltip>;
}
