import test from 'node:test';
import assert from 'node:assert/strict';
import { domainInUnit, domainMatchesTarget, indexCreationRecords, mainDomainOf, resolveAdUnitDomain,
  activatableDomainUnit, archivableDomainUnit, bulkUnitSignature, filterGamUnits, parseDomainLines,
  scanGamUnits, unitActionBatches } from '../src/gam-unit-domains.mjs';

const unit = (code, name = code, status = 'ACTIVE') => ({
  name: 'networks/123/adUnits/9', networkCode: '123', adUnitCode: code,
  displayName: name, status, parentAdUnit: 'networks/123/adUnits/1', accountEnabled: true
});

test('extracts exact website from legacy and generated GAM codes', () => {
  assert.equal(domainInUnit('at_c1_aut_lb-news.youxiglobal.xyz_inst'), 'news.youxiglobal.xyz');
  assert.equal(domainInUnit('261104-news.youxiglobal.xyz-banner1'), 'news.youxiglobal.xyz');
  assert.equal(mainDomainOf('news.youxiglobal.xyz'), 'youxiglobal.xyz');
  assert.equal(mainDomainOf('news.example.co.uk'), 'example.co.uk');
  assert.equal(mainDomainOf('news.example.invalid'), 'example.invalid');
  assert.equal(mainDomainOf('deep.news.example.com'), 'example.com');
  assert.equal(mainDomainOf('news.example.github.io'), 'example.github.io');
});

test('matches a main domain and its children without including lookalike hosts', () => {
  const target = 'news.youxiglobal.xyz';
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-news.youxiglobal.xyz_inst'), target), true);
  assert.equal(archivableDomainUnit(unit('261104-youxiglobal.xyz-INT'), target), false);
  assert.equal(archivableDomainUnit(unit('261104-youxiglobal.xyz-INT'), 'youxiglobal.xyz'), true);
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-news.youxiglobal.xyz_inst'), 'youxiglobal.xyz'), true);
  assert.equal(domainMatchesTarget('deep.news.youxiglobal.xyz', 'youxiglobal.xyz'), true);
  assert.equal(domainMatchesTarget('fake-youxiglobal.xyz', 'youxiglobal.xyz'), false);
  assert.equal(domainMatchesTarget('youxiglobal.xyz.evil.net', 'youxiglobal.xyz'), false);
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-anews.youxiglobal.xyz_inst'), target), false);
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-news.youxiglobal.xyz.evil.net_inst'), target), false);
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-news.youxiglobal.xyz_inst', undefined, 'ARCHIVED'), target), false);
  assert.equal(archivableDomainUnit({ ...unit('at_c1_aut_lb-news.youxiglobal.xyz_inst'), parentAdUnit: '' }, target), false);
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-news.youxiglobal.xyz_inst'), new Set([target, 'finance.youxiglobal.xyz'])), true);
  assert.equal(archivableDomainUnit(unit('at_c1_aut_lb-news.youxiglobal.xyz_inst'), new Set(['youxiglobal.xyz'])), true);
});

test('domain inventory keeps archived units and searches both name and code', () => {
  const rows = [
    { ...unit('261104-news.example.com-banner1'), domain: 'news.example.com' },
    { ...unit('261104-finance.example.com-INT', 'Other label', 'ARCHIVED'), domain: 'finance.example.com' },
    { ...unit('261104-example.com-ANC', 'Anchor', 'INACTIVE'), domain: 'example.com' },
    { ...unit('261104-fakeexample.com-banner1'), domain: 'fakeexample.com' },
    { ...unit('custom', 'Unknown'), domain: '' }
  ];
  assert.deepEqual(filterGamUnits(rows, { domain: 'example.com' }).map(row => row.status),
    ['ACTIVE', 'ARCHIVED', 'INACTIVE']);
  assert.deepEqual(filterGamUnits(rows, { domain: 'finance.example.com' }).map(row => row.status), ['ARCHIVED']);
  assert.deepEqual(filterGamUnits(rows, { domain: 'example.com', name: '-int' }).map(row => row.displayName), ['Other label']);
  assert.deepEqual(filterGamUnits(rows, { domain: 'example.com', status: 'ARCHIVED' }).map(row => row.adUnitCode),
    ['261104-finance.example.com-INT']);
});

test('bulk activation matches exact main or child domains that GAM can reactivate', () => {
  const target = new Set(['news.youxiglobal.xyz', 'finance.youxiglobal.xyz', 'youxiglobal.xyz']);
  assert.equal(activatableDomainUnit(unit('261104-news.youxiglobal.xyz-banner1', undefined, 'ARCHIVED'), target), true);
  assert.equal(activatableDomainUnit(unit('261104-finance.youxiglobal.xyz-ANC', undefined, 'INACTIVE'), target), true);
  assert.equal(activatableDomainUnit(unit('261104-youxiglobal.xyz-banner1', undefined, 'ARCHIVED'), target), true);
  assert.equal(activatableDomainUnit(unit('261104-news.youxiglobal.xyz-banner1', undefined, 'ACTIVE'), target), false);
  assert.equal(activatableDomainUnit(unit('261104-anews.youxiglobal.xyz-banner1', undefined, 'ARCHIVED'), target), true);
  assert.equal(activatableDomainUnit(unit('261104-anews.youxiglobal.xyz-banner1', undefined, 'ARCHIVED'),
    new Set(['news.youxiglobal.xyz'])), false);
  assert.equal(activatableDomainUnit({ ...unit('261104-news.youxiglobal.xyz-banner1', undefined, 'ARCHIVED'), parentAdUnit: '' }, target), false);
  assert.equal(activatableDomainUnit({ ...unit('261104-news.youxiglobal.xyz-banner1', undefined, 'ARCHIVED'), accountEnabled: false }, target), false);
  const record = { networkCode: '123', providerId: 'networks/123/adUnits/9', status: 'created',
    domain: 'finance.youxiglobal.xyz', siteUrl: 'https://youxiglobal.xyz' };
  assert.equal(activatableDomainUnit(unit('261104-news.youxiglobal.xyz-banner1', undefined, 'ARCHIVED'), target, record), false);
});

