import assert from 'node:assert/strict';
import { test } from 'node:test';
import { defaultBatchUnitTemplates, gamBrowserSizes, gamPlacementLabel, gamSiteTargets, numberGamUnitCodes, prepareGamUnitItems } from '../src/gam-unit-plan.mjs';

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
const rows = () => defaultBatchUnitTemplates.map(({ suffix:fixedSuffix }) => ({
  fixedSuffix, sizes: ['300x250']
}));
const options = (overrides = {}) => ({
  accountId: 1, siteNames: [siteName],
  sites: [{ name: siteName, url: 'https://dealscoutnest.com' }],
  domainChoices: { [siteName]: ['finance.dealscoutnest.com'] },
  rows: rows(), ...overrides
});

test('new batch names and codes end in the complete selected subdomain', () => {
  const items = prepareGamUnitItems(options());
  const names = ['detail_banner_01', 'detail_banner_02', 'home_anchor_bottom_01',
    'home_banner_01', 'home_banner_02', 'home_banner_03', 'home_interstitial_01'];
  assert.deepEqual(items.map(item => item.name), names.map(name => name + '_finance.dealscoutnest.com'));
  assert.deepEqual(items.map(item => item.code), items.map(item => item.name));
  assert.ok(items.every(item => item.domain === 'finance.dealscoutnest.com'));
});

test('full domains resolve to their most specific GAM site in the selected account', () => {
  const root = { name: siteName, url: 'https://dealscoutnest.com' };
  const child = { name: siteName + '2', url: 'news.dealscoutnest.com' };
  assert.deepEqual(gamSiteTargets([root, child], ['top.news.dealscoutnest.com', 'finance.dealscoutnest.com', 'notdealscoutnest.com']), new Map([
    ['dealscoutnest.com', root], ['news.dealscoutnest.com', child],
    ['top.news.dealscoutnest.com', child], ['finance.dealscoutnest.com', root]
  ]));
});

test('generated codes use canonical domains and respect the GAM length limit', () => {
  const rows = [{ fixedSuffix: 'home_anchor_bottom_01', sizes: ['320x50'] }];
  const [normalized] = prepareGamUnitItems(options({ rows,
    domainChoices: { [siteName]: ['https://NEWS.dealscoutnest.com/page'] } }));
  assert.equal(normalized.code, 'home_anchor_bottom_01_news.dealscoutnest.com');

  const domain = 'a'.repeat(60) + '.dealscoutnest.com';
  const [maximum] = prepareGamUnitItems(options({ rows, domainChoices: { [siteName]: [domain] } }));
  assert.equal(maximum.code.length, 100);
  assert.throws(() => prepareGamUnitItems(options({ rows, domainChoices: { [siteName]: ['a' + domain] } })), /100 字符/);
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
  assert.throws(() => prepareGamUnitItems(options({ rows: changed })), /请选择不同的新版广告版位/);
  assert.throws(() => prepareGamUnitItems(options({ rows: [changed[0], changed[0]] })), /请选择不同的新版广告版位/);
  assert.throws(() => prepareGamUnitItems(options({ rows: [] })), /请至少保留一个广告模板/);
});

test('one placement can be submitted through the same website workflow', () => {
  const [item] = prepareGamUnitItems(options({ rows: [{ fixedSuffix: 'home_anchor_bottom_01', sizes: ['320x50'] }] }));
  assert.equal(item.name, 'home_anchor_bottom_01_finance.dealscoutnest.com');
  assert.equal(item.code, item.name);
});

test('short labels retain the seven recognized placements and preserve other names', () => {
  assert.equal(gamPlacementLabel('detail_banner_01_2a347845f904647c'), 'detail_banner_01');
  assert.equal(gamPlacementLabel('home_anchor_bottom_01_news.example.com'), 'home_anchor_bottom_01');
  assert.equal(gamPlacementLabel('261203-news.example.com-home_banner_02'), 'home_banner_02');
  assert.equal(gamPlacementLabel('home_interstitial_01'), 'home_interstitial_01');
  assert.equal(gamPlacementLabel('261203-news.example.com-banner1'), '261203-news.example.com-banner1');
  assert.equal(gamPlacementLabel('home_banner_04_2a347845f904647c'), 'home_banner_04_2a347845f904647c');
});

test('repeat creation numbers only the code, retaining original names and base codes', () => {
  const [item] = prepareGamUnitItems(options({ rows: rows().slice(0,1) }));
  const [numbered] = numberGamUnitCodes([item], [item.code.toUpperCase(), item.code + '_2']);
  assert.equal(numbered.code, item.code + '_3');
  assert.equal(numbered.name, item.name);
  assert.equal(numbered.baseCode, item.code);
  assert.equal(gamPlacementLabel(numbered.code), 'detail_banner_01');
  assert.equal(gamPlacementLabel(item.code + '_10'), 'detail_banner_01');
  assert.equal(numberGamUnitCodes([item], [])[0].code, item.code);
  assert.throws(() => numberGamUnitCodes([{ name:'Long', code:'x'.repeat(100) }], ['x'.repeat(100)]), /100 字符/);
});

test('duplicate display names get parenthesized numbers independently of codes', () => {
  const [item] = prepareGamUnitItems(options({ rows: rows().slice(0,1) }));
  const [second] = numberGamUnitCodes([item], [item.code], [item.name]);
  assert.equal(second.code, item.code + '_2');
  assert.equal(second.name, item.name + '(2)');
  assert.equal(second.baseName, item.name);
  assert.equal(gamPlacementLabel(second.name), 'detail_banner_01(2)');
  const [third] = numberGamUnitCodes([item], [item.code, second.code], [item.name.toUpperCase(), second.name]);
  assert.equal(third.name, item.name + '(3)');
  assert.equal(third.code, item.code + '_3');
  assert.equal(gamPlacementLabel(item.name + '(10)'), 'detail_banner_01(10)');
  assert.throws(() => numberGamUnitCodes([{ name:'x'.repeat(255), code:'ok' }], [], ['x'.repeat(255)]), /255 字符/);
});
