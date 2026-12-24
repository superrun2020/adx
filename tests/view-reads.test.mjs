import { test } from 'node:test';
import assert from 'node:assert/strict';
import { prepareReads, sessionJson } from '../src/sessionFetch.js';
import { previousMonth, startViewReads, monitorPaths, reportParams } from '../src/viewReads.js';

const admin = {role:'admin',id:1,isSuperAdmin:true};
const channel = {role:'channel',id:2,channelId:5};
const range = ['2026-12-02','2026-12-24'];
const mockReads = t => {
  const calls = [];
  t.after(() => prepareReads([]));
  t.mock.method(globalThis,'fetch',async (path,options) => {
    calls.push({path,options});
    return Response.json({ok:true,index:calls.length});
  });
  return calls;
};

test('only start authorized first-render requests and consume once', async t => {
  const calls = mockReads(t);
  startViewReads('links',channel,...range);
  startViewReads('reports',{role:'admin',id:1,sidebarPermissions:['links']},...range);
  startViewReads('channel-api-key',channel,...range);
  assert.equal(calls.length,0);
  startViewReads('reports',admin,...range);
  assert.equal(calls.length,2);
  const path='/api/reports?start=2026-12-02&end=2026-12-24&dimensions=url%2Caccount%2Cchannel&page=1&pageSize=50&currentLinks=1&source=rest';
  assert.equal((await sessionJson(path)).index,1);
  assert.equal((await sessionJson(path)).index,3);
  assert.equal(calls.length,3);
  startViewReads('reports',channel,...range);
  assert.ok(calls[1].options.signal.aborted);
  assert.equal(calls.length,4);
  assert.doesNotMatch(calls[3].path,/account|channel|currentLinks/);
  startViewReads('dashboard',admin,...range,true);
  assert.equal(calls.length,5);
  assert.equal(calls[4].path,'/api/dashboard/highlights');
});

test('preview scope, cancellation and mutations invalidate navigation reads',async t=>{
  const calls=mockReads(t);
  const old=globalThis.window;
  t.after(()=>{globalThis.window=old;});
  globalThis.window={location:{search:'?channelPreview=71'}};
  startViewReads('channel-links',channel,...range);
  globalThis.window.location.search='?channelPreview=72';
  assert.equal((await sessionJson('/api/channel/domains')).index,2);
  assert.ok(calls[1].path.includes('/72/'));
  startViewReads('channel-links',channel,...range);
  const controller=new AbortController();
  const request=sessionJson('/api/channel/domains',{signal:controller.signal});
  controller.abort();
  await assert.rejects(request,{name:'AbortError'});
  assert.ok(calls[2].options.signal.aborted);
  startViewReads('channel-links',channel,...range);
  await sessionJson('/api/test',{method:'PUT',body:'{}'});
  assert.ok(calls[3].options.signal.aborted);
  assert.equal((await sessionJson('/api/channel/domains')).index,6);
});

test('coverage only changes on shared filters and billing handles year rollover',()=>{
  const [income,coverage]=monitorPaths(false,{});
  const sorted=monitorPaths(false,{sort:{key:'day3',direction:'asc'},page:2,alertsOnly:true});
  assert.notEqual(income,sorted[0]);
  assert.equal(coverage,sorted[1]);
  assert.notEqual(coverage,monitorPaths(false,{domain:'news.test'})[1]);
  assert.doesNotMatch(monitorPaths(true,{channelId:9})[0],/channelId/);
  assert.equal(previousMonth(new Date(2027,0,31)),'2026-12');
});

test('the default report reuses the Go prewarm URL, filtered pages omit aggregates', () => {
  const now = new Date();
  const end = [now.getFullYear(),String(now.getMonth()+1).padStart(2,'0'),String(now.getDate()).padStart(2,'0')].join('-');
  for (const admin of [true,false]) {
    const dims = admin ? ['url','account','channel'] : ['url'];
    const query = (page, filters) => reportParams(admin,end.slice(0,8)+'01',end,dims,page,50,false,{source:'rest',...filters});
    const warm = query(1);
    assert.equal(warm.get('summary'),'1');
    assert.equal(warm.has('currentLinks'),admin);
    assert.equal(warm.has('comparison'),false);
    assert.equal(query(2).has('summary'),false);
    assert.equal(query(1,{domain:'news.example.org'}).has('summary'),false);
  }
});
