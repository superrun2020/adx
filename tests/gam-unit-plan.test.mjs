import assert from 'node:assert/strict';
import { test } from 'node:test';
import { batchUnitTemplates, defaultBatchUnitTemplates, legacyBatchUnitTemplates, gamBrowserSizes, prepareGamUnitItems } from '../src/gam-unit-plan.mjs';

test('available browser sizes exclude mobile app sizes and duplicates', () => {
  const items = [
    { environmentType:'BROWSER', size:{ sizeType:'PIXEL', width:320, height:50 } },
    { environmentType:'BROWSER', size:{ sizeType:'PIXEL', width:320, height:50 } },
    { environmentType:'MOBILE_APP', size:{ sizeType:'PIXEL', width:300, height:250 } },
    { environmentType:'BROWSER', size:{ sizeType:'FLUID' } }
  ];
  assert.deepEqual(gamBrowserSizes(items), ['320x50', 'fluid']);
});

const siteName = 'networks/23375144983/sites/1';
const rows = () => defaultBatchUnitTemplates.map(({ type, bannerNo, suffix:fixedSuffix }) => ({
  type, bannerNo, fixedSuffix, sizes: ['300x250'], name: 'ignored-batch-name', code: 'ignored-batch-code'
}));
const options = (overrides = {}) => ({
  accountId: 1, siteNames: [siteName],
  sites: [{ name: siteName, url: 'https://dealscoutnest.com' }],
  domainChoices: { [siteName]: ['finance.dealscoutnest.com'] },
  rows: rows(), creationDate: '2026-11-04', ...overrides
});

test('batch uses the screenshot placement names and unique domain codes', () => {
  const items = prepareGamUnitItems(options());
  const names = ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01',
    'home_banner_01', 'home_banner_02', 'home_banner_03', 'home_interstitial_01'];
  assert.deepEqual(items.map(item => item.name), names.map(name => name + '_finance.dealscoutnest.com'));
  assert.deepEqual(items.map(item => item.code),
    names.map(name => `261104-finance.dealscoutnest.com-${name}`));
  assert.ok(items.every(item => item.domain === 'finance.dealscoutnest.com'));
});

test('legacy banner and ad format presets remain available', () => {
  assert.deepEqual(legacyBatchUnitTemplates.map(template => template.suffix),
    ['banner1', 'banner2', 'banner3', 'INT', 'ANC']);
  const input = options({ rows: legacyBatchUnitTemplates.map(({ type, bannerNo, suffix:fixedSuffix }) => ({
    type, bannerNo, fixedSuffix, sizes: ['300x250']
  })) });
  assert.deepEqual(prepareGamUnitItems(input).map(item => item.name),
    ['banner1', 'banner2', 'banner3', 'INT', 'ANC']
      .map(name => name + '_finance.dealscoutnest.com'));
});

test('changing only date and domain preserves all seven placement names and codes', () => {
  const input = options({ creationDate: '2026-12-31',
    domainChoices: { [siteName]: ['news.dealscoutnest.com'] } });
  const names = ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01',
    'home_banner_01', 'home_banner_02', 'home_banner_03', 'home_interstitial_01'];
  const items = prepareGamUnitItems(input);
  assert.deepEqual(items.map(item => item.name), names.map(name => name + '_news.dealscoutnest.com'));
  assert.deepEqual(items.map(item => item.code),
    names.map(name => `261231-news.dealscoutnest.com-${name}`));
});

test('multiple selected subdomains generate one fixed set per domain', () => {
  const input = options({ domainChoices: { [siteName]:
    ['finance.dealscoutnest.com', 'news.dealscoutnest.com'] } });
  const items = prepareGamUnitItems(input);
  assert.equal(items.length, 14);
  assert.equal(new Set(items.map(item => item.code)).size, 14);
  assert.deepEqual(items.slice(7).map(item => item.code),
    ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01',
      'home_banner_01', 'home_banner_02', 'home_banner_03', 'home_interstitial_01']
      .map(suffix => `261104-news.dealscoutnest.com-${suffix}`));
  assert.deepEqual(items.slice(7).map(item => item.name),
    ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01',
      'home_banner_01', 'home_banner_02', 'home_banner_03', 'home_interstitial_01']
      .map(name => name + '_news.dealscoutnest.com'));
});

test('rejects duplicate domains and invalid dates before submission', () => {
  assert.throws(() => prepareGamUnitItems(options({ domainChoices: { [siteName]:
    ['finance.dealscoutnest.com', 'finance.dealscoutnest.com'] } })), /同一域名/);
  assert.throws(() => prepareGamUnitItems(options({ creationDate: '2026-02-30' })), /命名日期无效/);
  assert.throws(() => prepareGamUnitItems(options({ creationDate: '' })), /请选择命名日期/);
});

test('removing presets preserves the suffixes of remaining templates across domains', () => {
  const selected = rows().filter((_, index) => [0, 2, 5].includes(index));
  const domains = ['finance.dealscoutnest.com', 'news.dealscoutnest.com'];
  const items = prepareGamUnitItems(options({ rows:selected, domainChoices:{[siteName]:domains} }));
  assert.deepEqual(items.map(item => item.code),
    domains.flatMap(domain => ['detail_banner_01', 'home_anchor_bottom_01', 'home_banner_03']
      .map(suffix => `261104-${domain}-${suffix}`)));
  assert.deepEqual(items.map(item => item.name),
    ['detail_banner_01', 'home_anchor_bottom_01', 'home_banner_03',
      'detail_banner_01', 'home_anchor_bottom_01', 'home_banner_03']
      .flatMap((name, index) => [name + '_' + domains[Math.floor(index / 3)]]));
});

test('batch rejects empty, duplicate and non-preset templates', () => {
  const changed = rows();
  changed[3].fixedSuffix = 'home_banner_04';
  assert.throws(() => prepareGamUnitItems(options({ rows: changed })), /请选择不同的批量预设模板/);
  assert.throws(() => prepareGamUnitItems(options({ rows: [changed[0], changed[0]] })), /请选择不同的批量预设模板/);
  assert.ok(batchUnitTemplates.length > defaultBatchUnitTemplates.length);
  assert.throws(() => prepareGamUnitItems(options({ rows: [] })), /请至少保留一个广告模板/);
});

test('single creation keeps an explicit name and code when provided', () => {
  const input = options({ single: true, rows: [{ type: 'banner', bannerNo: 1,
    sizes: ['300x250'], name: 'custom-name', code: 'custom-code' }] });
  const [item] = prepareGamUnitItems(input);
  assert.equal(item.name, 'custom-name');
  assert.equal(item.code, 'custom-code');
});

test('single creation defaults its name to the placement suffix', () => {
  const input = options({ single: true, rows: [{ type: 'anchor', bannerNo: 1,
    sizes: ['320x50'], name: '', code: '' }] });
  const [item] = prepareGamUnitItems(input);
  assert.equal(item.name, 'home_anchor_bottom_01_finance.dealscoutnest.com');
  assert.equal(item.code, '261104-finance.dealscoutnest.com-home_anchor_bottom_01');
});
