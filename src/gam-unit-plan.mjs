export function siteDomain(url) {
  try {
    const value = String(url || '').trim();
    const domain = new URL(/^https?:\/\//i.test(value) ? value : 'https://' + value).hostname.toLowerCase();
    return /^[a-z0-9-]+(?:\.[a-z0-9-]+)+$/.test(domain) ? domain : '';
  } catch { return ''; }
}

export const belongsToSite = (domain, base) => Boolean(domain && base && (domain === base || domain.endsWith('.' + base)));

export function gamSiteTargets(sites, domains) {
  const mainSites = new Map(sites.map(site => [siteDomain(site.url), site]).filter(([domain]) => domain));
  const targets = new Map(mainSites);
  for (const value of domains) {
    const domain = siteDomain(value);
    let parent = domain;
    while (parent && !mainSites.has(parent)) {
      const dot = parent.indexOf('.');
      parent = dot < 0 ? '' : parent.slice(dot + 1);
    }
    if (parent) targets.set(domain, mainSites.get(parent));
  }
  return targets;
}

export function gamBrowserSizes(items = []) {
  const special = { FLUID: 'fluid', INTERSTITIAL: 'out-of-page', NATIVE: 'native' };
  return [...new Set(items.flatMap(item => {
    if (item.environmentType && item.environmentType !== 'BROWSER') return [];
    const size = item.size || {};
    if (size.sizeType === 'PIXEL' && Number.isInteger(size.width) && Number.isInteger(size.height) && size.width > 0 && size.height > 0)
      return [size.width + 'x' + size.height];
    return special[size.sizeType] ? [special[size.sizeType]] : [];
  }))];
}
export const defaultBatchUnitTemplates = Object.freeze([
  { type: 'banner', suffix: 'detail_banner_01' },
  { type: 'banner', suffix: 'detail_banner_02' },
  { type: 'anchor', suffix: 'home_anchor_bottom_01' },
  { type: 'banner', suffix: 'home_banner_01' },
  { type: 'banner', suffix: 'home_banner_02' },
  { type: 'banner', suffix: 'home_banner_03' },
  { type: 'interstitial', suffix: 'home_interstitial_01' }
].map(template => Object.freeze(template)));
const placementNames = new Set(defaultBatchUnitTemplates.map(template => template.suffix));

export function gamPlacementLabel(value) {
  const original = String(value ?? '');
  const numbered = original.match(/^(.*)(\([2-9][0-9]*\)|\(1[0-9]+\))$/);
  const name = numbered?.[1] ?? original;
  const siteSuffix = name.match(/^(.+?)_([0-9a-f]{16}|[a-z0-9-]+(?:\.[a-z0-9-]+)+)(?:_[2-9][0-9]*|_1[0-9]+)?$/i);
  const datedName = name.match(/^\d{6}-[a-z0-9-]+(?:\.[a-z0-9-]+)+-(\w+)$/i);
  const placement = siteSuffix?.[1] ?? datedName?.[1];
  return placementNames.has(placement) ? placement + (numbered?.[2] ?? '') : original;
}

export function numberGamUnitCodes(items, existingCodes = [], existingNames = []) {
  const occupied = new Set(existingCodes.map(code => String(code).toLowerCase()));
  const names = new Set(existingNames.map(name => String(name).toLowerCase()));
  return items.map(item => {
    let code = item.code;
    for (let number = 2; occupied.has(code.toLowerCase()); number++) code = item.code + '_' + number;
    if (code.length > 100) throw new Error(code + ' 超过 GAM 广告单元代码的 100 字符上限');
    occupied.add(code.toLowerCase());
    let name = item.name;
    for (let number = 2; names.has(name.toLowerCase()); number++) name = item.name + '(' + number + ')';
    if (name.length > 255) throw new Error(name + ' 超过 GAM 广告单元名称的 255 字符上限');
    names.add(name.toLowerCase());
    return { ...item, code, name, baseCode: item.code, baseName: item.name };
  });
}

export function prepareGamUnitItems({ accountId, siteNames, sites, domainChoices, rows,
  description = '', adsenseEnabled = false, targetWindow = '' }) {
  if (!accountId || !siteNames.length) throw new Error('请选择账号和网站');
  if (!rows.length) throw new Error('请至少保留一个广告模板');
  const suffixes = rows.map(row => row.fixedSuffix);
  if (new Set(suffixes).size !== suffixes.length || suffixes.some(value => !placementNames.has(value)))
    throw new Error('请选择不同的新版广告版位');
  const targets = siteNames.flatMap(siteName => {
    const base = siteDomain(sites.find(item => item.name === siteName)?.url || '');
    if (!base) throw new Error('所选网站域名无效，请重新加载 GAM Sites');
    const selected = domainChoices[siteName]?.length ? domainChoices[siteName] : [base];
    return selected.map(value => {
      const domain = siteDomain(value);
      if (!belongsToSite(domain, base)) throw new Error('子网站必须属于所选主网站：' + base);
      return { siteName, domain };
    });
  });
  if (rows.length * targets.length > 100) throw new Error('每批最多创建 100 个广告单元');
  if (new Set(targets.map(item => item.domain)).size !== targets.length) throw new Error('同一域名只能选择一次');
  return targets.flatMap(({ siteName, domain }) => rows.map(row => {
    if (!row.sizes?.length) throw new Error('每个广告单元至少选择一个尺寸');
    const code = row.fixedSuffix + '_' + domain;
    if (code.length > 100) throw new Error(code + ' 超过 GAM 广告单元代码的 100 字符上限');
    return { gamAccountId: accountId, siteName, domain, code, name: code,
      sizes: [...row.sizes], description, adsenseEnabled, targetWindow };
  }));
}
