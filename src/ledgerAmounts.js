import { finiteValue } from './formatAmounts.js';

export const snapshotDays = [1, 3, 7, 15, 30];

const formats = [2,6].map(digits=>new Intl.NumberFormat('en-US',{minimumFractionDigits:digits,maximumFractionDigits:digits}));
export function formatUSD(value, signed=false, precise=false) {
  const n=finiteValue(value);
  if(n==null)return null;
  const prefix=n<0?'-':signed && n>0?'+':'';
  return prefix+'$'+formats[Number(precise)].format(Math.abs(n));
}

// Keep fractions until presentation. A checkpoint that has not been
// revisited is not evidence that the amount has remained unchanged.
const nano = value => Math.round(value*1e9);
const difference = (a,b) => (nano(a)-nano(b))/1e9;
export function movement(ledger) {
  if(!ledger)return {};
  const first=finiteValue(ledger.first), current=finiteValue(ledger.current);
  const rollback=finiteValue(ledger.rollback);
  const result={first,current};
  if(first==null || current==null || rollback==null || !(Number(ledger.days)>Number(ledger.baselineOnly)))return result;
  const net=difference(current,first);
  return {...result,net,loss:-Math.abs(rollback),gain:Math.max(0,difference(net,-Math.abs(rollback)))};
}

export function ledgerTotal(rows) {
  if(!rows.length)return null;
  const total={first:0,current:0,observed:0,rollback:0,days:0,baselineOnly:0,total:true};
  for(const key of ['first','current','observed','rollback','days','baselineOnly']) {
    const values=rows.map(row=>finiteValue(row[key]));
    total[key]=values.includes(null)?null:values.reduce((sum,n)=>sum+nano(n),0)/1e9;
  }
  return total;
}

export function billingState({loading,loadError,bills,missingAccounts,locked,ready,month,today}) {
  if(loadError)return '读取失败';
  if(loading)return '读取中';
  if(locked)return '已关账';
  if(!bills.length){
    const [y,m]=month.split('-').map(Number);
    const due=new Date(Date.UTC(y,m,3)).toISOString().slice(0,10);
    return today<due?'待出账':'尚未生成';
  }
  if(missingAccounts)return '部分出账';
  if(bills.some(b=>!b.paymentStatement))return '待补录付款单';
  return ready?'已出账':'待核对';
}
