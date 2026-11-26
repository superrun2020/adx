const decimals = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const counts = new Intl.NumberFormat('zh-CN');

export const amount = value => decimals.format(Number(value || 0));
export const money = value => '$' + amount(value);
export const number = value => counts.format(Number(value || 0));
