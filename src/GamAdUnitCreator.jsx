import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Alert, Button, Card, Checkbox, Col, Collapse, DatePicker, Empty, Input, InputNumber, Modal, Popconfirm, Row, Select, Space, Switch, Tabs, Tag, Typography, message } from 'antd';
import Table from './FitTable.jsx';
import { CloseOutlined, FilterOutlined, PlusOutlined, SearchOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { batchUnitTemplates, defaultBatchUnitTemplates, belongsToSite, gamBrowserSizes, prepareGamUnitItems, siteDomain } from './gam-unit-plan.mjs';
import { activatableDomainUnit, archivableDomainUnit, bulkUnitSignature, domainMatchesTarget, filterGamUnits, indexCreationRecords, parseDomainLines, resolveAdUnitDomain, scanGamUnits, unitActionBatches } from './gam-unit-domains.mjs';
import { sessionFetch } from './sessionFetch.js';

const { Text, Title } = Typography;
const bannerSizes = ['320x50', '336x280', '250x250', '300x250'];
const interstitialSizes = ['fluid', 'out-of-page', 'native', '1x1', '480x320', '768x1024', '1024x768', '320x480'];
const sizeLabels = { fluid: '自适应尺寸 (FLUID)', 'out-of-page': '页外 (INTERSTITIAL)', native: '自定义呈现/原生 (NATIVE)' };
const unitTypes = [
  { value: 'banner', label: '横幅广告 (Banner)', sizes: bannerSizes },
  { value: 'interstitial', label: '插页式广告 (INT)', sizes: interstitialSizes },
  { value: 'anchor', label: '锚定广告 (ANC)', sizes: ['320x50'] }
];
const typeFor = value => unitTypes.find(item => item.value === value) || unitTypes[0];
const sizeOptions = (values, available = []) => [...new Set([...values, ...available])]
  .map(value => ({ value, label: sizeLabels[value] || value }));
const newRow = (type = 'banner', bannerNo = 1) => ({
  id: Math.random().toString(36).slice(2), type, bannerNo, sizes: [...typeFor(type).sizes], name: '', code: ''
});
const initialBatch = () => defaultBatchUnitTemplates.map(template => ({
  ...newRow(template.type, template.bannerNo), fixedSuffix: template.suffix
}));
const duplicateMessage = error => ({
  ad_unit_already_created: '当前 GAM 账号已有相同代码的创建记录',
  ad_unit_name_already_created: '当前 GAM 账号已有相同名称的创建记录',
  ad_unit_already_exists_in_gam: '当前 GAM 账号已有相同代码的广告单元',
  ad_unit_name_already_exists_in_gam: '当前 GAM 账号已有相同名称的广告单元',
  duplicate_ad_unit_code: '本批次有重复的广告单元代码',
  duplicate_ad_unit_name: '本批次有重复的广告单元名称'
})[error] || error;

async function api(path, options = {}) {
  const response = await sessionFetch(path, { credentials: 'include', ...options,
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) } });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok || payload.ok === false) throw new Error(payload.error || 'http_' + response.status);
  return payload;
}

