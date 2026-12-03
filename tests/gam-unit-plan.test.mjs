import assert from 'node:assert/strict';
import { test } from 'node:test';
import { batchUnitTemplates, defaultBatchUnitTemplates, gamBrowserSizes, prepareGamUnitItems } from '../src/gam-unit-plan.mjs';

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
  rows: rows(), ...overrides
});

test('new batch names and codes use the placement name and stable site identifier', () => {
  const items = prepareGamUnitItems(options());
  const names = ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01',
    'home_banner_01', 'home_banner_02', 'home_banner_03', 'home_interstitial_01'];
  const identifier = items[0].name.split('_').at(-1);
  assert.match(identifier, /^[0-9a-f]{16}$/);
  assert.deepEqual(items.map(item => item.name), names.map(name => name + '_' + identifier));
  assert.deepEqual(items.map(item => item.code), items.map(item => item.name));
  assert.ok(items.every(item => item.domain === 'finance.dealscoutnest.com'));
});

test('all available presets use the new placement format', () => {
  assert.equal(batchUnitTemplates.length, defaultBatchUnitTemplates.length);
  assert.deepEqual(batchUnitTemplates.map(template => template.suffix),
    ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01', 'home_banner_01',
      'home_banner_02', 'home_banner_03', 'home_interstitial_01']);
});

test('site identifier is stable per domain and different across domains without exposing dates or domains', () => {
  const original = prepareGamUnitItems(options());
  const input = options({
    domainChoices: { [siteName]: ['news.dealscoutnest.com'] } });
  const items = prepareGamUnitItems(input);
  assert.notEqual(original[0].name, items[0].name);
  for (const item of [...original, ...items]) {
    assert.doesNotMatch(item.name, /2026|dealscoutnest\.com/i);
    assert.match(item.name, /_[0-9a-f]{16}$/);
  }
  assert.deepEqual(prepareGamUnitItems(input).map(item => item.name), items.map(item => item.name));
});

test('multiple domains receive unique new-format names and codes', () => {
  const input = options({ domainChoices: { [siteName]:
    ['finance.dealscoutnest.com', 'news.dealscoutnest.com'] } });
  const items = prepareGamUnitItems(input);
  assert.equal(items.length, 14);
  assert.equal(new Set(items.map(item => item.code)).size, 14);
  assert.equal(new Set(items.map(item => item.name)).size, 14);
  assert.deepEqual(items.map(item => item.name), items.map(item => item.code));
});

test('rejects duplicate domain selections before submission', () => {
  assert.throws(() => prepareGamUnitItems(options({ domainChoices: { [siteName]:
    ['finance.dealscoutnest.com', 'finance.dealscoutnest.com'] } })), /同一域名/);
});

test('removing presets preserves the exact remaining placement names', () => {
  const selected = rows().filter((_, index) => [0, 2, 5].includes(index));
  const domains = ['finance.dealscoutnest.com'];
  const items = prepareGamUnitItems(options({ rows:selected, domainChoices:{[siteName]:domains} }));
  assert.deepEqual(items.map(item => item.name.split('_').slice(0, -1).join('_')),
    ['detail_banner_01', 'home_anchor_bottom_01', 'home_banner_03']);
  assert.deepEqual(items.map(item => item.name), items.map(item => item.code));
});

test('batch rejects empty, duplicate and non-preset templates', () => {
  const changed = rows();
  changed[3].fixedSuffix = 'home_banner_04';
  assert.throws(() => prepareGamUnitItems(options({ rows: changed })), /请选择不同的批量预设模板/);
  assert.throws(() => prepareGamUnitItems(options({ rows: [changed[0], changed[0]] })), /请选择不同的批量预设模板/);
  assert.equal(batchUnitTemplates.length, defaultBatchUnitTemplates.length);
  assert.throws(() => prepareGamUnitItems(options({ rows: [] })), /请至少保留一个广告模板/);
});

test('single creation keeps an explicit name and code when provided', () => {
  const input = options({ single: true, rows: [{ type: 'banner', bannerNo: 1,
    sizes: ['300x250'], name: 'custom-name', code: 'custom-code' }] });
  const [item] = prepareGamUnitItems(input);
  assert.match(item.name, /^custom-name_[0-9a-f]{16}$/);
  assert.match(item.code, /^custom-code_[0-9a-f]{16}$/);
});

test('single creation defaults its name to the placement suffix', () => {
  const input = options({ single: true, rows: [{ type: 'anchor', bannerNo: 1,
    sizes: ['320x50'], name: '', code: '' }] });
  const [item] = prepareGamUnitItems(input);
  assert.match(item.name, /^home_anchor_bottom_01_[0-9a-f]{16}$/);
  assert.equal(item.code, item.name);
});
