// GET /gam-accounts/{id}/site-domains returns strings, unlike /sites.
// Reject a malformed response before it can replace the last known catalog.
export function reportedDomainNames(response) {
  const items = response?.items;
  if (!Array.isArray(items) || items.some(domain => typeof domain !== 'string' || !domain.trim())) {
    throw new Error('invalid_site_domains_response');
  }
  return items;
}

export function siteReadIssue(account, error) {
  const code = account.networkCode || account.name;
  if (error.message.includes('gam_sites_adsense_invalid') || /AdSense account is invalid/i.test(error.message)) {
    return code + '：Google 提示 AdSense 账号无效，暂用已同步的链接和报表域名。恢复授权后可手动刷新。';
  }
  return code + '：GAM Sites 读取失败（' + error.message + '）';
}

export function hostname(value) {
  try {
    const text = String(value || '').trim();
    const host = new URL(/^https?:\/\//i.test(text) ? text : 'https://' + text).hostname.toLowerCase();
    return /^[a-z0-9-]+(?:\.[a-z0-9-]+)+$/.test(host) ? host : '';
  } catch { return ''; }
}

function nearestParent(domain, knownDomains) {
  for (let dot = domain.indexOf('.'); dot !== -1; dot = domain.indexOf('.', dot + 1)) {
    const parent = domain.slice(dot + 1);
    if (knownDomains.has(parent)) return parent;
  }
  return '';
}

export function parseSubsiteList(input, parent) {
  const domains = new Set(), invalid = [];
  const label = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
  for (const line of input.split(/[\n,，;；]+/).map(value => value.trim()).filter(Boolean)) {
    const host = line.toLowerCase().replace(/\.$/, '');
    if (!parent || !host.endsWith('.' + parent) || host.length > 253 || !host.split('.').every(part => label.test(part))) invalid.push(line);
    else domains.add(host);
  }
  return { domains: [...domains], invalid };
}
const multiPartSuffixes = new Set(['co.uk', 'com.cn', 'com.au', 'co.jp', 'co.kr']);

function mainDomain(domain) {
  const parts = domain.split('.');
  const count = multiPartSuffixes.has(parts.slice(-2).join('.')) ? 3 : 2;
  return parts.length > count ? parts.slice(-count).join('.') : domain;
}

export function catalogLinksForAccount(account, sites = []) {
  const byDomain = new Map();
  for (const site of sites) {
    const domain = hostname(site.url);
    if (domain) byDomain.set(domain, site);
  }
  const rows = new Map();
  for (const [domain, site] of byDomain) {
    const parent = nearestParent(domain, byDomain);
    const inferredType = domain === mainDomain(domain) ? 'main' : 'sub';
    rows.set(domain, {
      key: account.id + ':' + domain, domain, type: parent ? 'sub' : inferredType,
      parentDomain: parent, accountId: account.id,
      accountName: account.accountEmail || account.name, networkCode: account.networkCode,
      approval: String(site.approvalStatus || 'UNKNOWN').toUpperCase(), source: 'GAM Sites', siteName: site.name
    });
  }
  return [...rows.values()].sort((a, b) => a.domain.localeCompare(b.domain));
}

export function catalogLinksWithManual(account, sites = [], manualDomains = [], reportedDomains = [], includeReportOnly = false) {
  const gamDomains = new Set(sites.map(site => hostname(site.url)).filter(Boolean));
  const manual = new Set(manualDomains.map(hostname).filter(Boolean));
  const reported = new Set(reportedDomains.map(hostname).filter(domain =>
    domain && (nearestParent(domain, gamDomains) || (includeReportOnly && !/^\d+(?:\.\d+){3}$/.test(domain)))));
  const combined = [...manual].map(domain => ({ url: domain, name: '' }))
    .concat([...reported].map(domain => ({ url: domain, name: '' })), sites);
  return catalogLinksForAccount(account, combined).map(row => ({
    ...row, reported: reported.has(row.domain), source: gamDomains.has(row.domain) ? 'GAM Sites'
      : reported.has(row.domain) ? 'GAM 报表' : '本地新增',
    reportOnly: !gamDomains.has(row.domain) && !manual.has(row.domain) && !nearestParent(row.domain, gamDomains),
    isManual: manual.has(row.domain) && !gamDomains.has(row.domain)
  }));
}

export function approvedLinksForAccount(account, sites = []) {
  return catalogLinksForAccount(account, sites)
    .filter(row => row.approval === 'APPROVED');
}

export function assignmentSiteStatus(row) {
  if (row.source !== 'GAM Sites') return row.source;
  const labels = {
    APPROVED: '准备就绪',
    UNCHECKED: '正在准备',
    DISAPPROVED: '需要注意',
    REQUIRES_REVIEW: '需要注意（需重新提交）',
    DRAFT: '草稿',
    UNKNOWN: '状态未知',
    SITE_APPROVAL_STATUS_UNSPECIFIED: '状态未知'
  };
  return labels[row.approval] || row.approval;
}
