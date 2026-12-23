import assert from 'node:assert/strict';
import { test } from 'node:test';
import { channelCatalogRows, groupCatalogRows, channelGAMDomains, matchingDomainAssignment, resolveChannelAssignment } from '../src/channel-domain-catalog.mjs';

test('channel directory includes assigned subdomains without traffic and excludes root domains and account defaults', () => {
  const accounts=[account,{...account,id:2,networkCode:'999'}];
  const names=['root.test','live.root.test','idle.root.test','unassigned.root.test','shop.co.uk'];
  const sites={1:names.map(site),2:[site('live.root.test')]};
  const meta=names.filter(domain=>domain!=='unassigned.root.test').map(domain=>({domain,networkCode:'123456',channelAssigned:1,channelId:9}));
  const rows=channelCatalogRows(accounts,sites,{1:['live.root.test','unassigned.root.test'],2:['live.root.test']},meta,[]);
  const groups=groupCatalogRows(rows,true);
  assert.deepEqual(groups.get(9).map(r=>r.key),['1:idle.root.test','1:live.root.test']);
  assert.equal(groups.size,1);
});

test('account-bound channels own every site despite older per-domain assignments', () => {
  const assigned = resolveChannelAssignment({ channelId: 2, channelLocked: 1 },
    { channelId: 1, channelName: 'Zhao' }, { channelId: 1, channelName: 'Zhao' }, new Map([[2, 'Rinser']]));
  assert.deepEqual(assigned, { channelId: 2, channelName: 'Rinser', assignmentSource: '账号关联' });
});

test('effective root-domain ownership overrides account lock for every child', () => {
  const rules = [{ rootDomain: 'youxiglobal.xyz', channelId: 1, channelName: '赵飞', effectiveFrom: '2026-11-18' }];
  assert.equal(matchingDomainAssignment('news.youxiglobal.xyz', rules, '2026-11-17'), undefined);
  assert.equal(matchingDomainAssignment('news.youxiglobal.xyz', rules, '2026-11-18'), rules[0]);
  assert.equal(matchingDomainAssignment('fake-youxiglobal.xyz', rules, '2026-11-18'), undefined);
  const owner = resolveChannelAssignment({ channelId: 2, channelLocked: 1 }, null, null,
    new Map([[1, '赵飞'], [2, 'Rinser']]), rules[0]);
  assert.deepEqual(owner, { channelId: 1, channelName: '赵飞', assignmentSource: '域名专属归属' });
});
import { allowedAdminRequest } from '../server/admin-permissions.mjs';

const account = { id: 1, name: 'GAM A', networkCode: '123456', status: 'active', channelId: 7 };
const site = domain => ({ name: 'networks/123456/sites/1', url: 'https://' + domain, approvalStatus: 'APPROVED' });

test('channels-only administrator can read domain sources but cannot modify links or GAM', () => {
  const user = { role: 'admin', sidebar_permissions: '["channels"]' };
  for (const path of ['/api/admin/gam-accounts','/api/admin/gam-accounts/1/sites','/api/admin/gam-accounts/1/site-domains','/api/admin/link-metadata'])
    assert.equal(allowedAdminRequest(user, path, 'GET'), true, path);
  assert.equal(allowedAdminRequest(user, '/api/admin/link-metadata', 'POST'), false);
  assert.equal(allowedAdminRequest(user, '/api/admin/gam-accounts', 'POST'), false);
});

test('channel catalog includes registered, manual and verified report domains under the account', () => {
  const grouped = channelGAMDomains([account], { 1: [site('example.com')] },
    { 1: ['news.example.com', 'other.net'] },
    [{ networkCode: '123456', domain: 'manual.example.com', channelId: 7, isManual: 1 }], []);
  assert.deepEqual(grouped.get(7).map(row => [row.domain, row.source]), [
    ['manual.example.com', '本地新增'], ['news.example.com', 'GAM 报表'], ['other.net', 'GAM 报表']
  ]);
  assert.equal(grouped.get(7)[0].assignmentSource, '链接管理');
});

