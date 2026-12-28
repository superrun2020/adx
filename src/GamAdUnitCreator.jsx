import { AccountLabel } from './AccountLabel.jsx';
import { reportedDomainNames, siteReadIssue } from './link-catalog.mjs';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Alert, Button, Card, Col, Collapse, Empty, Input, Modal, Popconfirm, Row, Select, Space, Switch, Tag, Tooltip, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { CloseOutlined, FilterOutlined, PlusOutlined, ReloadOutlined, SearchOutlined } from '@ant-design/icons';
import { belongsToSite, defaultBatchUnitTemplates, gamBrowserSizes, gamPlacementLabel, gamSiteTargets, numberGamUnitCodes, prepareGamUnitItems, siteDomain } from './gam-unit-plan.mjs';
import { activatableDomainUnit, archivableDomainUnit, bulkUnitSignature, domainMatchesTarget, filterGamUnits, indexCreationRecords, parseDomainLines, resolveAdUnitDomain, scanGamUnits, unitActionBatches } from './gam-unit-domains.mjs';
import { sessionJson as api, records } from './sessionFetch.js';

const { Text, Title } = Typography;
const bannerSizes = ['320x50', '336x280', '250x250', '300x250'];
const interstitialSizes = ['fluid', 'out-of-page', 'native', '1x1', '480x320', '768x1024', '1024x768', '320x480'];
const sizeLabels = { fluid: '自适应尺寸 (FLUID)', 'out-of-page': '页外 (INTERSTITIAL)', native: '自定义呈现/原生 (NATIVE)' };
const templateSizes = { banner: bannerSizes, interstitial: interstitialSizes, anchor: ['320x50'] };
const sizeOptions = (values, available = []) => [...new Set([...values, ...available])]
  .map(value => ({ value, label: sizeLabels[value] || value }));
const placementRow = template => ({
  fixedSuffix: template.suffix, type: template.type, sizes: [...templateSizes[template.type]]
});
const initialBatch = () => defaultBatchUnitTemplates.map(placementRow);
const duplicateMessage = error => ({
  ad_unit_already_created: '当前 GAM 账号已有相同代码的创建记录',
  ad_unit_name_already_created: '当前 GAM 账号已有相同名称的创建记录',
  ad_unit_already_exists_in_gam: '当前 GAM 账号已有相同代码的广告单元',
  ad_unit_name_already_exists_in_gam: '当前 GAM 账号已有相同名称的广告单元',
  duplicate_ad_unit_code: '本批次有重复的广告单元代码',
  duplicate_ad_unit_name: '本批次有重复的广告单元名称'
})[error] || error;

function remoteSizes(values) {
  return (values || []).map(item => {
    const size = item.size || {};
    if (size.sizeType === 'PIXEL') return size.width + 'x' + size.height;
    return sizeLabels[{ FLUID: 'fluid', INTERSTITIAL: 'out-of-page', NATIVE: 'native' }[size.sizeType]] || size.sizeType || '';
  }).filter(Boolean).join('、');
}
function browserSizes(values) {
  return (values || []).filter(item => item.environmentType === 'BROWSER').map(item => {
    const size = item.size || {};
    if (size.sizeType === 'PIXEL') return size.width + 'x' + size.height;
    return { FLUID: 'fluid', INTERSTITIAL: 'out-of-page', NATIVE: 'native' }[size.sizeType] || '';
  }).filter(Boolean);
}