test('batch activation groups accounts, deduplicates and respects GAM limit', () => {
  const rows = Array.from({ length: 101 }, (_, index) => ({ gamAccountId: 1, name: 'networks/123/adUnits/' + index }));
  rows.push(rows[0], { gamAccountId: 2, name: 'networks/456/adUnits/1' });
  const batches = unitActionBatches(rows);
  assert.deepEqual(batches.map(([account, names]) => [account, names.length]), [[1, 100], [1, 1], [2, 1]]);
  assert.deepEqual(batches[2][1], ['networks/456/adUnits/1']);
});

test('confirmation signature changes with account, status, domain or unit membership', () => {
  const row = { gamAccountId: 1, name: 'networks/123/adUnits/9', domain: 'news.example.com', status: 'ARCHIVED' };
  const preview = { action: 'activate', targets: ['news.example.com'], rows: [row] };
  const signature = bulkUnitSignature(preview);
  assert.notEqual(bulkUnitSignature({ ...preview, rows: [{ ...row, status: 'INACTIVE' }] }), signature);
  assert.notEqual(bulkUnitSignature({ ...preview, rows: [{ ...row, gamAccountId: 2 }] }), signature);
  assert.notEqual(bulkUnitSignature({ ...preview, rows: [{ ...row, domain: 'other.example.com' }] }), signature);
  assert.notEqual(bulkUnitSignature({ ...preview, rows: [] }), signature);
  assert.notEqual(bulkUnitSignature({ ...preview, action: 'archive' }), signature);
});

test('newline bulk input accepts main and child domains and rejects invalid hosts', () => {
  assert.deepEqual(parseDomainLines('example.com\r\nhttps://finance.example.com/path\nexample.com\n'),
    ['example.com', 'finance.example.com']);
  assert.throws(() => parseDomainLines('news.example.com\nnot a domain'), /第 2 行/);
  assert.throws(() => parseDomainLines('\n  '), /每行输入/);
  assert.throws(() => parseDomainLines(Array(101).fill('news.example.com').join('\n')), /最多输入 100/);
});

test('creation records are scoped to GAM network and conflicting evidence is excluded', () => {
  const record = { networkCode: '123', providerId: 'networks/123/adUnits/9', status: 'created',
    siteUrl: 'https://youxiglobal.xyz', domain: 'news.youxiglobal.xyz' };
  assert.equal(resolveAdUnitDomain(unit('custom-code'), record).subdomain, 'news.youxiglobal.xyz');
  assert.equal(resolveAdUnitDomain(unit('custom-code'), { ...record, networkCode: '456' }).domain, '');
  assert.equal(resolveAdUnitDomain(unit('at_c1_aut_lb-finance.youxiglobal.xyz_inst'), record).domain, '');
  assert.equal(resolveAdUnitDomain(unit('custom-code'), { ...record, siteUrl: 'https://other.net' }).domain, '');
  const conflicting = indexCreationRecords([record, { ...record, domain: 'finance.youxiglobal.xyz' }]);
  assert.equal(resolveAdUnitDomain(unit('custom-code'), conflicting.get('123:networks/123/adUnits/9')).domain, '');
});

test('scans every account page and fails closed on incomplete pagination', async () => {
  const accounts = [
    { id: 1, name: 'A', networkCode: '123', enabled: true },
    { id: 2, name: 'B', networkCode: '456', enabled: true }
  ];
  const calls = [];
  const rows = await scanGamUnits(accounts, async (account, token) => {
    calls.push([account.id, token]);
    return account.id === 1 && !token
      ? { items: [unit('261104-news.youxiglobal.xyz-banner1')], nextPageToken: 'second' }
      : { items: [unit('261104-news.youxiglobal.xyz-banner2')], nextPageToken: '' };
  });
  assert.equal(rows.length, 3);
  assert.deepEqual(rows.map(row => row.gamAccountId).sort(), [1, 1, 2]);
  assert.deepEqual(calls.sort(), [[1, ''], [1, 'second'], [2, '']].sort());
  await assert.rejects(() => scanGamUnits(accounts.slice(0, 1), async () =>
    ({ items: [], nextPageToken: 'again' })), /分页重复/);
});
test('numbered display names keep the original website', () => {
  assert.equal(domainInUnit('home_anchor_bottom_01_news.example.com(2)'), 'news.example.com');
  assert.equal(domainInUnit('home_anchor_bottom_01_news.example.com(10)'), 'news.example.com');
  assert.equal(domainInUnit('home_anchor_bottom_01_news.example.com_3'), 'news.example.com');
});
