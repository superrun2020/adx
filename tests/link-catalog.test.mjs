import assert from 'node:assert/strict';
import { test } from 'node:test';
import { approvedLinksForAccount, assignmentSiteStatus, catalogLinksForAccount, catalogLinksWithManual, hostname } from '../src/link-catalog.mjs';

const account = { id: 7, name: 'GAM A', networkCode: '123456' };
const site = (url, approvalStatus, id = 1) => ({ name: 'networks/123456/sites/' + id, url, approvalStatus });

test('assignment catalog includes every Google review state and labels report-only sites by source', () => {
  const statuses = ['APPROVED','UNCHECKED','DISAPPROVED','REQUIRES_REVIEW','DRAFT'];
  const sites = statuses.map((s,i)=>site('s'+i+'.example.com',s,i+1));
  const rows = catalogLinksWithManual(account,sites,[],['z.example.net'],true);
  assert.deepEqual(rows.map(assignmentSiteStatus),['准备就绪','正在准备','需要注意','需要注意（需重新提交）','草稿','GAM 报表']);
});

test('normalizes domains from GAM URLs and rejects invalid hosts', () => {
  assert.equal(hostname('HTTPS://News.Example.com/path'), 'news.example.com');
  assert.equal(hostname('example.com'), 'example.com');
  assert.equal(hostname('localhost'), '');
});

test('shows only registered GAM Sites, including separately registered child sites', () => {
  const rows = catalogLinksForAccount(account, [
    site('https://example.com', 'APPROVED'), site('https://news.example.com', 'APPROVED', 2)
  ], ['news.example.com', 'unrelated.net']);
  assert.deepEqual(rows.map(row => [row.domain, row.type, row.approval]), [
    ['example.com', 'main', 'APPROVED'],
    ['news.example.com', 'sub', 'APPROVED']
  ]);
  assert.equal(rows[1].parentDomain, 'example.com');
  assert.equal(rows[1].networkCode, '123456');
  assert.deepEqual(approvedLinksForAccount(account, [site('example.com', 'APPROVED')])
    .map(row => row.domain), ['example.com']);
});

test('excludes rejected Sites and their descendants even under an approved root', () => {
  const rows = approvedLinksForAccount(account, [
    site('example.com', 'APPROVED'), site('rejected.example.com', 'DISAPPROVED', 2)
  ]);
  assert.deepEqual(rows.map(row => row.domain), ['example.com']);
});

test('separately approved subsite keeps its own GAM approval and account scope', () => {
  const sites = [site('example.com', 'APPROVED'), site('news.example.com', 'APPROVED', 2)];
  const first = catalogLinksForAccount(account, sites);
  const second = approvedLinksForAccount({ id: 8, name: 'GAM B', networkCode: '789012' }, sites);
  assert.equal(first.find(row => row.domain === 'news.example.com').approval, 'APPROVED');
  assert.equal(first.find(row => row.domain === 'm.news.example.com'), undefined);
  assert.notEqual(first[0].key, second[0].key);
});

test('catalog still shows draft Sites without labeling them approved', () => {
  const rows = catalogLinksForAccount(account, [site('example.com', 'DRAFT')]);
  assert.deepEqual(rows.map(row => row.approval), ['DRAFT']);
  assert.deepEqual(approvedLinksForAccount(account, [site('example.com', 'DRAFT')]), []);
});

test('report-only domains are ignored even beneath a registered GAM site', () => {
  assert.deepEqual(catalogLinksForAccount(account, [site('example.com', 'APPROVED')], ['news.example.com'])
    .map(row => row.domain), ['example.com']);
  assert.deepEqual(approvedLinksForAccount(account, [], ['finance.nextvisiona.com']), []);
});

test('a standalone GAM child site has no invented parent row', () => {
  const rows = catalogLinksForAccount(account, [site('news.example.com', 'APPROVED')]);
  assert.deepEqual(rows.map(row => [row.domain, row.type, row.parentDomain]), [
    ['news.example.com', 'sub', '']
  ]);
});

test('operations can inspect report-only domains without adding IPs or changing the assignment catalog', () => {
  const sites = [site('example.com', 'APPROVED')];
  const reported = ['new.example.com', 'standalone.net', 'standalone.net', '127.0.0.1'];
  const all = catalogLinksWithManual(account, sites, [], reported, true);
  assert.deepEqual(all.filter(row => row.reportOnly).map(row => row.domain), ['standalone.net']);
  assert.equal(catalogLinksWithManual(account, sites, [], reported).some(row => row.reportOnly), false);
});

test('manual links join GAM Sites without hiding registered domains', () => {
  const rows = catalogLinksWithManual(account, [site('example.com', 'DRAFT')],
    ['example.com', 'news.example.com']);
  assert.deepEqual(rows.map(row => [row.domain, row.type, row.source]), [
    ['example.com', 'main', 'GAM Sites'],
    ['news.example.com', 'sub', '本地新增']
  ]);
});

test('report SITE subdomains join the matching GAM parent without inventing approval', () => {
  const rows = catalogLinksWithManual(account, [site('example.com', 'DRAFT')], [],
    ['news.example.com', 'news.example.com', 'unrelated.net', 'example.com.other.net']);
  assert.deepEqual(rows.map(row => [row.domain, row.parentDomain, row.source]), [
    ['example.com', '', 'GAM Sites'],
    ['news.example.com', 'example.com', 'GAM 报表']
  ]);
  assert.equal(rows[1].siteName, '');
  assert.notEqual(rows[1].approval, 'APPROVED');
});
import { parseSubsiteList } from '../src/link-catalog.mjs';
import { gamSiteTargets } from '../src/gam-unit-plan.mjs';

test('console subsites are deduplicated, belong to their parent and can be targeted before traffic', () => {
  const root = '200mbti.com';
  const sites = [site(root, 'DRAFT')];
  const { domains, invalid } = parseSubsiteList('NEWS1.200MBTI.COM\nnews2.200mbti.com\nnews1.200mbti.com.\nfoo200mbti.com\n-foo.200mbti.com', root);
  assert.deepEqual(domains, ['news1.200mbti.com', 'news2.200mbti.com']);
  assert.deepEqual(invalid, ['foo200mbti.com', '-foo.200mbti.com']);
  const targets = gamSiteTargets(sites, domains);
  for (const domain of domains) assert.equal(targets.get(domain), sites[0]);
});
