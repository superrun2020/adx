import { adUnitResource, buildGamAdUnit, createGamAdUnit, findGamAdUnitByCode, findGamAdUnitByName, gamApiRequest, gamSiteResource, getGamAdUnit, getGamSite, listGamAdUnits, listGamAdUnitSizes, listGamSites, parseGamAdUnitSizes } from './gam-beta.mjs';
import { canView } from './admin-permissions.mjs';

function siteDomain(value) {
  const raw = String(value || '').trim();
  try {
    const hostname = new URL(/^https?:\/\//i.test(raw) ? raw : 'https://' + raw).hostname.toLowerCase();
    if (/^(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:[a-z]{2,63}|xn--[a-z0-9-]{2,59})$/.test(hostname)) return hostname;
  } catch {}
  throw new Error('invalid_gam_site_url');
}

function selectedSiteDomain(siteUrl, selected) {
  const base = siteDomain(siteUrl);
  const domain = selected ? siteDomain(selected) : base;
  if (domain !== base && !domain.endsWith('.' + base)) throw new Error('invalid_gam_site_domain');
  return domain;
}

function sameRemoteAdUnit(remote, expected) {
  const sizeKey = unit => JSON.stringify((unit.adUnitSizes || []).map(entry => [
    Number(entry.size?.width), Number(entry.size?.height), entry.size?.sizeType, entry.environmentType
  ]).sort());
  return remote.parentAdUnit === expected.parentAdUnit && remote.displayName === expected.displayName &&
    remote.adUnitCode === expected.adUnitCode && sizeKey(remote) === sizeKey(expected);
}

async function rootAdUnit(network, token) {
  const result = await gamApiRequest(network, token, 'networks/' + network);
  if (result.name !== 'networks/' + network) throw new Error('gam_root_ad_unit_unavailable');
  try { return adUnitResource(result.effectiveRootAdUnit, network); }
  catch { throw new Error('gam_root_ad_unit_unavailable'); }
}

export function registerGamRoutes(app, { db, requireAuth, requireAdmin, encryptCredential, tokenFor, gamSync, audit, onScheduledSync = async () => {} }) {
  const publishing = new Set();
  const creating = new Set();
  let scheduledSyncRunning = false;
  const account = id => {
    const number = Number(id);
    return Number.isSafeInteger(number) && number > 0 ? db.prepare('SELECT * FROM soap_accounts WHERE id=?').get(number) : null;
  };
  const accountColumns = 'id,name,network_code networkCode,account_email accountEmail,advertiser,bd,advertiser_share_percent advertiserSharePercent,operation_status operationStatus,enabled,notes,CASE WHEN length(credential_ciphertext)>0 THEN 1 ELSE 0 END credentialConfigured,status,last_test_at lastTestAt,last_test_status lastTestStatus,last_test_summary lastTestSummary,rest_report_name reportName,rest_channel_id channelId,rest_upstream_account_id upstreamAccountId,rest_money_divisor moneyDivisor,rest_sync_enabled syncEnabled,rest_last_preview_at lastPreviewAt,rest_last_preview_rows lastPreviewRows,rest_network_timezone timeZone,channel_locked_to_account channelLocked,CASE WHEN length(rest_report_name)>0 AND rest_upstream_account_id IS NOT NULL THEN 1 ELSE 0 END reportConfigured,created_at createdAt';
  const restrictedAccountColumns = 'id,name,network_code networkCode,status,enabled,rest_channel_id channelId,rest_network_timezone timeZone,channel_locked_to_account channelLocked,CASE WHEN length(rest_report_name)>0 AND rest_upstream_account_id IS NOT NULL THEN 1 ELSE 0 END reportConfigured';
  const publicAccount = id => db.prepare('SELECT ' + accountColumns + ' FROM soap_accounts WHERE id=?').get(id);
  const metadata = body => {
    const email = String(body?.accountEmail || '').trim();
    const advertiser = String(body?.advertiser || '').trim();
    const bd = String(body?.bd || '').trim();
    const share = body?.advertiserSharePercent == null ? 0 : Number(body.advertiserSharePercent);
    const operation = String(body?.operationStatus || 'unknown').trim();
    const enabled = body?.enabled === undefined ? 1 : typeof body.enabled === 'boolean' ? Number(body.enabled) : null;
    const notes = String(body?.notes || '').trim();
    if ((email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) || advertiser.length > 200 || bd.length > 200 ||
        notes.length > 2000 || !Number.isFinite(share) || share < 0 || share > 100 ||
        !['normal', 'limited', 'unavailable', 'unknown'].includes(operation) || enabled === null) throw new Error('invalid_gam_account_metadata');
    return { email, advertiser, bd, share, operation, enabled, notes };
  };
  const route = fn => (req, res) => Promise.resolve().then(() => fn(req, res)).catch(error => {
    const detail = String(error.message || error).slice(0, 500);
    const status = /^(invalid_|unsupported_|duplicate_|rest_report_not_configured|rest_report_mapping_inactive|rest_preview_required)/.test(detail) ? 400
      : /busy|already_created|already_exists|_mismatch/.test(detail) ? 409
      : /^(gam_http_|oauth_)/.test(detail) ? 502 : 500;
    res.status(status).json({ ok: false, error: detail });
  });

  app.get('/api/admin/gam-accounts', requireAuth, requireAdmin, (req, res) => {
    const columns = canView(req.user, 'gam') ? accountColumns : restrictedAccountColumns;
    res.json({ ok: true, items: db.prepare('SELECT ' + columns + ' FROM soap_accounts ORDER BY id DESC').all() });
  });

  app.post('/api/admin/gam-accounts', requireAuth, requireAdmin, route((req, res) => {
    const name = String(req.body?.name || '').trim();
    const networkCode = String(req.body?.networkCode || '').trim();
    const credentials = req.body?.credentials;
    if (!name || name.length > 200 || !/^\d{6,}$/.test(networkCode) || !credentials || typeof credentials !== 'object' ||
        !credentials.client_email || !credentials.private_key) throw new Error('invalid_gam_account');
    const meta = metadata(req.body);
    const cipher = encryptCredential(credentials);
    db.prepare("INSERT INTO soap_accounts(name,network_code,credential_ciphertext,account_email,advertiser,bd,advertiser_share_percent,operation_status,enabled,notes,created_by) VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(network_code) DO UPDATE SET name=excluded.name,credential_ciphertext=excluded.credential_ciphertext,status='untested',last_test_at=NULL,last_test_status=NULL,last_test_summary='',rest_report_name='',rest_sync_enabled=0,rest_last_preview_at=NULL,rest_last_preview_rows=0,updated_at=CURRENT_TIMESTAMP")
      .run(name, networkCode, cipher, meta.email, meta.advertiser, meta.bd, meta.share, meta.operation, meta.enabled, meta.notes, req.user.email);
    const id = accountByCode(networkCode).id;
    audit(req.user.email, 'gam_account.save', 'gam_account', id, JSON.stringify({ name, networkCode }), req.ip);
    res.json({ ok: true, item: publicAccount(id) });
  }));
  function accountByCode(networkCode) {
    return db.prepare('SELECT id FROM soap_accounts WHERE network_code=?').get(networkCode);
  }

  app.put('/api/admin/gam-accounts/:id', requireAuth, requireAdmin, route((req, res) => {
    const before = account(req.params.id);
    if (!before) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    const name = String(req.body?.name || '').trim();
    const networkCode = String(req.body?.networkCode || '').trim();
    if (!name || name.length > 200 || !/^\d{6,}$/.test(networkCode)) throw new Error('invalid_gam_account');
    if (networkCode !== before.network_code) throw new Error('invalid_gam_network_change');
    if (db.prepare('SELECT id FROM soap_accounts WHERE network_code=? AND id<>?').get(networkCode, before.id)) throw new Error('duplicate_gam_network_code');
    const meta = metadata(req.body);
    let cipher = before.credential_ciphertext;
    let reset = false;
    if (Object.hasOwn(req.body || {}, 'credentials')) {
      const credentials = req.body.credentials;
      if (!credentials || typeof credentials !== 'object' || !credentials.client_email || !credentials.private_key) throw new Error('invalid_gam_account_credentials');
      cipher = encryptCredential(credentials);
      reset = true;
    }
    db.exec('BEGIN IMMEDIATE');
    try {
      db.prepare('UPDATE soap_accounts SET name=?,network_code=?,account_email=?,advertiser=?,bd=?,advertiser_share_percent=?,operation_status=?,enabled=?,notes=?,credential_ciphertext=?,rest_sync_enabled=CASE WHEN ?=1 OR ?=0 THEN 0 ELSE rest_sync_enabled END,updated_at=CURRENT_TIMESTAMP WHERE id=?')
        .run(name, networkCode, meta.email, meta.advertiser, meta.bd, meta.share, meta.operation, meta.enabled, meta.notes, cipher, Number(reset), meta.enabled, before.id);
      if (reset) db.prepare("UPDATE soap_accounts SET status='untested',last_test_at=NULL,last_test_status=NULL,last_test_summary='',rest_report_name='',rest_last_preview_at=NULL,rest_last_preview_rows=0 WHERE id=?").run(before.id);
      db.exec('COMMIT');
    } catch (error) { db.exec('ROLLBACK'); throw error; }
    audit(req.user.email, 'gam_account.update', 'gam_account', before.id, JSON.stringify({ name, networkCode, enabled:meta.enabled, connectionReset:reset }), req.ip);
    res.json({ ok: true, item: publicAccount(before.id) });
  }));

  app.post('/api/admin/gam-accounts/:id/test', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    try {
      const network = await gamSync.test(item);
      db.prepare("UPDATE soap_accounts SET status='active',last_test_at=CURRENT_TIMESTAMP,last_test_status='success',last_test_summary=?,rest_network_timezone=?,updated_at=CURRENT_TIMESTAMP WHERE id=?")
        .run('连接成功：' + (network.displayName || network.name), network.timeZone, item.id);
      audit(req.user.email, 'gam_account.test', 'gam_account', item.id, 'success', req.ip);
      res.json({ ok: true, network, item: publicAccount(item.id) });
    } catch (error) {
      const detail = String(error.message).slice(0, 500);
      db.prepare("UPDATE soap_accounts SET status='error',rest_sync_enabled=0,last_test_at=CURRENT_TIMESTAMP,last_test_status='failed',last_test_summary=?,updated_at=CURRENT_TIMESTAMP WHERE id=?")
        .run(detail, item.id);
      audit(req.user.email, 'gam_account.test', 'gam_account', item.id, detail, req.ip);
      throw error;
    }
  }));

  app.post('/api/admin/gam-accounts/:id/report', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active') throw new Error('invalid_gam_account_status');
    const channelId = Number(req.body?.channelId), upstreamAccountId = Number(req.body?.upstreamAccountId);
    const moneyDivisor = Number(req.body?.moneyDivisor);
    if (!Number.isSafeInteger(channelId) || !Number.isSafeInteger(upstreamAccountId)) throw new Error('invalid_rest_report_mapping');
    const configured = await gamSync.configure(item, { channelId, upstreamAccountId, moneyDivisor }, req.user.email);
    res.json({ ok: true, configured, item: publicAccount(item.id) });
  }));

  app.post('/api/admin/gam-accounts/:id/preview', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active') throw new Error('invalid_gam_account_status');
    const preview = await gamSync.execute(item, { start: req.body?.start, end: req.body?.end });
    audit(req.user.email, 'gam.report_preview', 'gam_account', item.id, JSON.stringify({ start: preview.start, end: preview.end, rows: preview.rows, revenue: preview.revenue }), req.ip);
    res.json({ ok: true, preview, item: publicAccount(item.id) });
  }));

  app.post('/api/admin/gam-accounts/:id/activate', requireAuth, requireAdmin, route((req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active' || item.enabled !== 1) throw new Error('invalid_gam_account_status');
    gamSync.activate(item, req.user.email);
    res.json({ ok: true, item: publicAccount(item.id) });
  }));

  app.post('/api/admin/gam-accounts/:id/pause', requireAuth, requireAdmin, route((req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    gamSync.pause(item, req.user.email);
    res.json({ ok: true, item: publicAccount(item.id) });
  }));

  app.post('/api/admin/gam-accounts/:id/sync-now', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active' || item.rest_sync_enabled !== 1 || item.enabled !== 1) throw new Error('invalid_gam_account_status');
    const result = await gamSync.execute(item, { start: req.body?.start, end: req.body?.end, write: true });
    audit(req.user.email, 'gam.sync_manual', 'gam_account', item.id, JSON.stringify({ start: result.start, end: result.end, rows: result.rows }), req.ip);
    res.json({ ok: true, result });
  }));

  app.get('/api/admin/gam-sync/runs', requireAuth, requireAdmin, (_req, res) => {
    res.json({ ok: true, items: db.prepare('SELECT r.id,r.soap_account_id gamAccountId,s.name gamAccountName,r.window_start windowStart,r.window_end windowEnd,r.status,r.stage,r.rows_read rowsRead,r.rows_written rowsWritten,r.timings_json timingsJson,r.error,r.started_at startedAt,r.finished_at finishedAt FROM soap_sync_runs r JOIN soap_accounts s ON s.id=r.soap_account_id ORDER BY r.id DESC LIMIT 100').all() });
  });

  app.get('/api/admin/gam-accounts/:id/ad-units', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active') throw new Error('invalid_gam_account_status');
    const pageToken = String(req.query.pageToken || '');
    const search = String(req.query.search || '').trim();
    const statuses = String(req.query.statuses || '').split(',').filter(Boolean);
    if (search.length > 100 || statuses.some(status => !['ACTIVE', 'INACTIVE', 'ARCHIVED'].includes(status)) ||
        statuses.length > 2 || (statuses.length === 2 && statuses.join(',') !== 'ACTIVE,INACTIVE'))
      throw new Error('invalid_ad_unit_filter');
    const filters = [];
    if (search) filters.push('displayName = ' + JSON.stringify('*' + search.replaceAll('*', '') + '*'));
    if (statuses.length === 1) filters.push('status = ' + statuses[0]);
    if (statuses.length === 2) filters.push('status != ARCHIVED');
    const result = await listGamAdUnits(item.network_code, await tokenFor(item), { pageToken, pageSize: 100, filter: filters.join(' AND ') });
    res.json({ ok: true, items: (result.adUnits || []).map(unit => ({ name: unit.name, displayName: unit.displayName, adUnitCode: unit.adUnitCode, parentAdUnit: unit.parentAdUnit, status: unit.status, adUnitSizes: unit.adUnitSizes || [], description: unit.description, appliedAdsenseEnabled: unit.appliedAdsenseEnabled, appliedTargetWindow: unit.appliedTargetWindow })), nextPageToken: result.nextPageToken || '' });
  }));

  const remoteUnit = async (req, requireEnabled = false) => {
    const item = account(req.params.id);
    if (!item || item.status !== 'active' || (requireEnabled && item.enabled !== 1)) throw new Error('invalid_gam_account_status');
    if (!/^\d+$/.test(req.params.unitId) || req.params.unitId === '0') throw new Error('invalid_ad_unit_resource');
    const name = adUnitResource('networks/' + item.network_code + '/adUnits/' + req.params.unitId, item.network_code);
    const token = await tokenFor(item);
    const unit = await getGamAdUnit(item.network_code, token, name);
    if (unit.name !== name) throw new Error('invalid_ad_unit_resource');
    return { item, name, token, unit };
  };

  app.get('/api/admin/gam-accounts/:id/ad-units/:unitId', requireAuth, requireAdmin, route(async (req, res) => {
    res.json({ ok: true, item: (await remoteUnit(req)).unit });
  }));

  app.patch('/api/admin/gam-accounts/:id/ad-units/:unitId', requireAuth, requireAdmin, route(async (req, res) => {
    const { item, name, token, unit } = await remoteUnit(req, true);
    if (name === await rootAdUnit(item.network_code, token) || unit.status === 'ARCHIVED')
      throw new Error('invalid_ad_unit_update');
    const input = req.body;
    const allowed = ['displayName', 'description', 'sizes', 'adsenseEnabled', 'targetWindow'];
    if (!input || Array.isArray(input) || typeof input !== 'object' ||
        Object.keys(input).some(key => !allowed.includes(key))) throw new Error('invalid_ad_unit_update');
    const patch = { name }, mask = [];
    if (Object.hasOwn(input, 'displayName')) {
      if (typeof input.displayName !== 'string' || !input.displayName.trim() || input.displayName.trim().length > 255)
        throw new Error('invalid_ad_unit_display_name');
      const displayName = input.displayName.trim();
      if (displayName !== unit.displayName) {
        const match = await findGamAdUnitByName(item.network_code, token, displayName);
        if (match && match.name !== name) throw new Error('ad_unit_name_already_exists_in_gam');
      }
      patch.displayName = displayName; mask.push('displayName');
    }
    if (Object.hasOwn(input, 'description')) {
      if (typeof input.description !== 'string' || input.description.length > 65535)
        throw new Error('invalid_ad_unit_description');
      patch.description = input.description; mask.push('description');
    }
    if (Object.hasOwn(input, 'sizes')) {
      const browser = parseGamAdUnitSizes(input.sizes);
      patch.adUnitSizes = [...browser, ...(unit.adUnitSizes || []).filter(size => size.environmentType !== 'BROWSER')];
      mask.push('adUnitSizes');
    }
    if (Object.hasOwn(input, 'adsenseEnabled')) {
      if (typeof input.adsenseEnabled !== 'boolean') throw new Error('invalid_ad_unit_adsense');
      patch.appliedAdsenseEnabled = input.adsenseEnabled; mask.push('appliedAdsenseEnabled');
    }
    if (Object.hasOwn(input, 'targetWindow')) {
      if (!['TOP', 'BLANK'].includes(input.targetWindow)) throw new Error('invalid_ad_unit_target_window');
      patch.appliedTargetWindow = input.targetWindow; mask.push('appliedTargetWindow');
    }
    if (!mask.length) throw new Error('invalid_ad_unit_update');
    const updated = await gamApiRequest(item.network_code, token, name, {
      method:'PATCH', query:{ updateMask:mask.join(',') }, body:patch
    });
    if (updated.name !== name) throw new Error('gam_ad_unit_update_mismatch');
    audit(req.user.email, 'gam.ad_unit_update', 'gam_ad_unit', name,
      JSON.stringify({ networkCode:item.network_code, before:unit, after:updated, updateMask:mask }), req.ip);
    res.json({ ok:true, item:updated });
  }));

  app.post('/api/admin/gam-accounts/:id/ad-units/batch-archive', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item || item.status !== 'active' || item.enabled !== 1) throw new Error('invalid_gam_account_status');
    const names = req.body?.names;
    if (!Array.isArray(names) || !names.length || names.length > 100 ||
        names.some(name => typeof name !== 'string' || !/^networks\/\d+\/adUnits\/\d+$/.test(name)) ||
        new Set(names).size !== names.length) throw new Error('invalid_ad_unit_archive');
    for (const name of names) adUnitResource(name, item.network_code);
    const token = await tokenFor(item);
    if (names.includes(await rootAdUnit(item.network_code, token))) throw new Error('invalid_ad_unit_archive');
    await gamApiRequest(item.network_code, token, 'networks/' + item.network_code + '/adUnits:batchArchive', {
      method:'POST', body:{ names }
    });
    audit(req.user.email, 'gam.ad_unit_archive', 'gam_ad_unit', item.network_code,
      JSON.stringify({ networkCode:item.network_code, names }), req.ip);
    res.json({ ok:true, archived:names.length });
  }));

  app.post('/api/admin/gam-accounts/:id/ad-units/batch-activate', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item || item.status !== 'active' || item.enabled !== 1) throw new Error('invalid_gam_account_status');
    const names = req.body?.names;
    if (!Array.isArray(names) || !names.length || names.length > 100 ||
        names.some(name => typeof name !== 'string' || !/^networks\/\d+\/adUnits\/\d+$/.test(name)) ||
        new Set(names).size !== names.length) throw new Error('invalid_ad_unit_activate');
    for (const name of names) adUnitResource(name, item.network_code);
    const token = await tokenFor(item);
    if (names.includes(await rootAdUnit(item.network_code, token))) throw new Error('invalid_ad_unit_activate');
    await gamApiRequest(item.network_code, token, 'networks/' + item.network_code + '/adUnits:batchActivate', {
      method:'POST', body:{ names }
    });
    audit(req.user.email, 'gam.ad_unit_activate', 'gam_ad_unit', item.network_code,
      JSON.stringify({ networkCode:item.network_code, names }), req.ip);
    res.json({ ok:true, activated:names.length });
  }));

  app.get('/api/admin/gam-accounts/:id/ad-unit-sizes', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active') throw new Error('invalid_gam_account_status');
    const result = await listGamAdUnitSizes(item.network_code, await tokenFor(item), {
      pageToken: String(req.query.pageToken || ''), pageSize: 100
    });
    res.json({ ok: true, items: result.adUnitSizes || [], nextPageToken: result.nextPageToken || '' });
  }));

  app.get('/api/admin/gam-accounts/:id/sites', requireAuth, requireAdmin, route(async (req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active') throw new Error('invalid_gam_account_status');
    const pageToken = String(req.query.pageToken || '');
    const result = await listGamSites(item.network_code, await tokenFor(item), { pageToken, pageSize: 100 });
    res.json({ ok: true, items: (result.sites || []).map(site => ({
      name: site.name, url: site.url, approvalStatus: site.approvalStatus, childNetworkCode: site.childNetworkCode
    })), nextPageToken: result.nextPageToken || '' });
  }));

  app.get('/api/admin/gam-accounts/:id/site-domains', requireAuth, requireAdmin, route((req, res) => {
    const item = account(req.params.id);
    if (!item) return res.status(404).json({ ok: false, error: 'gam_account_not_found' });
    if (item.status !== 'active') throw new Error('invalid_gam_account_status');
    const prefix = 'gam-rest:' + item.network_code;
    // This catalog lists websites discovered through GAM's SITE dimension.
    // Ad-unit creation metadata and guessed names are separate concepts.
    const rows = db.prepare("WITH reported AS (SELECT url AS siteUrl, " +
      "CASE WHEN json_valid(raw_json) THEN json_extract(raw_json, '$.dimensionValues[2].stringValue') END AS reportSite " +
      "FROM revenue_facts WHERE source_file>=? AND source_file<? AND url<>'') " +
      "SELECT DISTINCT siteUrl, reportSite FROM reported WHERE reportSite IS NOT NULL ORDER BY siteUrl")
      .all(prefix + ':', prefix + ';');
    const items = [...new Set(rows.flatMap(row => {
      try {
        const site = row.reportSite;
        // Link management accepts only the host explicitly present in the REST
        // report's SITE dimension. Never infer one from an ad-unit name.
        if (typeof site !== 'string' || !site.trim() || siteDomain(site) !== siteDomain(row.siteUrl)) return [];
        return [siteDomain(site)];
      } catch { return []; }
    }))];
    res.json({ ok: true, items });
  }));

  const linkFields = input => {
    const gamAccount = account(input?.gamAccountId);
    if (!gamAccount || gamAccount.status !== 'active') throw new Error('invalid_gam_account_status');
    let domain;
    try { domain = siteDomain(input?.domain); } catch { throw new Error('invalid_link_domain'); }
    if (input?.monitorDomains != null && !Array.isArray(input.monitorDomains)) throw new Error('invalid_monitor_domain');
    if ((input?.monitorDomains || []).length > 20) throw new Error('invalid_monitor_domain');
    let monitors;
    try { monitors = [...new Set((input?.monitorDomains || []).map(siteDomain))]; }
    catch { throw new Error('invalid_monitor_domain'); }
    const notes = String(input?.notes || '').trim();
    if (notes.length > 2000) throw new Error('invalid_link_metadata');
    let channelId = null;
    if (input?.channelId != null) {
      channelId = Number(input.channelId);
      if (!Number.isSafeInteger(channelId) || channelId <= 0 ||
          !db.prepare("SELECT id FROM channels WHERE id=? AND status='active'").get(channelId)) throw new Error('invalid_channel_id');
    }
    return { gamAccount, network: gamAccount.network_code, domain, monitors: JSON.stringify(monitors), channelId, notes };
  };
  const rootDomain = domain => {
    const parts = domain.split('.');
    const count = new Set(['co.uk', 'com.cn', 'com.au', 'co.jp', 'co.kr']).has(parts.slice(-2).join('.')) ? 3 : 2;
    return parts.slice(-count).join('.');
  };
  app.get('/api/admin/link-metadata', requireAuth, requireAdmin, route((req, res) => {
    const fields = canView(req.user, 'links')
      ? "m.network_code networkCode,m.domain,m.is_manual isManual,m.monitor_domains_json monitorDomainsJson,m.channel_id channelId,COALESCE(c.name,'') channelName,m.notes"
      : 'm.network_code networkCode,m.domain,m.is_manual isManual,m.channel_id channelId';
    res.json({ ok: true,
      items: db.prepare('SELECT ' + fields + ' FROM link_metadata m LEFT JOIN channels c ON c.id=m.channel_id ORDER BY m.network_code,m.domain').all(),
      channels: db.prepare("SELECT id,name FROM channels WHERE status='active' ORDER BY name").all(),
      assignments: db.prepare("SELECT cd.domain,c.id channelId,c.name channelName FROM channel_domains cd JOIN channels c ON c.id=cd.channel_id WHERE c.status='active' ORDER BY cd.domain").all()
    });
  }));
  app.post('/api/admin/link-metadata', requireAuth, requireAdmin, route((req, res) => {
    const fields = linkFields(req.body);
    if (db.prepare('SELECT 1 FROM link_metadata WHERE network_code=? AND domain=?').get(fields.network, fields.domain))
      throw new Error('link_already_exists');
    try {
      db.exec('BEGIN IMMEDIATE');
      const root = rootDomain(fields.domain);
      if (root !== fields.domain) db.prepare('INSERT OR IGNORE INTO link_metadata(network_code,domain,is_manual,updated_by) VALUES(?,?,1,?)')
        .run(fields.network, root, req.user.email);
      db.prepare('INSERT INTO link_metadata(network_code,domain,is_manual,monitor_domains_json,channel_id,notes,updated_by) VALUES(?,?,1,?,?,?,?)')
        .run(fields.network, fields.domain, fields.monitors, fields.channelId, fields.notes, req.user.email);
      db.exec('COMMIT');
    } catch (error) {
      db.exec('ROLLBACK');
      if (/unique/i.test(String(error.message))) throw new Error('link_already_exists');
      throw error;
    }
    audit(req.user.email, 'gam.link_create', 'link', fields.network + ':' + fields.domain, '{}', req.ip);
    res.status(201).json({ ok: true });
  }));
  app.put('/api/admin/link-metadata', requireAuth, requireAdmin, route(async (req, res) => {
    const fields = linkFields(req.body);
    let originalDomain;
    try { originalDomain = siteDomain(req.body?.originalDomain); } catch { throw new Error('invalid_link_domain'); }
    const originalNetwork = String(req.body?.originalNetworkCode || '').trim();
    const existing = db.prepare('SELECT is_manual isManual FROM link_metadata WHERE network_code=? AND domain=?')
      .get(originalNetwork, originalDomain);
    if (existing?.isManual === 1 && !req.body?.siteName) {
      if ((originalNetwork !== fields.network || originalDomain !== fields.domain) &&
          db.prepare('SELECT 1 FROM link_metadata WHERE network_code=? AND domain=?').get(fields.network, fields.domain))
        throw new Error('link_already_exists');
      try {
        db.prepare('UPDATE link_metadata SET network_code=?,domain=?,monitor_domains_json=?,channel_id=?,notes=?,updated_by=?,updated_at=CURRENT_TIMESTAMP WHERE network_code=? AND domain=? AND is_manual=1')
          .run(fields.network, fields.domain, fields.monitors, fields.channelId, fields.notes, req.user.email, originalNetwork, originalDomain);
      } catch (error) { if (/unique/i.test(String(error.message))) throw new Error('link_already_exists'); throw error; }
    } else {
      if (originalNetwork !== fields.network || originalDomain !== fields.domain) throw new Error('invalid_gam_site_move');
      const siteName = gamSiteResource(req.body?.siteName, fields.network);
      const site = await getGamSite(fields.network, await tokenFor(fields.gamAccount), siteName);
      if (site.name !== siteName || siteDomain(site.url) !== fields.domain) throw new Error('invalid_gam_site_domain');
      db.prepare("INSERT INTO link_metadata(network_code,domain,is_manual,monitor_domains_json,channel_id,notes,updated_by) VALUES(?,?,0,?,?,?,?) ON CONFLICT(network_code,domain) DO UPDATE SET is_manual=0,monitor_domains_json=excluded.monitor_domains_json,channel_id=excluded.channel_id,notes=excluded.notes,updated_by=excluded.updated_by,updated_at=CURRENT_TIMESTAMP")
        .run(fields.network, fields.domain, fields.monitors, fields.channelId, fields.notes, req.user.email);
    }
    audit(req.user.email, 'gam.link_update', 'link', fields.network + ':' + fields.domain, '{}', req.ip);
    res.json({ ok: true });
  }));

  const creation = id => {
    const number = Number(id);
    return Number.isSafeInteger(number) && number > 0 ? db.prepare('SELECT * FROM gam_ad_unit_creations WHERE id=?').get(number) : null;
  };
  const publicCreation = id => db.prepare('SELECT id,gam_account_id gamAccountId,network_code networkCode,site_name siteName,site_url siteUrl,domain,parent_ad_unit parentAdUnit,display_name displayName,ad_unit_code adUnitCode,sizes_json sizesJson,description,adsense_enabled adsenseEnabled,target_window targetWindow,status,provider_id providerId,publish_error publishError,created_at createdAt,published_at publishedAt FROM gam_ad_unit_creations WHERE id=?').get(id);
  const saveCreated = (row, remote, actor, ip) => {
    adUnitResource(remote.name, row.network_code);
    if ((remote.adUnitCode && remote.adUnitCode !== row.ad_unit_code) ||
        (remote.parentAdUnit && remote.parentAdUnit !== row.parent_ad_unit)) throw new Error('created_ad_unit_mismatch');
    db.exec('BEGIN IMMEDIATE');
    try {
      db.prepare("UPDATE gam_ad_unit_creations SET status='created',provider_id=?,publish_error='',published_at=CURRENT_TIMESTAMP WHERE id=?")
        .run(remote.name, row.id);
      if (row.domain && row.domain !== siteDomain(row.site_url)) {
        db.prepare('INSERT INTO link_metadata(network_code,domain,is_manual,updated_by) VALUES(?,?,1,?) ON CONFLICT(network_code,domain) DO UPDATE SET is_manual=1')
          .run(row.network_code,row.domain,actor);
      }
      db.exec('COMMIT');
    } catch (error) { db.exec('ROLLBACK'); throw error; }
    audit(actor, 'gam.ad_unit_create', 'gam_ad_unit_creation', row.id,
      JSON.stringify({ networkCode: row.network_code, siteName: row.site_name, parentAdUnit: row.parent_ad_unit, remoteName: remote.name }), ip);
    return publicCreation(row.id);
  };

  app.get('/api/admin/gam-ad-units', requireAuth, requireAdmin, (_req, res) => {
    res.json({ ok: true, items: db.prepare('SELECT id,gam_account_id gamAccountId,network_code networkCode,site_name siteName,site_url siteUrl,domain,parent_ad_unit parentAdUnit,display_name displayName,ad_unit_code adUnitCode,sizes_json sizesJson,description,adsense_enabled adsenseEnabled,target_window targetWindow,status,provider_id providerId,publish_error publishError,created_at createdAt,published_at publishedAt FROM gam_ad_unit_creations ORDER BY id DESC LIMIT 1000').all() });
  });
  app.get('/api/admin/gam-ad-units/domain-map', requireAuth, requireAdmin, (_req, res) => {
    res.json({ ok: true, items: db.prepare("SELECT network_code networkCode,site_url siteUrl,domain,provider_id providerId,status FROM gam_ad_unit_creations WHERE status='created' AND provider_id IS NOT NULL AND provider_id<>'' ORDER BY id DESC").all() });
  });

  const reserveCreationName = async (network, token, base, excludeId = 0) => {
    for (let number = 1; number <= 10000; number++) {
      const name = base + (number > 1 ? '(' + number + ')' : '');
      if (name.length > 255) throw new Error('invalid_ad_unit_name_suffix_length');
      const key = network + ':name:' + name.toLowerCase();
      if (creating.has(key)) continue;
      creating.add(key);
      let selected = false;
      try {
        if (db.prepare('SELECT id FROM gam_ad_unit_creations WHERE network_code=? AND lower(display_name)=lower(?) AND id<>?').get(network, name, excludeId)) continue;
        if (await findGamAdUnitByName(network, token, name)) continue;
        selected = true;
        return { name, release: () => creating.delete(key) };
      } finally { if (!selected) creating.delete(key); }
    }
    throw new Error('invalid_ad_unit_name_suffix_limit');
  };

  const createDirect = async (input, actor, ip, context = {}) => {
    const gamAccount = account(input?.gamAccountId);
    if (!gamAccount || gamAccount.status !== 'active' || gamAccount.enabled !== 1) throw new Error('invalid_gam_account_status');
    const network = gamAccount.network_code;
    const siteName = gamSiteResource(input?.siteName, network);
    const token = context.token || await tokenFor(gamAccount);
    const parentName = context.root || await rootAdUnit(network, token);
    if (input?.parentAdUnit && input.parentAdUnit !== parentName) throw new Error('invalid_nested_ad_unit');
    const adUnit = buildGamAdUnit(input, network, parentName);
    const baseCode = adUnit.adUnitCode;
    const allocationKey = network + ':allocation:' + baseCode.toLowerCase();
    if (creating.has(allocationKey)) throw new Error('gam_account_busy');
    creating.add(allocationKey);
    let reservedKey, reservedName;
    try {
      const sites = context.sites || new Map();
      let site = sites.get(siteName);
      if (!site) { site = getGamSite(network, token, siteName); sites.set(siteName, site); }
      site = await site;
      if (site.name !== siteName) throw new Error('invalid_gam_site');
      const domain = selectedSiteDomain(site.url, input?.domain);
      for (let number = 1; number <= 10000; number++) {
        const code = baseCode + (number > 1 ? '_' + number : '');
        if (code.length > 100) throw new Error('invalid_ad_unit_code_suffix_length');
        const key = network + ':code:' + code.toLowerCase();
        if (creating.has(key)) continue;
        creating.add(key);
        let selected = false;
        try {
          if (db.prepare('SELECT id FROM gam_ad_unit_creations WHERE network_code=? AND lower(ad_unit_code)=lower(?)').get(network, code)) continue;
          if (await findGamAdUnitByCode(network, token, code)) continue;
          adUnit.adUnitCode = code; reservedKey = key; selected = true;
          break;
        } finally { if (!selected) creating.delete(key); }
      }
      if (!reservedKey) throw new Error('invalid_ad_unit_code_suffix_limit');
      reservedName = await reserveCreationName(network, token, adUnit.displayName);
      adUnit.displayName = reservedName.name;
      const inserted = db.prepare('INSERT INTO gam_ad_unit_creations(gam_account_id,network_code,site_name,site_url,domain,parent_ad_unit,display_name,ad_unit_code,sizes_json,description,adsense_enabled,target_window,created_by) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)')
        .run(gamAccount.id, network, siteName, site.url, domain, parentName, adUnit.displayName, adUnit.adUnitCode,
          JSON.stringify(input.sizes || [input.size]), adUnit.description || '', adUnit.appliedAdsenseEnabled ? 1 : 0,
          adUnit.appliedTargetWindow || '', actor);
      const row = creation(inserted.lastInsertRowid);
      try { return saveCreated(row, await createGamAdUnit(network, token, adUnit), actor, ip); }
      catch (error) {
        db.prepare("UPDATE gam_ad_unit_creations SET status='failed',publish_error=? WHERE id=?")
          .run(String(error.message).slice(0, 500), row.id);
        throw error;
      }
    } finally { creating.delete(allocationKey); if (reservedKey) creating.delete(reservedKey); reservedName?.release(); }
  };

  app.post('/api/admin/gam-ad-units', requireAuth, requireAdmin, route(async (req, res) => {
    res.status(201).json({ ok: true, item: await createDirect(req.body, req.user.email, req.ip) });
  }));

  app.post('/api/admin/gam-ad-units/batch', requireAuth, requireAdmin, route(async (req, res) => {
    const inputs = req.body?.items;
    const gamAccount = account(req.body?.gamAccountId);
    if (!gamAccount || gamAccount.status !== 'active' || gamAccount.enabled !== 1) throw new Error('invalid_gam_account_status');
    if (!Array.isArray(inputs) || !inputs.length || inputs.length > 100) throw new Error('invalid_ad_unit_batch');
    const token = await tokenFor(gamAccount);
    const root = await rootAdUnit(gamAccount.network_code, token);
    const seenCodes = new Set();
    const prepared = inputs.map(input => {
      gamSiteResource(input?.siteName, gamAccount.network_code);
      if (input?.parentAdUnit && input.parentAdUnit !== root) throw new Error('invalid_nested_ad_unit');
      const adUnit = buildGamAdUnit(input, gamAccount.network_code, root);
      const code = adUnit.adUnitCode.toLowerCase();
      if (seenCodes.has(code)) throw new Error('duplicate_ad_unit_code');
      seenCodes.add(code);
      return { ...input, gamAccountId: gamAccount.id, code: adUnit.adUnitCode };
    });
    const context = { token, root, sites: new Map() };
    const results = [];
    for (let offset = 0; offset < prepared.length; offset += 3) {
      const group = prepared.slice(offset, offset + 3);
      results.push(...await Promise.all(group.map(async (input, position) => {
        const index = offset + position;
        try {
          const item = await createDirect(input, req.user.email, req.ip, context);
          return { index, code: item.adUnitCode, siteName: input.siteName, status: 'created', item };
        } catch (error) {
          return { index, code: input.code, siteName: input.siteName, status: 'failed', error: String(error.message).slice(0, 500) };
        }
      })));
    }
    res.json({ ok: true, created: results.filter(item => item.status === 'created').length,
      failed: results.filter(item => item.status === 'failed').length, results });
  }));

  app.post('/api/admin/gam-ad-units/:id/retry', requireAuth, requireAdmin, route(async (req, res) => {
    const row = creation(req.params.id);
    if (!row) return res.status(404).json({ ok: false, error: 'ad_unit_not_found' });
    if (row.status === 'created') throw new Error('ad_unit_already_created');
    const gamAccount = account(row.gam_account_id);
    if (!gamAccount || gamAccount.status !== 'active' || gamAccount.enabled !== 1 || gamAccount.network_code !== row.network_code)
      throw new Error('invalid_gam_account_status');
    const codeKey = row.network_code + ':code:' + row.ad_unit_code.toLowerCase();
    if (creating.has(codeKey)) throw new Error('gam_account_busy');
    creating.add(codeKey);
    let reservedName;
    try {
      const token = await tokenFor(gamAccount);
      const root = await rootAdUnit(row.network_code, token);
      if (row.parent_ad_unit !== root) throw new Error('invalid_nested_ad_unit');
      const adUnit = buildGamAdUnit({ name: row.display_name, code: row.ad_unit_code, sizes_json: row.sizes_json,
        description: row.description, adsense_enabled: row.adsense_enabled, target_window: row.target_window },
      row.network_code, root);
      const [site, existing] = await Promise.all([
        getGamSite(row.network_code, token, row.site_name),
        findGamAdUnitByCode(row.network_code, token, row.ad_unit_code)
      ]);
      if (site.name !== row.site_name || selectedSiteDomain(site.url, row.domain) !== row.domain) throw new Error('gam_site_mismatch');
      if (existing && !sameRemoteAdUnit(existing, adUnit)) throw new Error('ad_unit_already_exists_in_gam');
      if (!existing) {
        const baseName = adUnit.displayName.replace(/\((?:[2-9][0-9]*|1[0-9]+)\)$/, '');
        reservedName = await reserveCreationName(row.network_code, token, baseName, row.id);
        if (reservedName.name !== adUnit.displayName) {
          db.prepare('UPDATE gam_ad_unit_creations SET display_name=? WHERE id=?').run(reservedName.name, row.id);
          row.display_name = adUnit.displayName = reservedName.name;
        }
      }
      const remote = existing || await createGamAdUnit(row.network_code, token, adUnit);
      res.json({ ok: true, item: saveCreated(row, remote, req.user.email, req.ip) });
    } catch (error) {
      db.prepare("UPDATE gam_ad_unit_creations SET status='failed',publish_error=? WHERE id=?")
        .run(String(error.message).slice(0, 500), row.id);
      throw error;
    } finally { creating.delete(codeKey); reservedName?.release(); }
  }));

  app.post('/api/admin/ad-units/:id/publish', requireAuth, requireAdmin, route(async (req, res) => {
    const id = Number(req.params.id), item = db.prepare('SELECT * FROM managed_ad_units WHERE id=?').get(id);
    const gamAccountId = Number(req.body?.gamAccountId);
    const gamAccount = Number.isSafeInteger(gamAccountId) ? account(gamAccountId) : null;
    if (!item) return res.status(404).json({ ok: false, error: 'ad_unit_not_found' });
    if (!gamAccount || gamAccount.status !== 'active' || gamAccount.enabled !== 1) throw new Error('invalid_gam_account_status');
    if (item.status === 'created' || item.provider_id) throw new Error('ad_unit_already_created');
    if (publishing.has(id)) throw new Error('gam_account_busy');
    publishing.add(id);
    try {
      const token = await tokenFor(gamAccount);
      const parentName = await rootAdUnit(gamAccount.network_code, token);
      if (req.body?.parentAdUnit && req.body.parentAdUnit !== parentName) throw new Error('invalid_nested_ad_unit');
      const adUnit = buildGamAdUnit(item, gamAccount.network_code, parentName);
      let remote = await findGamAdUnitByCode(gamAccount.network_code, token, item.code);
      if (remote && remote.parentAdUnit !== parentName) throw new Error('parent_ad_unit_mismatch');
      if (!remote) remote = await createGamAdUnit(gamAccount.network_code, token, adUnit);
      if (!remote.name) throw new Error('invalid_created_ad_unit');
      db.prepare("UPDATE managed_ad_units SET status='created',provider_id=?,gam_network_code=?,gam_parent_ad_unit=?,publish_error='',published_at=CURRENT_TIMESTAMP WHERE id=?")
        .run(remote.name, gamAccount.network_code, parentName, id);
      audit(req.user.email, 'gam.ad_unit_publish', 'managed_ad_unit', id, JSON.stringify({ networkCode: gamAccount.network_code, parentAdUnit: parentName, remoteName: remote.name }), req.ip);
      res.json({ ok: true, name: remote.name });
    } catch (error) {
      db.prepare("UPDATE managed_ad_units SET status='failed',publish_error=? WHERE id=?")
        .run(String(error.message).slice(0, 500), id);
      throw error;
    } finally {
      publishing.delete(id);
    }
  }));

  async function runHourlyGamSync() {
    if (scheduledSyncRunning) return;
    scheduledSyncRunning = true;
    try {
      const accounts = db.prepare("SELECT * FROM soap_accounts WHERE status='active' AND rest_sync_enabled=1 AND enabled=1").all();
      // Overlap remote GAM work, while keeping the account-level lock and
      // bounding concurrent report jobs to avoid API quota bursts.
      for (let offset = 0; offset < accounts.length; offset += 2) {
        await Promise.all(accounts.slice(offset, offset + 2).map(async item => {
          try {
            const result = await gamSync.execute(item, { write: true });
            console.info('gam_rest_sync_complete', item.id, JSON.stringify(result.timingsMs));
            await onScheduledSync(db.prepare('SELECT * FROM soap_accounts WHERE id=?').get(item.id));
          } catch (error) {
            console.error('gam_rest_sync_failed', item.id, error.message);
          }
        }));
      }
    } finally { scheduledSyncRunning = false; }
  }
  return { runHourlyGamSync };
}