function SiteDomainPicker({ site, knownDomains, selected, search, single, onSearch, onSelect }) {
  const base = siteDomain(site.url);
  const children = [...new Set(knownDomains.filter(domain => domain !== base && belongsToSite(domain, base)))];
  const query = search.trim();
  const inputDomain = siteDomain(query);
  const validChild = inputDomain !== base && belongsToSite(inputDomain, base);
  const matched = children.includes(inputDomain);
  const searchPart = query.replace(/^https?:\/\//i, '').toLowerCase();
  const shown = children.filter(domain => domain.includes(searchPart));
  const choose = domain => onSelect(single ? [domain] : [...new Set([...selected, domain])]);
  return <Card size="small" title={<Space><span>{base || site.url}</span><Tag>{children.length} 个已知子网站</Tag></Space>} style={{ marginTop: 12 }} bodyStyle={{ padding: 12 }}>
    <Text type="secondary">来自此 GAM 账号的已同步报表及本站创建记录。{single ? '创建单个时选择一个。' : '可多选，按子网站分别创建。'}不选时使用主网站。</Text>
    {children.length > 0 ? <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px 16px', marginTop: 10 }}>
      {shown.map(domain => <Checkbox key={domain} checked={selected.includes(domain)} onChange={event => onSelect(event.target.checked ? (single ? [domain] : [...new Set([...selected, domain])]) : selected.filter(value => value !== domain))}>{domain}</Checkbox>)}
      {!shown.length && <Text type="secondary">没有匹配的已知子网站</Text>}
    </div> : <div style={{ marginTop: 8 }}><Text type="secondary">暂无已同步的子网站，可在下方输入。</Text></div>}
    <Input.Search style={{ marginTop: 12 }} value={search} onChange={event => onSearch(event.target.value)}
      placeholder={'输入子网站或完整网址，例如 news.' + base} enterButton="选择此网站"
      onSearch={() => { if (validChild) choose(inputDomain); }}
      disabled={!base} />
    {query && <div style={{ marginTop: 8 }}>
      {validChild ? <Text type={matched ? 'success' : 'warning'}>{matched ? '匹配成功：该账号已有子网站记录' : '域名属于所选主网站，但尚无同步记录；可手动使用'}：{inputDomain}</Text>
        : <Text type="danger">{inputDomain === base ? '输入的是主网站，无需添加；不选子网站即可使用' : '未匹配：请输入属于 ' + base + ' 的子网站'}</Text>}
    </div>}
    {selected.length > 0 && <div style={{ marginTop: 10 }}><Text type="secondary">本次使用：</Text>{selected.map(domain => <Tag closable key={domain} onClose={() => onSelect(selected.filter(value => value !== domain))}>{domain}{children.includes(domain) ? '' : ' · 手动输入'}</Tag>)}</div>}
  </Card>;
}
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

function UnitFields({ row, index, onChange, onRemove, networkSizes, publishing }) {
  const { fixedSuffix } = row;
  const template = typeFor(row.type);
  return <Card size="small" title={fixedSuffix || '广告单元 ' + (index + 1)} style={{ marginBottom: 12 }}
    extra={fixedSuffix && <Space size={4}>
      <Tag style={{marginInlineEnd:0}}>{template.label}</Tag>
      <Button size="small" type="text" icon={<CloseOutlined/>} title="移除模板"
        aria-label={fixedSuffix + ' · 移除模板'} disabled={publishing} onClick={onRemove}/>
    </Space>}>
    <Row gutter={[16, 12]}>
      {!fixedSuffix && <Col xs={24} sm={row.type === 'banner' ? 12 : 24}><Text>广告类型</Text><Select style={{ width: '100%', marginTop: 6 }} value={row.type} options={unitTypes.map(item => ({ value: item.value, label: item.label }))} onChange={type => onChange({ type, bannerNo: 1, sizes: [...typeFor(type).sizes], name: '', code: '' })}/></Col>}
      {!fixedSuffix && row.type === 'banner' && <Col xs={24} sm={12}><Text>Banner 序号</Text><InputNumber min={1} max={999} precision={0} style={{ width: '100%', marginTop: 6 }} value={row.bannerNo} onChange={bannerNo => onChange({ bannerNo })}/></Col>}
      <Col span={24}><Text type="secondary">尺寸模板：{template.sizes.map(size => sizeLabels[size] || size).join('、')}；GAM 账号可选尺寸 {networkSizes.length} 种</Text><Select mode="tags" tokenSeparators={[',', '，']} style={{ width: '100%', marginTop: 6 }} value={row.sizes} options={sizeOptions(template.sizes, networkSizes)} placeholder="选择尺寸，或输入宽x高" onChange={sizes => onChange({ sizes })}/></Col>
      {!fixedSuffix && <Col xs={24} sm={12}><Text>广告单元名称（可选）</Text><Input style={{ marginTop: 6 }} value={row.name} maxLength={255} placeholder="默认：年月日-域名-广告类型" onChange={event => onChange({ name: event.target.value })}/></Col>}
      {!fixedSuffix && <Col xs={24} sm={12}><Text>广告单元代码（可选）</Text><Input style={{ marginTop: 6 }} value={row.code} maxLength={100} placeholder="默认：年月日-域名-广告类型" onChange={event => onChange({ code: event.target.value })}/></Col>}
    </Row>
  </Card>;
}

export default function GamAdUnitCreator({ accounts = [] }) {
  const activeAccounts = accounts.filter(item => item.status === 'active' && Boolean(item.enabled));
  const listAccounts = accounts.filter(item => item.status === 'active');
  const accountListKey = listAccounts.map(item => item.id + ':' + item.networkCode).join(',');
  const [filterAccountId, setFilterAccountId] = useState(null), [filterName, setFilterName] = useState('');
  const [filterDomain, setFilterDomain] = useState('');
  const [filterStatus, setFilterStatus] = useState('');
  const [filterOpen, setFilterOpen] = useState(false);
  const [queried, setQueried] = useState(false), [remoteUnits, setRemoteUnits] = useState([]);
  const [lastQuery, setLastQuery] = useState(null), [listBusy, setListBusy] = useState(false);
  const [listError, setListError] = useState(''), [selectedUnits, setSelectedUnits] = useState([]);
  const [editing, setEditing] = useState(null), [editLoading, setEditLoading] = useState('');
  const [savingEdit, setSavingEdit] = useState(false), [archiving, setArchiving] = useState(false);
  const siteGeneration = useRef(0);
  const listGeneration = useRef(0);
  const [open, setOpen] = useState(false), [mode, setMode] = useState('batch');
  const [accountId, setAccountId] = useState(null), [siteNames, setSiteNames] = useState([]);
  const [sites, setSites] = useState([]), [knownDomains, setKnownDomains] = useState([]);
  const [networkSizes, setNetworkSizes] = useState([]), [sizeBusy, setSizeBusy] = useState(false);
  const [sizeError, setSizeError] = useState('');
  const [domainChoices, setDomainChoices] = useState({}), [domainSearch, setDomainSearch] = useState({});
  const [nextSites, setNextSites] = useState('');
  const [inventoryBusy, setInventoryBusy] = useState(false), [inventoryError, setInventoryError] = useState('');
  const [inventoryVersion, setInventoryVersion] = useState(0);
  const [single, setSingle] = useState(newRow()), [batchRows, setBatchRows] = useState(initialBatch);
  const [creationDate, setCreationDate] = useState(() => dayjs());
  const [description, setDescription] = useState(''), [adsenseEnabled, setAdsenseEnabled] = useState(false);
  const [targetWindow, setTargetWindow] = useState('TOP');
  const [creations, setCreations] = useState([]), [results, setResults] = useState([]);
  const [domainMap, setDomainMap] = useState([]);
  const [bulkOpen, setBulkOpen] = useState(false), [bulkInput, setBulkInput] = useState('');
  const [bulkAction, setBulkAction] = useState('archive');
  const [bulkPreview, setBulkPreview] = useState(null), [bulkBusy, setBulkBusy] = useState(false);
  const [bulkError, setBulkError] = useState('');
  const [activating, setActivating] = useState(''), [batchActivating, setBatchActivating] = useState(false);
  const [publishing, setPublishing] = useState(false), [retrying, setRetrying] = useState(null);

  const loadCreations = async () => {
    const [history, mapping] = await Promise.all([
      api('/api/admin/gam-ad-units'), api('/api/admin/gam-ad-units/domain-map')
    ]);
    setCreations(history.items || []);
    setDomainMap(mapping.items || []);
  };
  useEffect(() => { loadCreations().catch(error => message.error(error.message)); }, []);
  const creationByResource = useMemo(() => indexCreationRecords(domainMap), [domainMap]);
  const withDomain = row => ({ ...row, ...resolveAdUnitDomain(row,
    creationByResource.get(String(row.networkCode) + ':' + row.name)) });
  const unitByName = useMemo(() => new Map(remoteUnits.map(row => [row.name, row])), [remoteUnits]);
  const displayedUnits = useMemo(() => filterGamUnits(remoteUnits.filter(row => Boolean(row.parentAdUnit)).map(withDomain), lastQuery || {}),
    [remoteUnits, creationByResource, lastQuery]);
  useEffect(() => {
    if (!open || !accountId) return;
    let current = true;
    setInventoryBusy(true); setInventoryError('');
    Promise.allSettled([
      api('/api/admin/gam-accounts/' + accountId + '/sites'),
      api('/api/admin/gam-accounts/' + accountId + '/site-domains')
    ]).then(([siteResult, domainResult]) => {
      if (!current) return;
      if (siteResult.status === 'fulfilled') {
        setSites(siteResult.value.items || []); setNextSites(siteResult.value.nextPageToken || '');
      } else setInventoryError(siteResult.reason.message);
      if (domainResult.status === 'fulfilled') setKnownDomains(domainResult.value.items || []);
      else message.warning('已同步子网站暂未加载，仍可手动输入');
    })
      .finally(() => { if (current) setInventoryBusy(false); });
    return () => { current = false; siteGeneration.current += 1; };
  }, [open, accountId, inventoryVersion]);
  useEffect(() => {
    if (!open || !accountId) return;
    let current = true;
    setNetworkSizes([]); setSizeBusy(true); setSizeError('');
    (async () => {
      const items = [], seen = new Set();
      let pageToken = '';
      do {
        const query = pageToken ? '?pageToken=' + encodeURIComponent(pageToken) : '';
        const result = await api('/api/admin/gam-accounts/' + accountId + '/ad-unit-sizes' + query);
        items.push(...(result.items || []));
        const next = result.nextPageToken || '';
        if (next && seen.has(next)) throw new Error('GAM 尺寸分页重复');
        seen.add(next);
        pageToken = next;
      } while (pageToken && items.length < 1000);
      if (pageToken) throw new Error('GAM 尺寸数量超出限制');
      if (current) setNetworkSizes(gamBrowserSizes(items));
    })().catch(error => { if (current) setSizeError(error.message); })
      .finally(() => { if (current) setSizeBusy(false); });
    return () => { current = false; };
  }, [open, accountId]);

  const searchUnits = async (query = { accountId: filterAccountId, name: filterName, domain: filterDomain, status: filterStatus }) => {
    const domain = String(query.domain || '').trim();
    if (domain && (!siteDomain(domain) || /\s/.test(domain))) return message.warning('请输入完整主域名或子域名');
    query = { ...query, domain: domain ? siteDomain(domain) : '', name: String(query.name || '').trim() };
    const chosen = query.accountId ? listAccounts.filter(item => item.id === query.accountId) : listAccounts;
    if (!chosen.length) return message.warning('暂无可查询的 GAM 账号');
    const generation = ++listGeneration.current;
    setRemoteUnits([]); setSelectedUnits([]); setQueried(true); setListBusy(true); setListError(''); setLastQuery(query);
    const results = await Promise.allSettled(chosen.map(async account => {
      let pageToken = '', count = 0;
      const seen = new Set();
      do {
        // Scan every GAM page, then match both display name and code locally.
        const params = new URLSearchParams({ statuses: query.status || '' });
        if (pageToken) params.set('pageToken', pageToken);
        const result = await api('/api/admin/gam-accounts/' + account.id + '/ad-units?' + params);
        if (generation !== listGeneration.current) return;
        const rows = (result.items || []).map(row => ({ ...row, gamAccountId: account.id,
          accountName: account.name, networkCode: account.networkCode, accountEnabled: Boolean(account.enabled) }));
        setRemoteUnits(previous => [...previous, ...rows]);
        count += rows.length;
        const next = result.nextPageToken || '';
        if (next && seen.has(next)) throw new Error('GAM 广告单元分页重复');
        seen.add(next);
        pageToken = next;
      } while (pageToken && count < 10000);
      if (pageToken) throw new Error('该账号广告单元超过 10000 个，请缩小筛选范围');
    }));
    if (generation !== listGeneration.current) return;
    const failed = results.map((result, index) => result.status === 'rejected'
      ? chosen[index].name + '：' + result.reason.message : '').filter(Boolean);
    if (failed.length) setListError('部分账号查询失败：' + failed.join('；'));
    setListBusy(false);
  };
  const openFilter = () => {
    setFilterAccountId(lastQuery?.accountId ?? null);
    setFilterName(lastQuery?.name || '');
    setFilterDomain(lastQuery?.domain || '');
    setFilterStatus(lastQuery?.status || '');
    setFilterOpen(true);
  };
  const applyFilters = () => {
    void searchUnits({ accountId: filterAccountId, name: filterName, domain: filterDomain, status: filterStatus });
    setFilterOpen(false);
  };
  const clearFilters = () => {
    setFilterAccountId(null);
    setFilterName('');
    setFilterDomain('');
    setFilterStatus('');
  };
  useEffect(() => {
    if (accountListKey) searchUnits({ accountId: null, name: '', status: '' });
    return () => { listGeneration.current += 1; };
  }, [accountListKey]);
  const chooseAccount = value => {
    siteGeneration.current += 1;
    setAccountId(value); setSites([]); setKnownDomains([]); setNetworkSizes([]); setSizeError(''); setNextSites('');
    setSiteNames([]); setDomainChoices({}); setDomainSearch({}); setInventoryError('');
  };
  const loadMoreSites = async () => {
    if (!nextSites || !accountId || inventoryBusy) return;
    const generation = siteGeneration.current;
    setInventoryBusy(true);
    try {
      const result = await api('/api/admin/gam-accounts/' + accountId + '/sites?pageToken=' + encodeURIComponent(nextSites));
      if (generation !== siteGeneration.current) return;
      setSites(previous => [...new Map([...previous, ...(result.items || [])].map(item => [item.name, item])).values()]);
      setNextSites(result.nextPageToken || '');
    } catch (error) { if (generation === siteGeneration.current) message.error(error.message); }
    finally { if (generation === siteGeneration.current) setInventoryBusy(false); }
  };
  const openCreator = () => {
    setMode('batch'); setSingle(newRow()); setBatchRows(initialBatch()); setResults([]);
    setCreationDate(dayjs());
    setDescription(''); setAdsenseEnabled(false); setTargetWindow('TOP');
    chooseAccount(filterAccountId && activeAccounts.some(item => item.id === filterAccountId) ? filterAccountId : null);
    setOpen(true);
  };
  const updateBatchRow = (id, changes) => setBatchRows(previous => previous.map(row => row.id === id ? { ...row, ...changes } : row));
  const addBatchTemplate = suffix => {
    const template = batchUnitTemplates.find(item => item.suffix === suffix);
    if (template) setBatchRows(previous => [...previous, {
      ...newRow(template.type, template.bannerNo), fixedSuffix: template.suffix
    }]);
  };
  const preparedItems = () => prepareGamUnitItems({ accountId, siteNames, sites, domainChoices,
    rows: mode === 'single' ? [single] : batchRows, creationDate: creationDate?.format('YYYY-MM-DD'),
    description, adsenseEnabled, targetWindow, single: mode === 'single' });
  const publish = async () => {
    let items;
    try { items = preparedItems(); } catch (error) { message.warning(error.message); return; }
    setPublishing(true);
    try {
      const result = mode === 'single'
        ? await api('/api/admin/gam-ad-units', { method: 'POST', body: JSON.stringify(items[0]) })
        : await api('/api/admin/gam-ad-units/batch', { method: 'POST', body: JSON.stringify({ gamAccountId: accountId, items }) });
      const rows = mode === 'single' ? [{ status: 'created', code: items[0].code, domain: items[0].domain, item: result.item }]
        : (result.results || []).map(row => ({ ...row, domain: items[row.index]?.domain || '' }));
      setResults(rows); setOpen(false); await loadCreations();
      if (!lastQuery?.accountId || lastQuery.accountId === accountId) await searchUnits(lastQuery || { accountId: null, name: '', domain: '', status: '' });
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
      await searchUnits(lastQuery || { accountId: null, name: '', domain: '', status: '' });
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
      await searchUnits(lastQuery || { accountId: null, name: '', domain: '', status: '' });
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
        await searchUnits(lastQuery || { accountId: null, name: '', domain: '', status: '' });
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
  let previewItems = [], previewError = '';
  try {
    if (accountId && siteNames.length) previewItems = preparedItems();
    const existing = creations.filter(row => Number(row.gamAccountId) === Number(accountId));
    for (const item of previewItems) {
      if (existing.some(row => row.adUnitCode?.toLowerCase() === item.code.toLowerCase())) { previewError = '当前账号已有相同代码：' + item.code; break; }
      if (existing.some(row => row.displayName?.toLowerCase() === item.name.toLowerCase())) { previewError = '当前账号已有相同名称：' + item.name; break; }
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
    { title: '广告单元', dataIndex: 'displayName', width: 210 }, { title: '代码', dataIndex: 'adUnitCode', width: 200 },
    { title: '状态', dataIndex: 'status', width: 95, render: value => <Tag color={value === 'created' ? 'green' : 'red'}>{value === 'created' ? '已同步' : '失败'}</Tag> },
    { title: 'GAM 资源名 / 错误', width: 280, ellipsis: true, render: (_, row) => row.providerId || row.publishError },
    { title: '操作', width: 80, render: (_, row) => row.status === 'failed' && <Popconfirm title={'重试同步 ' + row.adUnitCode + '？'} onConfirm={() => retry(row)}><Button size="small" loading={retrying === row.id}>重试</Button></Popconfirm> }
  ];
  const remoteColumns = [
    { title: '广告单元', dataIndex: 'displayName', width: 330, className:'inventory-identity-cell', render: (value, row) => <div className="table-identity">
      <strong>{value}</strong><span title={row.adUnitCode} className="gam-inventory-code">{row.adUnitCode || '—'}</span>
    </div> },
    { title: 'GAM 账号', dataIndex: 'accountName', width: 190, render: value => <><span className="inventory-cell-label">GAM 账号</span>{value}</> },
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
      <Space wrap>
        <Button icon={<FilterOutlined/>} onClick={openFilter}>筛选</Button>
        {lastQuery?.accountId && <Tag>{listAccounts.find(item => item.id === lastQuery.accountId)?.name || 'GAM 账号'}</Tag>}
        {lastQuery?.domain && <Tag>{lastQuery.domain}</Tag>}
        {lastQuery?.name && <Tag>{lastQuery.name}</Tag>}
        {lastQuery?.status && <Tag>{lastQuery.status === 'ACTIVE' ? '激活' : lastQuery.status === 'INACTIVE' ? '停用' : '已归档'}</Tag>}
      </Space>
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
        <label>广告单元<Input style={{ marginTop: 6 }} placeholder="名称或代码" value={filterName} allowClear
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
        pagination={{ pageSize: 20, hideOnSinglePage:true }} locale={{ emptyText: <Empty description={queried ? '没有匹配的广告单元' : '正在读取 GAM 广告单元'}/> }}/>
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
    <Modal title="新建广告单元" open={open} width={760} onCancel={() => { if (!publishing) setOpen(false); }} maskClosable={!publishing} closable={!publishing} footer={<Space><Button disabled={publishing} onClick={() => setOpen(false)}>取消</Button><Button type="primary" loading={publishing} disabled={inventoryBusy || Boolean(previewError) || !previewItems.length} onClick={publish}>{mode === 'batch' ? '批量创建' : '创建并同步'}</Button></Space>}>
      <div style={{ maxHeight: '68vh', overflowY: 'auto', paddingRight: 8 }}>
        <Row gutter={[16, 12]}>
          <Col xs={24} sm={12}><Text><Text type="danger">* </Text>账号</Text><Select showSearch optionFilterProp="label" style={{ width: '100%', marginTop: 6 }} placeholder="请选择账号" value={accountId} onChange={chooseAccount} options={accountOptions}/></Col>
          <Col xs={24} sm={12}><Text><Text type="danger">* </Text>网站</Text><Select mode={mode === 'batch' ? 'multiple' : undefined} showSearch optionFilterProp="label" style={{ width: '100%', marginTop: 6 }} placeholder="从 GAM Sites 选择网站" value={mode === 'batch' ? siteNames : siteNames[0]} onChange={value => setSiteNames(Array.isArray(value) ? value : value ? [value] : [])} loading={inventoryBusy} disabled={!accountId} options={sites.map(item => ({ value: item.name, label: siteDomain(item.url) + (item.approvalStatus ? ' · ' + item.approvalStatus : '') }))}/>{nextSites && <Button size="small" onClick={loadMoreSites} loading={inventoryBusy}>加载更多网站</Button>}</Col>
          <Col span={24}><Text><Text type="danger">* </Text>命名日期</Text><div style={{ marginTop: 6 }}><DatePicker value={creationDate} onChange={setCreationDate} format="YYMMDD" allowClear={false} aria-label="命名日期"/><Text type="secondary" style={{ marginLeft: 12 }}>名称为版位_域名；代码为年月日-域名-版位</Text></div></Col>
          <Col span={24}><Alert type="info" showIcon message="创建层级：顶级广告单元" description="系统自动使用当前 GAM 账号的网络根单元，无需选择现有广告单元。"/></Col>
        </Row>
        {inventoryError && <Alert type="error" style={{ marginTop: 12 }} showIcon message={'GAM 目录加载失败：' + inventoryError} action={<Button size="small" onClick={() => setInventoryVersion(value => value + 1)}>重试</Button>}/>}
        {accountId && <Text type={sizeError ? 'warning' : 'secondary'} style={{ display: 'block', marginTop: 8 }}>
          {sizeBusy ? '正在读取该账号的 GAM 尺寸…' : sizeError ? 'GAM 尺寸暂不可用，仍可使用模板或手动输入：' + sizeError : '已读取该账号的 GAM 可选尺寸；模板和手动输入仍可使用。'}
        </Text>}
        {siteNames.map(siteName => {
          const site = sites.find(item => item.name === siteName);
          return site && <SiteDomainPicker key={siteName} site={site} knownDomains={knownDomains}
            selected={domainChoices[siteName] || []} search={domainSearch[siteName] || ''} single={mode === 'single'}
            onSearch={value => setDomainSearch(previous => ({ ...previous, [siteName]: value }))}
            onSelect={value => setDomainChoices(previous => ({ ...previous, [siteName]: value }))}/>;
        })}
        {previewError && <Alert type="warning" showIcon style={{ marginTop: 12 }} message={previewError}/>}
        {previewItems.length > 0 && <Alert type="info" showIcon style={{ marginTop: 12 }}
          message={'本次将创建 ' + previewItems.length + ' 个广告单元' + (mode === 'batch' ? '；名称按版位_域名命名，代码按日期和域名生成' : '')}
          description={<div data-testid="gam-unit-preview" style={{ maxHeight: 160, overflowY: 'auto' }}>{previewItems.map((item, index) => <div key={index} style={{ overflowWrap: 'anywhere' }}>{index + 1}. {item.name}{item.name !== item.code ? ' · ' + item.code : ''}</div>)}</div>}/>}
        <Tabs style={{ marginTop: 16 }} activeKey={mode} onChange={value => { setMode(value); if (value === 'single') { setSiteNames(previous => previous.slice(0, 1)); setDomainChoices(previous => Object.fromEntries(Object.entries(previous).map(([key, domains]) => [key, domains.slice(0, 1)]))); } }} items={[
          { key: 'single', label: '创建单个', children: <UnitFields row={single} index={0} networkSizes={networkSizes} onChange={changes => setSingle(previous => ({ ...previous, ...changes }))}/> },
          { key: 'batch', label: '批量创建', children: <>
            <Space wrap>
              <Text>每个域名的创建模板</Text><Tag>{batchRows.length} / {batchUnitTemplates.length}</Tag>
              {batchRows.length < batchUnitTemplates.length && <Select
                size="small" placeholder="添加版位" style={{ minWidth: 190 }} disabled={publishing}
                value={null}
                options={batchUnitTemplates.filter(template => !batchRows.some(row => row.fixedSuffix === template.suffix))
                  .map(template => ({ value: template.suffix, label: template.suffix }))}
                onChange={addBatchTemplate}/>}
              <Button size="small" disabled={publishing || batchRows.length === defaultBatchUnitTemplates.length &&
                batchRows.every((row, index) => row.fixedSuffix === defaultBatchUnitTemplates[index].suffix)}
                onClick={() => setBatchRows(initialBatch())}>恢复截图默认模板</Button>
            </Space>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 10 }}>
              {batchRows.map(row => <Tag key={row.id}>{row.fixedSuffix}</Tag>)}
            </div>
            <Collapse style={{ marginTop: 12 }} items={[{ key: 'sizes', label: '广告尺寸设置', children: batchRows.length
              ? batchRows.map(row => <UnitFields key={row.id} row={row} networkSizes={networkSizes} publishing={publishing}
                  onRemove={() => setBatchRows(previous => previous.filter(item => item.id !== row.id))}
                  onChange={changes => updateBatchRow(row.id, changes)}/>)
              : <Text type="secondary">请至少保留一个广告模板</Text>
            }]}/>
          </> }
        ]}/>
        <Collapse size="small" items={[{ key: 'advanced', label: '更多设置', children: <Row gutter={[16, 12]}>
          <Col span={24}><Text>说明</Text><Input maxLength={500} style={{ marginTop: 6 }} value={description} onChange={event => setDescription(event.target.value)}/></Col>
          <Col xs={12}><Text>目标窗口</Text><Select style={{ width: '100%', marginTop: 6 }} value={targetWindow} onChange={setTargetWindow} options={[{ value: '', label: '继承网络根单元' }, { value: 'TOP', label: 'TOP' }, { value: 'BLANK', label: 'BLANK' }]}/></Col>
          <Col xs={12}><Text>启用 AdSense</Text><div style={{ marginTop: 10 }}><Switch checked={adsenseEnabled} onChange={setAdsenseEnabled}/></div></Col>
        </Row> }]}/>
        <Text type="secondary">所选域名用于本站关联；GAM 广告单元创建在网络根单元下。手动输入仅验证所属主域名，不代表已通过 GAM 网站审核。</Text>
      </div>
    </Modal>
  </Space>;
}
