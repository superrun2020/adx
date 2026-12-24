import {test} from 'node:test';
import assert from 'node:assert/strict';
import {movement,ledgerTotal,formatUSD,billingState} from '../src/ledgerAmounts.js';

test('increases and reductions explain the same movement before rounding',()=>{
  const base={first:'57066.76',current:'58562.63',rollback:0.02,days:20,baselineOnly:5,observed:58562.63};
  const m=movement(base);
  assert.deepEqual(m,{first:57066.76,current:58562.63,gain:1495.89,net:1495.87,loss:-0.02});
  assert.equal(formatUSD(m.gain,true),'+$1,495.89');
  assert.equal(formatUSD(m.loss,true),'-$0.02');
  assert.equal(formatUSD(-0.002345,true,true),'-$0.002345');
  assert.equal(formatUSD(null),null);
  const total=ledgerTotal([base,{...base,first:12,current:7,rollback:5}]);
  assert.equal(movement(total).gain,1495.89);
  assert.equal(movement(total).loss,-5.02);
  assert.equal(movement(total).net,1490.87);
  assert.equal(movement({...base,baselineOnly:20}).net,undefined);
  assert.equal(movement({...base,first:null}).gain,undefined);
  assert.equal(ledgerTotal([]),null);
});
test('unavailable bills distinguish timing, missing payments and failed requests',()=>{
  const status=extra=>billingState({month:'2026-12',today:'2027-01-02',bills:[],...extra});
  assert.equal(status({}),'待出账');
  assert.equal(status({today:'2027-01-03'}),'尚未生成');
  assert.equal(status({locked:true}),'已关账');
  assert.equal(status({loadError:true,locked:true}),'读取失败');
  assert.equal(status({bills:[{}],missingAccounts:true}),'部分出账');
  assert.equal(status({bills:[{}]}),'待补录付款单');
  assert.equal(status({bills:[{paymentStatement:{}}],ready:true}),'已出账');
});
