import { canVisit } from './navigation.js';
import { prepareReads } from './sessionFetch.js';
import { readCached } from './readCache.js';

export const defaultDimensions = admin => admin ? ['url','account','channel'] : ['url'];
export const previousMonth = (now = new Date()) => {
  const date = new Date(now.getFullYear(), now.getMonth() - 1, 1);
  return date.getFullYear() + '-' + String(date.getMonth() + 1).padStart(2, '0');
};

export function reportParams(admin, start, end, dims, page, pageSize, includeHistory, filters, extra = {}) {
  const active = Object.entries(filters).filter(([key,value]) =>
    String(value ?? '').trim() !== '' && (key !== 'domainMatch' || filters.domain?.trim()));
  const params = new URLSearchParams({
    start, end, dimensions:dims.join(','), page:String(page), pageSize:String(pageSize),
    ...(admin && !includeHistory ? {currentLinks:'1'} : {}),
    ...Object.fromEntries(active),
    ...extra
  });
  // Match the URL prewarmed per user by backend-go/prewarm.go. The Go handler
  // applies T+1 to detail rows independently of the optional aggregate fields.
  const now = new Date();
  const today = [now.getFullYear(), String(now.getMonth()+1).padStart(2,'0'), String(now.getDate()).padStart(2,'0')].join('-');
  if (end === today && start === today.slice(0,8)+'01' && page === 1 && pageSize === 50 &&
      params.get('dimensions') === defaultDimensions(admin).join(',') && params.get('source') === 'rest' &&
      (!admin || !includeHistory) && active.length === 1 && !Object.keys(extra).length) params.set('summary','1');
  return params;
}

export function monitorPaths(channelMode, {start,end,accountId,channelId,domain,page=1,alertsOnly,sort}) {
  const base = channelMode ? '/api/channel/regression/' : '/api/admin/regression/';
  const filters = new URLSearchParams();
  if (start && end) { filters.set('start',start); filters.set('end',end); }
  if (accountId) filters.set('accountId',accountId);
  if (!channelMode && channelId) filters.set('channelId',channelId);
  if (domain?.trim()) filters.set('domain',domain.trim());
  const income = new URLSearchParams(filters);
  income.set('page',page);
  income.set('checkpoints','1');
  if (!channelMode && alertsOnly) income.set('alertsOnly','1');
  if (sort) { income.set('sortBy',sort.key); income.set('sortDir',sort.direction); }
  return [base+'events?'+income,base+'coverage-events'+(filters.size ? '?'+filters : '')];
}

// Start only the selected route's first reads alongside its JS download.
// Never start writes, downloads or requests for secrets on navigation.
export function startViewReads(view,user,start,end,boot=false) {
  if (!canVisit(user,view)) return prepareReads([]);
  const admin = user.role === 'admin';
  const resources = (...names) => names.map(name => '/api/admin/'+name);
  const month = previousMonth();
  switch (view) {
    case 'dashboard': {
      const path = '/api/dashboard/highlights';
      const recent = Date.now() - readCached(user,path)?.savedAt < 10000;
      return prepareReads([...(boot ? [] : ['/api/dashboard?start='+start+'&end='+end+'&source=rest']),
        ...(recent ? [] : [path])]);
    }
    case 'reports':
      return prepareReads(['/api/reports?'+reportParams(admin,start,end,defaultDimensions(admin),1,50,false,{source:'rest'}),
        ...(admin ? resources('reports/filter-options?end='+end) : [])]);
    case 'regression': return prepareReads([...monitorPaths(false,{start,end}),...resources('regression/settings','gam-accounts','regression/channels')]);
    case 'channel-regression': return prepareReads(monitorPaths(true,{}));
    case 'gam': return prepareReads(resources('gam-accounts','channels','upstream-accounts','gam-sync/runs'));
    case 'ad-units': return prepareReads(resources('gam-accounts','gam-ad-units/domain-map','gam-ad-units'));
    case 'links': return prepareReads(resources('gam-accounts','link-metadata'));
    case 'channels': return prepareReads(resources('channels','gam-accounts','link-metadata','channel-registrations'));
    case 'settlement': return prepareReads(resources('billing?month='+month,'billing/channels?month='+month,
      'billing/reconciliation?month='+month,'billing/current-links'));
    case 'channel-billing': return prepareReads(['/api/channel/billing?month='+month]);
    case 'channel-links': return prepareReads(['/api/channel/domains']);
    case 'channel-contract': return prepareReads(['/api/channel/contract']);
    case 'bot-report': return prepareReads(resources('bot-report/settings'));
    case 'admins': return prepareReads(resources('users'));
    default: return prepareReads([]);
  }
}
