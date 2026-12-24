const decimals = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const counts = new Intl.NumberFormat('zh-CN');

export function finiteValue(value) {
  if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

function format(value, formatter, prefix = '') {
  const n = finiteValue(value);
  return n === null ? '—' : prefix + formatter.format(n);
}

export const amount = value => format(value, decimals);
export const money = value => format(value, decimals, '$');
export const number = value => format(value, counts);
export const percent = value => {
  const n = finiteValue(value);
  return n === null ? '—' : n.toFixed(2) + '%';
};
export function ratioPercent(part, total) {
  const numerator = finiteValue(part), denominator = finiteValue(total);
  return numerator !== null && denominator > 0 ? percent(100 * numerator / denominator) : '—';
}