export default function GamAdUnitCreator({ accounts = [] }) {
  const activeAccounts = accounts.filter(item => item.status === 'active' && Boolean(item.enabled));
  const listAccounts = accounts.filter(item => item.status === 'active');
  const accountListKey = listAccounts.map(item => item.id + ':' + item.networkCode).join(',');
  const [filterAccountId, setFilterAccountId] = useState(null), [filterName, setFilterName] = useState('');
  const [filterDomain, setFilterDomain] = useState('');
  const [filterStatus, setFilterStatus] = useState('');
  const [filterOpen, setFilterOpen] = useState(false);
  const [unitKeyword, setUnitKeyword] = useState('');
  const [listPage, setListPage] = useState(1);
  const [queried, setQueried] = useState(false), [remoteUnits, setRemoteUnits] = useState([]);
  const [lastQuery, setLastQuery] = useState(null), [listBusy, setListBusy] = useState(false);
  const [listError, setListError] = useState(''), [selectedUnits, setSelectedUnits] = useState([]);
  const [editing, setEditing] = useState(null), [editLoading, setEditLoading] = useState('');
  const [savingEdit, setSavingEdit] = useState(false), [archiving, setArchiving] = useState(false);
  const listRequest = useRef(null);
  const [open, setOpen] = useState(false);
  const [accountId, setAccountId] = useState(null), [selectedDomains, setSelectedDomains] = useState([]);
  const [mainDomain, setMainDomain] = useState('');
  const [sites, setSites] = useState([]), [knownDomains, setKnownDomains] = useState([]);
  const [networkSizes, setNetworkSizes] = useState([]), [sizeBusy, setSizeBusy] = useState(false);
  const [sizeError, setSizeError] = useState('');
  const [domainSearch, setDomainSearch] = useState('');
  const [inventoryBusy, setInventoryBusy] = useState(false), [inventoryError, setInventoryError] = useState('');
  const [domainsBusy, setDomainsBusy] = useState(false), [domainsError, setDomainsError] = useState('');
  const catalogs = useRef(new Map());
  const [inventoryVersion, setInventoryVersion] = useState(0);
  const [batchRows, setBatchRows] = useState(initialBatch);

  const selectedNetwork = activeAccounts.find(item => item.id === accountId)?.networkCode;
  const [domainMap, setDomainMap] = useState([]);
  const siteTargets = useMemo(() => {
    const mapped = domainMap.filter(row => String(row.networkCode) === String(selectedNetwork)).map(row => row.domain);
    return gamSiteTargets(sites, [...knownDomains, ...mapped, ...selectedDomains]);
  }, [sites, knownDomains, selectedDomains, selectedNetwork, domainMap]);
  const typedDomain = siteDomain(domainSearch);
  const manualTarget = typedDomain && (!mainDomain || belongsToSite(typedDomain, mainDomain)) &&
    !siteTargets.has(typedDomain) && gamSiteTargets(sites, [typedDomain]).has(typedDomain);
  const mainDomainOptions = [...new Set(sites.map(site => siteDomain(site.url)).filter(Boolean))]
    .sort().map(domain => ({ value: domain, label: domain }));
  const websiteOptions = [...siteTargets.keys()].filter(domain => !mainDomain || belongsToSite(domain, mainDomain))
    .sort().map(domain => ({ value: domain, label: domain }));
  if (manualTarget) websiteOptions.unshift({ value: typedDomain, label: typedDomain + '（手动输入）' });
  const targetDomains = selectedDomains.length ? selectedDomains : mainDomain ? [mainDomain] : [];
  const [description, setDescription] = useState(''), [adsenseEnabled, setAdsenseEnabled] = useState(false);
  const [targetWindow, setTargetWindow] = useState('TOP');
  const [creations, setCreations] = useState([]), [results, setResults] = useState([]);
  const [bulkOpen, setBulkOpen] = useState(false), [bulkInput, setBulkInput] = useState('');
  const [bulkAction, setBulkAction] = useState('archive');
  const [bulkPreview, setBulkPreview] = useState(null), [bulkBusy, setBulkBusy] = useState(false);
  const [bulkError, setBulkError] = useState('');
  const [activating, setActivating] = useState(''), [batchActivating, setBatchActivating] = useState(false);
  const [publishing, setPublishing] = useState(false), [retrying, setRetrying] = useState(null);

  const creationsRequest = useRef(null);
  const loadCreations = async () => {
    creationsRequest.current?.abort();
    const controller = new AbortController();
    creationsRequest.current = controller;
    const { signal } = controller;
    const results = await Promise.allSettled([
      api('/api/admin/gam-ad-units',{signal}).then(data => { if (!signal.aborted) setCreations(records(data.items)); }),
      api('/api/admin/gam-ad-units/domain-map',{signal}).then(data => { if (!signal.aborted) setDomainMap(records(data.items)); })
    ]);
    const failed = results.find(result => result.status === 'rejected');
    if (!signal.aborted && failed) throw failed.reason;
  };
  useEffect(() => {
    loadCreations().catch(error => message.error(error.message));
    return () => creationsRequest.current?.abort();
  }, []);
  const creationByResource = useMemo(() => indexCreationRecords(domainMap), [domainMap]);
  const withDomain = row => ({ ...row, ...resolveAdUnitDomain(row,
    creationByResource.get(String(row.networkCode) + ':' + row.name)) });
  const unitByName = useMemo(() => new Map(remoteUnits.map(row => [row.name, row])), [remoteUnits]);
  const inventoryUnits = useMemo(() => remoteUnits.filter(row => Boolean(row.parentAdUnit)).map(withDomain),
    [remoteUnits, creationByResource]);
  const displayedUnits = useMemo(() => filterGamUnits(inventoryUnits, { ...lastQuery, name: unitKeyword }),
    [inventoryUnits, lastQuery, unitKeyword]);
  const updateUnitKeyword = value => {
    setUnitKeyword(value);
    setListPage(1);
    setSelectedUnits([]);
  };
  // The picker never waits for ad sizes, creation history or other networks.
  useEffect(() => {
    if (!open || !accountId || !selectedNetwork) return;
    const controller = new AbortController();
    const options = { signal: controller.signal, cache: 'no-store' };
    const key = accountId + ':' + selectedNetwork;
    const snapshot = catalogs.current.get(key) || {};
    catalogs.current.set(key, snapshot);
    const base = '/api/admin/gam-accounts/' + accountId;
    setInventoryBusy(true); setInventoryError('');
    setDomainsBusy(true); setDomainsError('');
    (async () => {
      const items = [], seen = new Set();
      let pageToken = '';
      do {
        const params = new URLSearchParams();
        if (inventoryVersion) params.set('refresh', '1');
        if (pageToken) params.set('pageToken', pageToken);
        const result = await api(base + '/sites?' + params, options);
        if (controller.signal.aborted) return;
        items.push(...(result.items || []));
        pageToken = result.nextPageToken || '';
        if (pageToken && seen.has(pageToken)) throw new Error('GAM 网站分页重复');
        seen.add(pageToken);
        if (pageToken && !snapshot.sites?.length) setSites([...items]);
      } while (pageToken);
      snapshot.sites = items;
      setSites(items);
    })().catch(error => { if (!controller.signal.aborted) setInventoryError(siteReadIssue({networkCode:selectedNetwork},error)); })
      .finally(() => { if (!controller.signal.aborted) setInventoryBusy(false); });
    api(base + '/site-domains?includeLinks=1&refresh=1', options).then(result => {
      if (controller.signal.aborted) return;
      snapshot.domains = reportedDomainNames(result);
      setKnownDomains(snapshot.domains);
    }).catch(() => { if (!controller.signal.aborted) setDomainsError('部分子域名读取失败，可刷新重试'); })
      .finally(() => { if (!controller.signal.aborted) setDomainsBusy(false); });
    return () => controller.abort();
  }, [open, accountId, selectedNetwork, inventoryVersion]);
  const blockCreation = inventoryBusy || Boolean(inventoryError) ||
    (!selectedDomains.length && (domainsBusy || Boolean(domainsError)));
  useEffect(() => {
    if (!open || !accountId) return;
    const controller = new AbortController();
    setNetworkSizes([]); setSizeBusy(true); setSizeError('');
    (async () => {
      const items = [], seen = new Set();
      let pageToken = '';
      do {
        const query = pageToken ? '?pageToken=' + encodeURIComponent(pageToken) : '';
        const result = await api('/api/admin/gam-accounts/' + accountId + '/ad-unit-sizes' + query, { signal:controller.signal });
        if (controller.signal.aborted) return;
        items.push(...(result.items || []));
        const next = result.nextPageToken || '';
        if (next && seen.has(next)) throw new Error('GAM 尺寸分页重复');
        seen.add(next);
        pageToken = next;
      } while (pageToken && items.length < 1000);
      if (pageToken) throw new Error('GAM 尺寸数量超出限制');
      if (!controller.signal.aborted) setNetworkSizes(gamBrowserSizes(items));
    })().catch(error => { if (!controller.signal.aborted) setSizeError(error.message); })
      .finally(() => { if (!controller.signal.aborted) setSizeBusy(false); });
    return () => controller.abort();
  }, [open, accountId]);

  const searchUnits = async (query = {}) => {
    const chosen = query.accountId ? listAccounts.filter(item => item.id === query.accountId) : listAccounts;
    if (!chosen.length) return message.warning('暂无可查询的 GAM 账号');
    listRequest.current?.abort();
    const controller = new AbortController();
    listRequest.current = controller;
    setListPage(1);
    setRemoteUnits([]); setSelectedUnits([]); setQueried(true); setListBusy(true); setListError(''); setLastQuery(query);
    const results = await Promise.allSettled(chosen.map(async account => {
      let pageToken = '';
      const seen = new Set();
      do {
        // Scan every GAM page, then match both display name and code locally.
        const params = new URLSearchParams({ statuses: query.status || '' });
        if(query.includeHistorical) params.set('includeHistorical','1');
        if (pageToken) params.set('pageToken', pageToken);
        const result = await api('/api/admin/gam-accounts/' + account.id + '/ad-units?' + params, { signal:controller.signal });
        if (controller.signal.aborted) return;
        const rows = records(result.items).map(row => ({ ...row, gamAccountId: account.id,
          accountName: account.name, networkCode: account.networkCode, accountEnabled: Boolean(account.enabled) }));
        setRemoteUnits(previous => [...previous, ...rows]);
        const next = result.nextPageToken || '';
        if (next && seen.has(next)) throw new Error('GAM 广告单元分页重复');
        seen.add(next);
        pageToken = next;
      } while (pageToken);
    }));
    if (controller.signal.aborted) return;
    const failed = results.map((result, index) => result.status === 'rejected'
      ? chosen[index].name + '：' + result.reason.message : '').filter(Boolean);
    if (failed.length) setListError('部分账号查询失败：' + failed.join('；'));
    setListBusy(false);
  };
  const openFilter = () => {
    setFilterAccountId(lastQuery?.accountId ?? null);
    setFilterName(unitKeyword);
    setFilterDomain(lastQuery?.domain || '');
    setFilterStatus(lastQuery?.status || '');
    setFilterOpen(true);
  };
  const applyFilters = () => {
    const domain = filterDomain.trim();
    if (domain && (!siteDomain(domain) || /\s/.test(domain))) return message.warning('请输入完整主域名或子域名');
    updateUnitKeyword(filterName.trim());
    void searchUnits({ accountId: filterAccountId, domain: domain ? siteDomain(domain) : '', status: filterStatus,includeHistorical:lastQuery?.includeHistorical });
    setFilterOpen(false);
  };
  const clearFilters = () => {
    setFilterAccountId(null);
    setFilterName('');
    setFilterDomain('');
    setFilterStatus('');
  };
  useEffect(() => {
    if (accountListKey) searchUnits();
    return () => { listRequest.current?.abort(); };
  }, [accountListKey]);
  const chooseAccount = value => {
    const network = activeAccounts.find(item => item.id === value)?.networkCode;
    const saved = catalogs.current.get(value + ':' + network);
    setInventoryVersion(0);
    setAccountId(value); setSites(saved?.sites || []); setKnownDomains(saved?.domains || []); setNetworkSizes([]); setSizeError('');
    setMainDomain(''); setSelectedDomains([]); setDomainSearch(''); setInventoryError(''); setDomainsError('');
    setInventoryBusy(false); setDomainsBusy(false);
  };
  const openCreator = () => {
    setBatchRows(initialBatch()); setResults([]);
    setDescription(''); setAdsenseEnabled(false); setTargetWindow('TOP');
    chooseAccount(activeAccounts.find(item => item.id === lastQuery?.accountId)?.id
      ?? (activeAccounts.length === 1 ? activeAccounts[0].id : null));
    setOpen(true);
  };
  const addBatchTemplate = suffix => {
    setBatchRows(previous => defaultBatchUnitTemplates.flatMap(template => {
      const current = previous.find(item => item.fixedSuffix === template.suffix);
      return current ? [current] : template.suffix === suffix ? [placementRow(template)] : [];
    }));
  };
  const publish = async () => {
    if (publishing || blockCreation || previewError || !previewItems.length) return;
    const items = previewItems;
    setPublishing(true);
    try {
      const result = await api('/api/admin/gam-ad-units/batch', {
        method: 'POST', body: JSON.stringify({ gamAccountId: accountId,
          items: items.map(item => ({ ...item, code: item.baseCode || item.code, name: item.baseName || item.name })) })
      });
      const rows = (result.results || []).map(row => ({ ...row, domain: items[row.index]?.domain || '' }));
      setResults(rows); setOpen(false); await loadCreations();
      if (!lastQuery?.accountId || lastQuery.accountId === accountId) await searchUnits(lastQuery || {});
      const failures = rows.filter(row => row.status === 'failed').length;
      if (failures) message.warning('已创建 ' + (rows.length - failures) + ' 个，失败 ' + failures + ' 个；请查看下方逐条错误');
      else message.success('已同步 ' + rows.length + ' 个广告单元到 GAM');
    } catch (error) {
      message.error('创建失败：' + duplicateMessage(error.message));
      await loadCreations().catch(() => {});
    } finally { setPublishing(false); }
  };
  const retry = async item => {
    setRetrying(item.id);
    try { await api('/api/admin/gam-ad-units/' + item.id + '/retry', { method: 'POST' }); message.success('已同步到 GAM'); await loadCreations(); }
    catch (error) { message.error(error.message); await loadCreations(); }
    finally { setRetrying(null); }
  };
  const openEdit = async row => {
    setEditLoading(row.name);
    try {
      const result = await api('/api/admin/gam-accounts/' + row.gamAccountId + '/ad-units/' + row.name.split('/').at(-1));
      const unit = result.item;
      if (unit.status === 'ARCHIVED' || !unit.parentAdUnit) return message.warning('根单元或已归档单元不能修改');
      const original = { displayName: unit.displayName || '', description: unit.description || '',
        sizes: browserSizes(unit.adUnitSizes) };
      setEditing({ row, original, values: { ...original } });
    } catch (error) { message.error('读取广告单元失败：' + error.message); }
    finally { setEditLoading(''); }
  };
  const saveEdit = async () => {
    if (!editing) return;
    const { row, original, values } = editing;
    const changes = {};
    if (values.displayName.trim() !== original.displayName) changes.displayName = values.displayName.trim();
    if (values.description !== original.description) changes.description = values.description;
    if (JSON.stringify(values.sizes) !== JSON.stringify(original.sizes)) changes.sizes = values.sizes;
    if (!Object.keys(changes).length) { setEditing(null); return; }
    if (!values.displayName.trim() || values.displayName.length > 255 ||
        (changes.sizes && !values.sizes.length)) return message.warning('请填写名称并至少保留一个浏览器尺寸');
    setSavingEdit(true);
    try {
      await api('/api/admin/gam-accounts/' + row.gamAccountId + '/ad-units/' + row.name.split('/').at(-1),
        { method: 'PATCH', body: JSON.stringify(changes) });
      setEditing(null); message.success('已同步修改到 GAM');
      await searchUnits(lastQuery || {});
      await loadCreations().catch(() => {});
    } catch (error) { message.error('修改失败：' + duplicateMessage(error.message)); }
    finally { setSavingEdit(false); }
  };
  const updateUnitRows = async (rows, action) => {
    if (!rows.length) return { updated: 0, failed: [] };
    const batches = unitActionBatches(rows);
    if (action === 'activate') setBatchActivating(true);
    else setArchiving(true);
    try {
      const results = await Promise.allSettled(batches.map(([gamAccountId, unitNames]) =>
        api('/api/admin/gam-accounts/' + gamAccountId + '/ad-units/batch-' + action,
          { method: 'POST', body: JSON.stringify({ names: unitNames }) })));
      const updated = results.reduce((count, result, index) => count + (result.status === 'fulfilled'
        ? batches[index][1].length : 0), 0);
      const failed = results.filter(result => result.status === 'rejected').map(result => result.reason.message);
      setSelectedUnits([]);
      await searchUnits(lastQuery || {});
      return { updated, failed };
    } finally {
      if (action === 'activate') setBatchActivating(false);
      else setArchiving(false);
    }
  };
  const archiveUnits = async names => {
    const selected = new Set(names);
    const rows = remoteUnits.filter(row => selected.has(row.name) && ['ACTIVE', 'INACTIVE'].includes(row.status) && row.parentAdUnit && row.accountEnabled);
    const { updated, failed } = await updateUnitRows(rows, 'archive');
    if (failed.length) message.error('已归档 ' + updated + ' 个，部分失败：' + failed.join('；'));
    else message.success('已在 GAM 归档 ' + updated + ' 个广告单元');
  };
  const scanActionUnits = async accountsToScan => {
    return scanGamUnits(accountsToScan, (account, pageToken) => {
      const query = new URLSearchParams();
      if (pageToken) query.set('pageToken', pageToken);
      return api('/api/admin/gam-accounts/' + account.id + '/ad-units?' + query);
    });
  };
  const activateUnits = async names => {
    if (batchActivating) return;
    const selected = new Set(names);
    const rows = remoteUnits.filter(row => selected.has(row.name) && ['ARCHIVED', 'INACTIVE'].includes(row.status) && row.parentAdUnit && row.accountEnabled);
    if (!rows.length) return;
    setBatchActivating(true);
    try {
      const accountsToCheck = activeAccounts.filter(account => rows.some(row => row.gamAccountId === account.id));
      const current = await scanActionUnits(accountsToCheck);
      const byResource = new Map(current.map(row => [row.gamAccountId + ':' + row.name, row]));
      const fresh = rows.map(row => byResource.get(row.gamAccountId + ':' + row.name));
      if (fresh.some(row => !row || !row.parentAdUnit || !row.accountEnabled || !['ARCHIVED', 'INACTIVE'].includes(row.status))) {
        await searchUnits(lastQuery || {});
        return message.warning('GAM 状态已变化，请核对更新后的广告单元并重新选择。');
      }
      const { updated, failed } = await updateUnitRows(fresh, 'activate');
      if (failed.length) message.error('已激活 ' + updated + ' 个，部分失败：' + failed.join('；'));
      else message.success('已在 GAM 激活 ' + updated + ' 个广告单元');
    } catch (error) { message.error('激活前核对失败，未执行操作：' + error.message); }
    finally { setBatchActivating(false); }
  };
  const activateUnit = async row => {
    setActivating(row.name);
    try { await activateUnits([row.name]); }
    finally { setActivating(''); }
  };
  const findBulkMatches = async (targets, action) => {
    const targetSet = new Set(targets);
    const [mapping, allUnits] = await Promise.all([
      api('/api/admin/gam-ad-units/domain-map'),
      scanActionUnits(activeAccounts)
    ]);
    const records = mapping.items || [];
    setDomainMap(records);
    const byResource = indexCreationRecords(records);
    const eligible = action === 'archive' ? archivableDomainUnit : activatableDomainUnit;
    const matched = allUnits.map(row => ({ ...row, ...resolveAdUnitDomain(row,
      byResource.get(String(row.networkCode) + ':' + row.name)) }))
      .filter(row => row.domain && [...targetSet].some(target => domainMatchesTarget(row.domain, target)));
    const rows = matched.filter(row => eligible(row, targetSet,
      byResource.get(String(row.networkCode) + ':' + row.name)));
    const counts = Object.fromEntries(targets.map(domain => [domain, 0]));
    for (const row of matched) for (const target of targets) if (domainMatchesTarget(row.domain, target)) counts[target] += 1;
    return { action, targets, rows, matched, counts, scanned: allUnits.length };
  };
  const openBulk = action => {
    setBulkAction(action); setBulkOpen(true); setBulkInput(''); setBulkPreview(null); setBulkError('');
  };
  const previewBulk = async () => {
    let targets;
    try { targets = parseDomainLines(bulkInput); }
    catch (error) { setBulkError(error.message); setBulkPreview(null); return; }
    if (!activeAccounts.length) { setBulkError('暂无可操作的 GAM 账号'); return; }
    setBulkBusy(true); setBulkError(''); setBulkPreview(null);
    try {
      const preview = await findBulkMatches(targets, bulkAction);
      setBulkPreview(preview);
      if (!preview.rows.length) setBulkError(preview.matched.length
        ? '已找到 ' + preview.matched.length + ' 个对应域名的广告单元，但当前没有可' + (bulkAction === 'archive' ? '归档' : '激活') + '的单元；未执行任何操作。'
        : '未找到可确认归属的广告单元；未执行任何操作。');
    } catch (error) { setBulkError('预览不完整，已停止：' + error.message); }
    finally { setBulkBusy(false); }
  };
  const confirmBulk = async () => {
    if (!bulkPreview?.rows.length || bulkPreview.action !== bulkAction) return;
    let targets;
    try { targets = parseDomainLines(bulkInput); }
    catch (error) { setBulkError(error.message); setBulkPreview(null); return; }
    if (targets.join('|') !== bulkPreview.targets.join('|')) { setBulkPreview(null); return; }
    setBulkBusy(true); setBulkError('');
    try {
      const fresh = await findBulkMatches(targets, bulkAction);
      if (bulkUnitSignature(fresh) !== bulkUnitSignature(bulkPreview)) {
        setBulkPreview(fresh);
        setBulkError('GAM 广告单元已变化，请检查更新后的名单，再次确认。');
        return;
      }
      const { updated, failed } = await updateUnitRows(fresh.rows, bulkAction);
      setBulkPreview(null);
      const verb = bulkAction === 'archive' ? '归档' : '激活';
      if (failed.length) setBulkError('已' + verb + ' ' + updated + ' 个；部分失败：' + failed.join('；') + '。请重新预览剩余单元。');
      else { setBulkOpen(false); message.success('已在 GAM ' + verb + ' ' + updated + ' 个广告单元，涉及 ' + fresh.targets.length + ' 个域名'); }
    } catch (error) { setBulkError('操作前核对失败，未执行批量操作：' + error.message); }
    finally { setBulkBusy(false); }
  };
  let previewItems = [], numberedItems = 0, previewError = '';
  try {
    if (accountId && targetDomains.length) {
      const domainChoices = Object.create(null);
      for (const domain of targetDomains) {
        const site = siteTargets.get(domain);
        if (!site) throw new Error('网站目录已更新，请重新选择 ' + domain);
        (domainChoices[site.name] ??= []).push(domain);
      }
      const planned = prepareGamUnitItems({ accountId, siteNames: Object.keys(domainChoices), sites,
        domainChoices, rows: batchRows, description, adsenseEnabled, targetWindow });
      const existing = [...creations, ...remoteUnits].filter(row => Number(row.gamAccountId) === Number(accountId));
      previewItems = numberGamUnitCodes(planned, existing.map(row => row.adUnitCode), existing.map(row => row.displayName));
      numberedItems = previewItems.filter((item, index) => item.code !== planned[index].code || item.name !== planned[index].name).length;
    }
  } catch (error) { previewError = error.message; }
  const accountOptions = activeAccounts.map(item => ({ value: item.id, label: item.name + '（' + item.networkCode + '）' }));
  const listAccountOptions = [{ value: 'all', label: '全部 GAM 账号' },
    ...listAccounts.map(item => ({ value: item.id, label: item.name + '（' + item.networkCode + '）' }))];
  const selectedRows = remoteUnits.filter(row => selectedUnits.includes(row.name) && row.parentAdUnit && row.accountEnabled);
  const selectedArchivable = selectedRows.filter(row => ['ACTIVE', 'INACTIVE'].includes(row.status));
  const selectedActivatable = selectedRows.filter(row => ['ARCHIVED', 'INACTIVE'].includes(row.status));
  const historyColumns = [
    { title: '账号', dataIndex: 'networkCode', width: 135 }, { title: '网站', dataIndex: 'domain', width: 170 },
    { title: '广告单元', dataIndex: 'displayName', width: 210, render: value => <Tooltip title={value}><span>{gamPlacementLabel(value)}</span></Tooltip> },
    { title: '代码', dataIndex: 'adUnitCode', width: 200 },
    { title: '状态', dataIndex: 'status', width: 95, render: value => <Tag color={value === 'created' ? 'green' : 'red'}>{value === 'created' ? '已同步' : '失败'}</Tag> },
    { title: 'GAM 资源名 / 错误', width: 280, ellipsis: true, render: (_, row) => row.providerId || row.publishError },
    { title: '操作', width: 80, render: (_, row) => row.status === 'failed' && <Popconfirm title={'重试同步 ' + row.adUnitCode + '？'} onConfirm={() => retry(row)}><Button size="small" loading={retrying === row.id}>重试</Button></Popconfirm> }
  ];
  const remoteColumns = [
    { title: '广告单元', dataIndex: 'displayName', width: 275, className:'inventory-identity-cell', render: (value, row) =>
      <Text strong title={value} copyable={row.adUnitCode ? { text: row.adUnitCode, tooltips: ['复制 GAM 代码', '已复制'] } : false}>
        {gamPlacementLabel(value)}
      </Text> },
    { title: 'GAM 账号', dataIndex: 'accountName', width: 235, render: value => <><span className="inventory-cell-label">GAM 账号</span><AccountLabel value={value}/></> },
    { title: '网站 / 归属依据', dataIndex: 'mainDomain', width: 240, render: (value, row) => <div className="table-identity">
      <span className="inventory-cell-label">网站 / 归属依据</span>
      {value && <strong>{value}</strong>}
      {row.subdomain && <span className="gam-inventory-subdomain">{row.subdomain}</span>}
      <Text type="secondary">{row.source || '—'}</Text>
    </div> },
    { title: 'GAM 层级', dataIndex: 'parentAdUnit', width: 135, render: value => {
      const parent = unitByName.get(value);
      return parent ? <Tag color={parent.parentAdUnit ? 'default' : 'blue'}>{parent.parentAdUnit ? '子级' : '顶级（父级）'}</Tag> : <Text type="secondary">待确认</Text>;
    } },
    { title: '尺寸', dataIndex: 'adUnitSizes', width: 145, render: value => <><span className="inventory-cell-label">尺寸</span>{remoteSizes(value) || '—'}</> },
    { title: '状态', dataIndex: 'status', width: 106, render: value => <Tag color={value === 'ACTIVE' ? 'green' : 'default'}>
      {value === 'ACTIVE' ? '激活' : value === 'INACTIVE' ? '停用' : value === 'ARCHIVED' ? '已归档' : value || '—'}</Tag> },
    { title: '操作', width: 172, className:'inventory-actions-cell', render: (_, row) => !row.accountEnabled ? '账号已停用' : !row.parentAdUnit ? '—'
      : ['ARCHIVED', 'INACTIVE'].includes(row.status) ? <Popconfirm title={'重新激活 ' + row.displayName + '？'}
          description="将同步到 GAM 恢复为激活状态；实际投放仍取决于网站标签和 GAM 投放设置。"
          okText="确认激活" cancelText="取消" onConfirm={() => activateUnit(row)}>
          <Button size="small" type="primary" ghost disabled={archiving || (batchActivating && activating !== row.name)} loading={activating === row.name}>重新激活</Button></Popconfirm>
      : row.status === 'ACTIVE' ? <div className="inventory-row-actions">
        <Button size="small" loading={editLoading === row.name} onClick={() => openEdit(row)}>编辑</Button>
        <Popconfirm title={'归档 ' + row.displayName + '？'} description="归档后停止投放，历史报表仍保留。" okText="确认归档" cancelText="取消"
          onConfirm={() => archiveUnits([row.name])}><Button size="small" type="text" danger disabled={batchActivating} loading={archiving}>归档</Button></Popconfirm>
      </div> : '—' }
  ];

  return <Space direction="vertical" size={16} style={{ width: '100%' }}>
    <div className="page-heading"><div><Title level={2}>广告单元</Title><Text type="secondary">各 GAM 账号的系统根单元（例如 Default）不列入；直接挂在根单元下的广告位显示为“顶级”</Text></div><Button type="primary" icon={<PlusOutlined/>} onClick={openCreator}>新建广告单元</Button></div>
    <Card className="gam-inventory-toolbar">
      <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
        <Input aria-label="搜索广告单元" placeholder="搜索名称、代码或域名" prefix={<SearchOutlined/>}
          style={{ width: 'min(320px, 100%)' }} allowClear value={unitKeyword}
          onChange={event => updateUnitKeyword(event.target.value)}/>
        <Button icon={<FilterOutlined/>} onClick={openFilter}>筛选</Button>
        <Space size={6}><Switch size="small" disabled={listBusy} checked={Boolean(lastQuery?.includeHistorical)}
          onChange={includeHistorical=>searchUnits({...lastQuery,includeHistorical})}/>包含旧账号库存</Space>
        {lastQuery?.accountId && <Tag>{listAccounts.find(item => item.id === lastQuery.accountId)?.name || 'GAM 账号'}</Tag>}
        {lastQuery?.domain && <Tag>{lastQuery.domain}</Tag>}
        {lastQuery?.status && <Tag>{lastQuery.status === 'ACTIVE' ? '激活' : lastQuery.status === 'INACTIVE' ? '停用' : '已归档'}</Tag>}
      </div>
      <div className="gam-inventory-batch">
      <div className="inventory-row-actions">
      <Text type="secondary"><span>已选</span> {selectedUnits.length}</Text>
      <Popconfirm title={'归档选中的 ' + selectedArchivable.length + ' 个广告单元？'}
        description="这些广告单元将在 GAM 停止投放；历史报表不会删除。" okText="确认归档" cancelText="取消"
        onConfirm={() => archiveUnits(selectedArchivable.map(row => row.name))}><Button danger disabled={!selectedArchivable.length || listBusy || batchActivating} loading={archiving}>归档选中（{selectedArchivable.length}）</Button></Popconfirm>
      <Popconfirm title={'重新激活选中的 ' + selectedActivatable.length + ' 个广告单元？'}
        description="将同步到 GAM 恢复为激活状态；实际投放仍取决于网站标签和 GAM 投放设置。" okText="确认激活" cancelText="取消"
        onConfirm={() => activateUnits(selectedActivatable.map(row => row.name))}><Button disabled={!selectedActivatable.length || listBusy || archiving || batchActivating} loading={batchActivating}>激活选中（{selectedActivatable.length}）</Button></Popconfirm>
      </div>
      <div className="inventory-row-actions">
      <Button danger disabled={archiving || batchActivating} onClick={() => openBulk('archive')}>
        按域名批量归档</Button>
      <Button disabled={archiving || batchActivating} onClick={() => openBulk('activate')}>
        按域名批量激活</Button>
      </div></div>
    </Card>
    <Modal title="筛选 GAM 广告单元" open={filterOpen} onCancel={() => setFilterOpen(false)}
      footer={<Space><Button onClick={clearFilters}>清除条件</Button><Button onClick={() => setFilterOpen(false)}>取消</Button>
        <Button type="primary" icon={<SearchOutlined/>} loading={listBusy} onClick={applyFilters}>查询</Button></Space>}>
      <Space direction="vertical" size={14} style={{ width: '100%' }}>
        <label>GAM 账号<Select aria-label="GAM 账号" showSearch optionFilterProp="label" style={{ width: '100%', marginTop: 6 }}
          value={filterAccountId ?? 'all'} onChange={value => setFilterAccountId(value === 'all' ? null : value)} options={listAccountOptions}/></label>
        <label>域名<Input style={{ marginTop: 6 }} placeholder="完整主域名或子域名" value={filterDomain} allowClear
          onChange={event => setFilterDomain(event.target.value)} onPressEnter={applyFilters}/></label>
        <label>广告单元<Input style={{ marginTop: 6 }} placeholder="搜索名称、代码或域名" value={filterName} allowClear
          onChange={event => setFilterName(event.target.value)} onPressEnter={applyFilters}/></label>
        <label>状态<Select aria-label="状态" style={{ width: '100%', marginTop: 6 }} value={filterStatus}
          onChange={setFilterStatus} options={[{ value: '', label: '全部状态' }, { value: 'ACTIVE', label: '激活' },
            { value: 'INACTIVE', label: '停用' }, { value: 'ARCHIVED', label: '已归档' }]}/></label>
      </Space>
    </Modal>
    {lastQuery?.domain && <Alert type="info" showIcon message={'域名：' + lastQuery.domain + ' · 主域名包含其子域名'}
      description="已扫描所选 GAM 账号的全部分页和状态；按 GAM 名称、代码或本站创建记录确认归属。无法确认域名的单元仍可在清空域名筛选后查看。"/>}
    {listError && <Alert type="warning" showIcon message={listError} action={<Button size="small" onClick={() => searchUnits(lastQuery)}>重试</Button>}/>}
    <Card className="gam-inventory-card" title="GAM 已存在的广告单元" extra={<Text type="secondary">{listBusy ? '正在加载…' : '匹配 ' + displayedUnits.length + ' 个 · 已扫描 ' + remoteUnits.length + ' 个 GAM 库存项'}</Text>}>
      <Table className="gam-inventory-table inventory-mobile-table" size="small" rowKey="name" loading={listBusy && !remoteUnits.length} dataSource={displayedUnits} columns={remoteColumns}
        rowSelection={{ selectedRowKeys: selectedUnits, onChange: setSelectedUnits,
          getCheckboxProps: row => ({ disabled: !row.parentAdUnit || !row.accountEnabled ||
            !['ACTIVE', 'INACTIVE', 'ARCHIVED'].includes(row.status) }) }}
        pagination={{ current: listPage, pageSize: 20, hideOnSinglePage: true, showSizeChanger: false, onChange: setListPage }} locale={{ emptyText: <Empty description={queried ? '没有匹配的广告单元' : '正在读取 GAM 广告单元'}/> }}/>
    </Card>
    {results.length > 0 && <Alert type={results.some(row => row.status === 'failed') ? 'warning' : 'success'} showIcon
      message={'本次同步：成功 ' + results.filter(row => row.status === 'created').length + ' 个，失败 ' + results.filter(row => row.status === 'failed').length + ' 个'}
      description={results.some(row => row.status === 'failed') && <div style={{ maxHeight: 220, overflowY: 'auto', overflowWrap: 'anywhere' }}>
        {results.filter(row => row.status === 'failed').map(row => <div key={row.index} style={{ marginTop: 6 }}>
          {row.domain ? row.domain + ' · ' : ''}{row.code}：{duplicateMessage(row.error || '接口未返回错误详情')}
        </div>)}
      </div>}/>}
    <Collapse items={[{ key: 'history', label: '同步记录与失败重试', children: <Table rowKey="id" size="small" dataSource={creations} columns={historyColumns} pagination={{ pageSize: 10 }} scroll={{ x: 1100 }}/> }]}/>
    <Modal title={'按域名批量' + (bulkAction === 'archive' ? '归档' : '激活') + ' GAM 广告单元'} open={bulkOpen} width={1080}
      onCancel={() => { if (!bulkBusy && !archiving && !batchActivating) setBulkOpen(false); }}
      onOk={confirmBulk} okText={'确认批量' + (bulkAction === 'archive' ? '归档' : '激活') + '到 GAM'} cancelText="取消" confirmLoading={bulkBusy || archiving || batchActivating}
      okButtonProps={{ danger: bulkAction === 'archive', disabled: !bulkPreview?.rows.length || bulkBusy || archiving || batchActivating }}>
      <Space direction="vertical" size={12} style={{ width: '100%' }}>
        <Alert type="info" showIcon message="每行一个完整主域名或子域名，支持一次匹配多条"
          description={'从所有可用 GAM 账号扫描全部状态的广告单元，按本站创建记录或 GAM 代码/名称中的完整域名匹配。输入主域名会包含该主域名及所有子域名，预览同时显示已归档与可操作数量；无法确认归属的单元不会' + (bulkAction === 'archive' ? '归档' : '激活') + '；操作前会重新核对 GAM 状态。'}/>
        <Space align="start" wrap>
          <Input.TextArea style={{ width: 420 }} rows={5} placeholder={'每行一个完整域名，例如：\nexample.com\nnews.example.com'} value={bulkInput}
            onChange={event => { setBulkInput(event.target.value); setBulkPreview(null); setBulkError(''); }}
            disabled={bulkBusy || archiving || batchActivating}/>
          <Button onClick={previewBulk} loading={bulkBusy} disabled={archiving || batchActivating}>扫描并预览</Button>
        </Space>
        {bulkError && <Alert type="warning" showIcon message={bulkError}/>}
        {bulkPreview && <>
          <Text>输入 <strong>{bulkPreview.targets.length}</strong> 个域名 · 已扫描 {bulkPreview.scanned} 个单元 · 匹配 <strong>{bulkPreview.matched.length}</strong> 个（已归档 {bulkPreview.matched.filter(row => row.status === 'ARCHIVED').length} 个） · 本次可{bulkAction === 'archive' ? '归档' : '激活'} <strong>{bulkPreview.rows.length}</strong> 个
            {bulkPreview.matched.length > 0 && ' · 涉及 ' + new Set(bulkPreview.matched.map(row => row.gamAccountId)).size + ' 个 GAM 账号'}</Text>
          <div style={{ maxHeight: 125, overflowY: 'auto' }}>{bulkPreview.targets.map(domain =>
            <Tag key={domain} color={bulkPreview.counts[domain] ? 'blue' : 'default'} style={{ marginBottom: 6 }}>
              {domain} · {bulkPreview.counts[domain]} 个</Tag>)}</div>
          <Table size="small" rowKey="name" dataSource={bulkPreview.matched} pagination={{ pageSize: 10 }} scroll={{ x: 1000 }}
            columns={remoteColumns.filter(col => ['accountName', 'displayName', 'adUnitCode', 'mainDomain', 'subdomain', 'status'].includes(col.dataIndex))}/>
        </>}
      </Space>
    </Modal>
    <Modal title="编辑 GAM 广告单元" open={Boolean(editing)} onCancel={() => { if (!savingEdit) setEditing(null); }}
      onOk={saveEdit} okText="保存并同步到 GAM" confirmLoading={savingEdit} okButtonProps={{ disabled: !editing?.values.displayName.trim() }}>
      {editing && <Space direction="vertical" size={14} style={{ width: '100%' }}>
        <Text type="secondary">账号：{editing.row.accountName} · 广告单元代码不可修改</Text>
        <label>广告单元代码<Input style={{ marginTop: 6 }} value={editing.row.adUnitCode} disabled/></label>
        <label>名称<Input style={{ marginTop: 6 }} maxLength={255} value={editing.values.displayName}
          onChange={event => setEditing(current => ({ ...current, values: { ...current.values, displayName: event.target.value } }))}/></label>
        <label>说明<Input.TextArea style={{ marginTop: 6 }} maxLength={65535} rows={3} value={editing.values.description}
          onChange={event => setEditing(current => ({ ...current, values: { ...current.values, description: event.target.value } }))}/></label>
        <label>浏览器广告尺寸<Select mode="tags" tokenSeparators={[',', '，']} style={{ width: '100%', marginTop: 6 }}
          value={editing.values.sizes} options={sizeOptions([...bannerSizes, ...interstitialSizes], editing.values.sizes)}
          onChange={sizes => setEditing(current => ({ ...current, values: { ...current.values, sizes } }))}/></label>
        <Text type="secondary">只修改浏览器尺寸；原有视频/音频尺寸及其他 GAM 设置保持不变。</Text>
      </Space>}
    </Modal>
    <Modal title="新建广告单元" open={open} width={680} onCancel={() => { if (!publishing) setOpen(false); }}
      maskClosable={!publishing} closable={!publishing} onOk={publish} okText="创建广告单元" cancelText="取消"
      confirmLoading={publishing} cancelButtonProps={{ disabled: publishing }}
      okButtonProps={{ disabled: blockCreation || Boolean(previewError) || !previewItems.length }}>
      <Space direction="vertical" size={14} style={{ width: '100%' }}>
        <Row gutter={[16, 12]}>
          <Col xs={24} sm={10}><label>GAM 账号<Select aria-label="创建账号" showSearch optionFilterProp="label"
            style={{ width: '100%', marginTop: 6 }} placeholder="请选择账号" value={accountId}
            disabled={publishing} onChange={chooseAccount} options={accountOptions}/></label></Col>
          <Col xs={24} sm={14}><label>主域名<Space.Compact block style={{ marginTop: 6 }}>
            <Select aria-label="主域名" showSearch allowClear optionFilterProp="label" placeholder="选择主域名"
              style={{ width: '100%' }} value={mainDomain || undefined} options={mainDomainOptions}
              loading={inventoryBusy && !sites.length} disabled={!accountId || publishing || !sites.length}
              onChange={value => { setMainDomain(value || ''); setSelectedDomains([]); setDomainSearch(''); }}/>
            <Button icon={<ReloadOutlined/>} title="刷新网站目录" aria-label="刷新网站目录"
              loading={inventoryBusy || domainsBusy} disabled={!accountId || publishing}
              onClick={() => setInventoryVersion(value => value + 1)}/>
          </Space.Compact></label></Col>
          <Col span={24}><label>{mainDomain ? '创建目标' : '网站域名'}<Select aria-label="网站域名" mode="multiple" showSearch
            filterOption={(query, option) => option.value === typedDomain || option.value.includes(query.trim().toLowerCase())}
            style={{ width: '100%', marginTop: 6 }} maxTagCount="responsive"
            placeholder={mainDomain ? '选择子域名，留空时使用 ' + mainDomain : '搜索主域名或子域名'} value={selectedDomains}
            searchValue={domainSearch} onSearch={setDomainSearch} onChange={value => { setSelectedDomains(value); setDomainSearch(''); }}
            loading={(inventoryBusy || domainsBusy) && !websiteOptions.length} disabled={!accountId || publishing || !sites.length}
            options={websiteOptions}/></label></Col>
        </Row>
        {inventoryError && <Alert type="error" showIcon message={'GAM 目录加载失败：' + inventoryError}
          action={<Button size="small" onClick={() => setInventoryVersion(value => value + 1)}>重试</Button>}/>}
        {domainsError && <Alert type="warning" showIcon message={domainsError}/>}
        <div className="gam-placement-heading">
          <Text strong>广告版位</Text>
          {batchRows.length < defaultBatchUnitTemplates.length && <Select aria-label="添加版位" size="small"
            placeholder="添加版位" popupMatchSelectWidth={false} style={{ minWidth: 120 }} disabled={publishing}
            value={null} options={defaultBatchUnitTemplates.filter(template => !batchRows.some(row => row.fixedSuffix === template.suffix))
              .map(template => ({ value: template.suffix, label: template.suffix }))} onChange={addBatchTemplate}/>}
        </div>
        <ul className="gam-placement-list" aria-label="所选广告版位">
          {batchRows.map(row => <li key={row.fixedSuffix}>
            <span>{row.fixedSuffix}</span><Button size="small" type="text" icon={<CloseOutlined/>} title="移除版位"
              aria-label={'移除 ' + row.fixedSuffix} disabled={publishing}
              onClick={() => setBatchRows(previous => previous.filter(item => item.fixedSuffix !== row.fixedSuffix))}/>
          </li>)}
          {!batchRows.length && <li>请选择至少一个版位</li>}
        </ul>
        {previewError && <Alert type="warning" showIcon message={previewError}/>}
        {!previewError && targetDomains.length > 0 && <Text type="secondary" data-testid="gam-unit-preview">
          {targetDomains.length === 1 ? targetDomains[0] : targetDomains.length + ' 个网站'}，本次创建 {previewItems.length} 个顶级广告单元
          {numberedItems > 0 && '，自动编号 ' + numberedItems + ' 个'}
        </Text>}
        {!previewError && previewItems.length > 0 && <Collapse size="small" items={[{
          key: 'preview', label: '创建明细', children: <Table size="small" rowKey="code"
          dataSource={previewItems} pagination={previewItems.length > 5 ? { pageSize: 5, size: 'small' } : false}
          columns={[{ title: '网站', dataIndex: 'domain' },
            { title: '名称', dataIndex: 'name', render: gamPlacementLabel },
            { title: '代码', dataIndex: 'code' }]}/> }]}/>}
        <Collapse size="small" items={[{ key: 'advanced', label: '更多设置', children: <Row gutter={[16, 12]}>
          {sizeError && <Col span={24}><Text type="warning">GAM 尺寸读取失败，可继续使用模板尺寸。</Text></Col>}
          {batchRows.map(row => <Col span={24} key={row.fixedSuffix}><label>{row.fixedSuffix} 尺寸
            <Select aria-label={row.fixedSuffix + ' 尺寸'} mode="tags" tokenSeparators={[',', '，']}
              style={{ width: '100%', marginTop: 6 }} value={row.sizes} loading={sizeBusy} disabled={publishing}
              options={sizeOptions(templateSizes[row.type], networkSizes)} placeholder="选择尺寸，或输入宽x高"
              onChange={sizes => setBatchRows(previous => previous.map(item => item.fixedSuffix === row.fixedSuffix ? { ...item, sizes } : item))}/>
          </label></Col>)}
          <Col span={24}><Text>说明</Text><Input maxLength={500} style={{ marginTop: 6 }} value={description} onChange={event => setDescription(event.target.value)}/></Col>
          <Col xs={12}><Text>目标窗口</Text><Select style={{ width: '100%', marginTop: 6 }} value={targetWindow} onChange={setTargetWindow} options={[{ value: '', label: '继承网络根单元' }, { value: 'TOP', label: 'TOP' }, { value: 'BLANK', label: 'BLANK' }]}/></Col>
          <Col xs={12}><Text>启用 AdSense</Text><div style={{ marginTop: 10 }}><Switch checked={adsenseEnabled} onChange={setAdsenseEnabled}/></div></Col>
        </Row> }]}/>
      </Space>
    </Modal>
  </Space>;
}
