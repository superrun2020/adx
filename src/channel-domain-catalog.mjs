import { catalogLinksWithManual } from './link-catalog.mjs';
import { mainDomainOf } from './gam-unit-domains.mjs';

const beijingDate = new Intl.DateTimeFormat('sv-SE', {timeZone:'Asia/Shanghai'});

export function matchingDomainAssignment(domain, assignments, date = beijingDate.format(new Date())) {
  const host = String(domain || '').trim().toLowerCase().replace(/\.$/, '');
  return assignments.filter(item => {
    const root = String(item.rootDomain || '').toLowerCase();
    return item.effectiveFrom <= date && (host === root || host.endsWith('.' + root));
  }).sort((a, b) => b.rootDomain.length - a.rootDomain.length || b.effectiveFrom.localeCompare(a.effectiveFrom))[0];
}

export function resolveChannelAssignment(account, metadata, fallback, channelNames = new Map(), domainOverride = null, reported = true) {
  const unassigned = { channelId: null, channelName: '', assignmentSource: '' };
  if (Number(metadata?.channelAssigned) && !Number(metadata.channelId)) return unassigned;
  if (Number(metadata?.channelAssigned) && Number(metadata.channelId)) {
    const channelId = Number(metadata.channelId);
    return { channelId, channelName: metadata.channelName || channelNames.get(channelId) || '', assignmentSource: '渠道管理分配' };
  }
  if (Number(domainOverride?.channelId)) {
    const channelId = Number(domainOverride.channelId);
    return { channelId, channelName: domainOverride.channelName || channelNames.get(channelId) || '', assignmentSource: '域名专属归属' };
  }
  if (reported && Number(account?.channelLocked) && Number(account?.channelId)) {
    const channelId = Number(account.channelId);
    return { channelId, channelName: channelNames.get(channelId) || '', assignmentSource: '账号关联' };
  }
  const channelId = Number(metadata?.channelId || fallback?.channelId || (reported && account?.channelId) || 0);
  if (!channelId) return { channelId: null, channelName: '', assignmentSource: '' };
  const assignmentSource = metadata?.channelId ? '链接管理' : fallback?.channelId ? '域名归属' : '账号同步映射';
  const channelName = (metadata?.channelId ? metadata.channelName : fallback?.channelId ? fallback.channelName : '') || channelNames.get(channelId) || '';
  return { channelId, channelName, assignmentSource };
}

export function channelCatalogRows(accounts, sitesByAccount, reportedByAccount, metadata, assignments, domainAssignments = []) {
  const saved = new Map(metadata.map(row => [row.networkCode + ':' + row.domain, row]));
  const localDomains = new Map();
  for (const row of metadata) {
    if (!localDomains.has(row.networkCode)) localDomains.set(row.networkCode, []);
    localDomains.get(row.networkCode).push(row.domain);
  }
  const assigned = new Map(assignments.map(row => [(row.gamAccountId || '') + ':' + row.domain, row]));
  const catalog = [];
  for (const account of accounts) {
    if (account.status !== 'active') continue;
    const savedDomains = [...(localDomains.get(account.networkCode) || []), ...assignments.filter(item=>Number(item.gamAccountId)===Number(account.id)).map(item=>item.domain)];
    const rows = catalogLinksWithManual(account, sitesByAccount[account.id] || [],
      savedDomains, reportedByAccount[account.id] || [], true);
    for (const row of rows) {
      const meta = saved.get(row.networkCode + ':' + row.domain);
      const fallback = assigned.get(account.id + ':' + row.domain) || assigned.get(':' + row.domain);
      const override = matchingDomainAssignment(row.domain, domainAssignments);
      const { channelId, assignmentSource } = resolveChannelAssignment(account, meta, fallback, new Map(), override, row.reported);
      const assignedOwner = resolveChannelAssignment(null, meta, fallback, new Map(), override);
      catalog.push({...row,owner:channelId,assignmentSource,assignedOwner:assignedOwner.channelId,
        systemDomain:Boolean(meta || fallback || override),isSubdomain:mainDomainOf(row.domain)!==row.domain,txt:meta?.adxTxt || ''});
    }
  }
  return catalog.sort((a,b)=>a.domain.localeCompare(b.domain)||a.networkCode.localeCompare(b.networkCode));
}

export function groupCatalogRows(catalog, directory = false) {
  const byChannel=new Map();
  for (const row of catalog) {
    const key=directory ? row.isSubdomain && row.assignedOwner : row.owner;
    if (!key) continue;
    if (!byChannel.has(key)) byChannel.set(key,[]);
    byChannel.get(key).push(row);
  }
  return byChannel;
}

export function channelGAMDomains(...args) {
  return groupCatalogRows(channelCatalogRows(...args));
}
