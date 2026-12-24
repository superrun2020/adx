import React from 'react';
import { Table } from 'antd';
import useMobileLayout from './useMobileLayout.js';

function fitColumns(columns, mobile) {
  const weights = columns.map(column => {
    if (column.children) return 2;
    const width = Number.parseFloat(column.width);
    if (typeof column.width === 'string' && column.width.endsWith('%')) return width * 15;
    if (Number.isFinite(width)) return Math.max(width, 60);
    return column.align === 'right' ? 110 : 160;
  });
  const total = weights.reduce((sum, weight) => sum + weight, 0);
  return columns.map((column, index) => ({
    ...column,
    align: 'center',
    fixed: undefined,
    ellipsis: false,
    width: (weights[index] / total * 100) + '%',
    ...(column.children ? { children: fitColumns(column.children, mobile) } : mobile ? {
      render(value, record, rowIndex) {
        const label = column.title?.props?.hint ?? (column.title?.props?.onSort ? column.title.props.label : column.title);
        return <>
          <span className="mobile-cell-label">{label}</span>
          <div className="mobile-cell-value">{column.render ? column.render(value, record, rowIndex) : value}</div>
        </>;
      }
    } : {})
  }));
}

export default function FitTable({ columns = [], scroll, className = '', ...props }) {
  const mobile = useMobileLayout();
  const verticalScroll = !mobile && scroll?.y ? { y: scroll.y } : undefined;
  return <Table {...props} columns={fitColumns(columns, mobile)} scroll={verticalScroll}
    tableLayout="fixed" className={['fit-data-table', mobile && 'mobile-records', className].filter(Boolean).join(' ')}/>;
}