test('a pending registered domain stays unassigned despite traffic, account and root rules', () => {
  const grouped=channelGAMDomains([account],{1:[site('example.com')]},{1:['child.example.com']},
    [{domain:'child.example.com',networkCode:'123456',channelId:null,channelAssigned:1}],
    [],[{rootDomain:'example.com',effectiveFrom:'2020-01-01',channelId:9}]);
  assert.deepEqual(grouped.get(9).map(row=>row.domain),['example.com']);
  assert.equal(grouped.get(7),undefined);
});

test('explicit link and domain assignments override account channel', () => {
  const grouped = channelGAMDomains([account], { 1: [site('example.com'), site('shop.example.com')] }, {},
    [{ networkCode: '123456', domain: 'example.com', channelId: 9 }],
    [{ domain: 'shop.example.com', channelId: 10 }]);
  assert.deepEqual(grouped.get(9).map(row => row.domain), ['example.com']);
  assert.deepEqual(grouped.get(10).map(row => row.domain), ['shop.example.com']);
  assert.equal(grouped.get(7), undefined);
  assert.equal(grouped.get(9)[0].assignmentSource, '链接管理');
  assert.equal(grouped.get(10)[0].assignmentSource, '域名归属');
});

test('an explicitly assigned local subsite appears under its channel and network', () => {
  const other = { ...account, id: 2, networkCode: '999999' };
  const grouped = channelGAMDomains([account, other], { 1: [site('example.com')] }, {}, [
    { networkCode: '123456', domain: 'new.example.com', channelId: 9, channelAssigned: 1, isManual: 1 }
  ], []);
  assert.deepEqual(grouped.get(9).map(row => [row.domain, row.networkCode, row.source]),
    [['new.example.com', '123456', '本地新增']]);
});

test('link channel resolution matches channel management when metadata has no channel', () => {
  const names = new Map([[7, 'Account channel'], [10, 'Domain channel']]);
  assert.deepEqual(resolveChannelAssignment(account, { channelId: null, notes: 'saved' },
    { channelId: 10, channelName: 'Domain channel' }, names),
    { channelId: 10, channelName: 'Domain channel', assignmentSource: '域名归属' });
  assert.deepEqual(resolveChannelAssignment(account, { channelId: null }, null, names),
    { channelId: 7, channelName: 'Account channel', assignmentSource: '账号同步映射' });
  const grouped = channelGAMDomains([account], { 1: [site('example.com')] }, {},
    [{ networkCode: '123456', domain: 'example.com', channelId: null }],
    [{ domain: 'example.com', channelId: 10, channelName: 'Domain channel' }]);
  assert.equal(grouped.get(10)[0].assignmentSource, '域名归属');
});

test('link assignment is scoped by GAM Network before domain fallback', () => {
  const other = { ...account, id: 2, networkCode: '999999', channelId: 7 };
  const grouped = channelGAMDomains([account, other],
    { 1: [site('example.com')], 2: [{ ...site('example.com'), name: 'networks/999999/sites/1' }] }, {},
    [{ networkCode: '123456', domain: 'example.com', channelId: 9 }],
    [{ domain: 'example.com', channelId: 10 }]);
  assert.equal(grouped.get(9)[0].networkCode, '123456');
  assert.equal(grouped.get(10)[0].networkCode, '999999');
});

test('active accounts include report-only domains and disconnected accounts are omitted', () => {
  const grouped = channelGAMDomains([{ ...account, status: 'untested' }],
    { 1: [site('example.com')] }, { 1: ['news.example.com'] }, [], []);
  assert.equal(grouped.size, 0);
  const orphan = channelGAMDomains([account], { 1: [] }, { 1: ['news.example.com'] }, [], []);
  assert.deepEqual(orphan.get(7).map(row => row.domain), ['news.example.com']);
});
