import React, { useEffect, useId, useRef, useState } from 'react';
import { finiteValue } from './formatAmounts.js';
import useLocale from './useLocale.js';

const dayMilliseconds = 86400000;

export default function RevenueChart({ data, start, end, formatMoney, metric = 'revenue', label, color, type = 'line' }) {
  const gradientId = useId();
  const locale = useLocale();
  const shortNumber = new Intl.NumberFormat(locale === 'en' ? 'en-US' : 'zh-CN', {
    notation:'compact', maximumFractionDigits:1,
    ...(metric === 'revenue' ? {style:'currency', currency:'USD', currencyDisplay:'narrowSymbol'} : {})
  });
  const container = useRef(null);
  const [width, setWidth] = useState(640);
  const [active, setActive] = useState(null);
  useEffect(() => {
    const element = container.current;
    if (!element) return;
    const measure = () => setWidth(Math.max(220, element.clientWidth));
    measure();
    if (typeof ResizeObserver === 'undefined') {
      window.addEventListener('resize', measure);
      return () => window.removeEventListener('resize', measure);
    }
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  const firstDay = Date.parse(start);
  const lastIndex = (Date.parse(end) - firstDay) / dayMilliseconds;
  const rows = new Map();
  for (const row of Array.isArray(data) ? data : []) {
    if (!row?.date) continue;
    const index = (Date.parse(row.date) - firstDay) / dayMilliseconds;
    if (Number.isInteger(index) && index >= 0 && index <= lastIndex && finiteValue(row[metric]) !== null) {
      rows.set(index, { date: row.date, value: Number(row[metric]) });
    }
  }
  const height = 300, left = 62, right = 18, top = 20, bottom = 36;
  const plotWidth = width - left - right, plotHeight = height - top - bottom;
  const isBar = type === 'bar';
  const stepWidth = plotWidth / (lastIndex + 1);
  const barWidth = Math.min(36, stepWidth * 0.72);
  let minimum = 0, maximum = metric === 'matchRate' ? 100 : 0;
  for (const { value } of rows.values()) {
    minimum = Math.min(minimum, value);
    maximum = Math.max(maximum, value);
  }
  if (minimum === maximum) maximum = 1;
  const x = index => left + (isBar ? (index + 0.5) * stepWidth
    : lastIndex === 0 ? plotWidth / 2 : index * plotWidth / lastIndex);
  const y = value => top + plotHeight * (maximum - value) / (maximum - minimum);
  const baseline = y(0);
  const segments = [];
  if (!isBar) {
    let prior = -2;
    for (const index of [...rows.keys()].sort((a, b) => a - b)) {
      if (index !== prior + 1) segments.push([]);
      segments.at(-1).push(index);
      prior = index;
    }
  }
  const labels = [...new Set([0, Math.floor(lastIndex / 2), lastIndex])];
  const activeIndex = active?.start === start && active?.end === end ? active.index : null;
  const selected = rows.get(activeIndex);

  return <div ref={container} className="revenue-chart" style={color ? {"--report-accent":color} : undefined}>
    {rows.size ? <>
      <svg width="100%" height="100%" viewBox={'0 0 ' + width + ' ' + height} role="img" aria-label={label || '每日收益趋势'} data-chart-type={type}
        onPointerMove={event => {
          const bounds = event.currentTarget.getBoundingClientRect();
          const localX = (event.clientX - bounds.left) * width / bounds.width;
          const index = isBar ? Math.floor((localX - left) / stepWidth)
            : Math.round((localX - left) * lastIndex / plotWidth);
          setActive({start, end, index:Math.max(0, Math.min(lastIndex, index))});
        }} onPointerLeave={() => setActive(null)}>
        {!isBar && <defs><linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="var(--report-accent)" stopOpacity=".23"/><stop offset="100%" stopColor="var(--report-accent)" stopOpacity="0"/></linearGradient></defs>}
        {[0, 1, 2, 3, 4].map(step => {
          const value = minimum + (maximum - minimum) * step / 4;
          const position = y(value);
          return <g key={step}><line x1={left} x2={width - right} y1={position} y2={position} stroke="var(--report-grid)" strokeDasharray="3 3"/><text x={left - 10} y={position + 4} textAnchor="end" fill="var(--report-muted)" fontSize="11">{metric === 'matchRate' || metric === 'clickRate' ? value.toFixed(1) + '%' : shortNumber.format(value)}</text></g>;
        })}
        {labels.map(index => <text key={index} x={x(index)} y={height - 10} textAnchor={lastIndex === 0 ? 'middle' : index === 0 ? 'start' : index === lastIndex ? 'end' : 'middle'} fill="var(--report-muted)" fontSize="11">{new Date(firstDay + index * dayMilliseconds).toISOString().slice(5, 10)}</text>)}
        {isBar ? [...rows].map(([index, row]) => <rect key={row.date} x={x(index) - barWidth / 2} width={barWidth}
          y={Math.min(baseline, y(row.value))} height={Math.abs(baseline - y(row.value))}
          rx={Math.min(3,barWidth/2)} fill="var(--report-accent)" opacity={activeIndex === index ? 1 : 0.78}/>) : <>
          {segments.map(segment => {
            const first = segment[0];
            if (segment.length === 1) return <circle key={first} cx={x(first)} cy={y(rows.get(first).value)} r="4" fill="var(--report-accent)"/>;
            const line = segment.map((index, offset) => `${offset ? 'L' : 'M'} ${x(index)} ${y(rows.get(index).value)}`).join(' ');
            const area = `${line} L ${x(segment.at(-1))} ${baseline} L ${x(first)} ${baseline} Z`;
            return <g key={first}><path d={area} fill={`url(#${gradientId})`}/><path d={line} fill="none" stroke="var(--report-accent)" strokeWidth="2.5" strokeLinejoin="round"/></g>;
          })}
          {selected && <><line x1={x(activeIndex)} x2={x(activeIndex)} y1={top} y2={top + plotHeight} stroke="var(--report-focus)" strokeDasharray="4 4"/>
            <circle cx={x(activeIndex)} cy={y(selected.value)} r="5" fill="var(--report-accent)" stroke="#fff" strokeWidth="2"/></>}
        </>}
      </svg>
      {selected && <div className="revenue-tooltip" style={{ left: Math.min(width - 162, Math.max(8, x(activeIndex) - 66)), top: Math.max(0, y(selected.value) - 56) }}><span>{selected.date}</span><strong>{label && <span>{label} </span>}{formatMoney(selected.value)}</strong></div>}
    </> : <div className="revenue-empty">所选区间暂无数据</div>}
  </div>;
}
