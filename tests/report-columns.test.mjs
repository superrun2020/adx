import test from 'node:test';
import assert from 'node:assert/strict';
import {reportColumnGroups} from '../src/reportColumns.js';

test('default desktop report fits in one group including match rate',()=>{
  const cols=['url','account','channel','dataStatus','revenue','ecpm','requests','impressions','clicks','matchRate'].map(dataIndex=>({dataIndex}));
  assert.equal(reportColumnGroups(cols,1050).length,1);
});
test('wide reports keep the domain visible and make every selected field accessible',()=>{
  const cols=['date','url','account','channel','clicks','adjustedEcpm','ecpm','impressions','channelRevenue','dataStatus','matchRate','revenue','adUnit','firstRevenue','rollbackRevenue'].map(dataIndex=>({dataIndex}));
  for(const width of [300,780,1050,1600]){
    const groups=reportColumnGroups(cols,width);
    if(groups.length===1){
      assert.deepEqual(groups[0].map(c=>c.dataIndex),cols.map(c=>c.dataIndex));
      continue;
    }
    for(const group of groups){
      assert.equal(group[0].dataIndex,'url');
      assert.ok(Math.abs(group.reduce((n,c)=>n+parseFloat(c.width),0)-100)<1e-6);
    }
    assert.deepEqual(groups.flatMap(g=>g.slice(1).map(c=>c.dataIndex)),cols.map(c=>c.dataIndex).filter(id=>id!=='url'));
  }
});
