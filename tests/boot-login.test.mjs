import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import { viewForPath } from '../src/navigation.js';
import vm from 'node:vm';

const html = await readFile(new URL('../index.html', import.meta.url), 'utf8');
const boot = (await readFile(new URL('../src/boot.js', import.meta.url), 'utf8'))
  .replace("import { viewForPath } from './navigation.js';", '')
  .replace("import { startViewReads } from './viewReads.js';", 'const startViewReads = () => {};')
  .replace("import { preloadView } from './viewModules.js';", 'const preloadView = () => {};')
  .replace("import { sessionFetch } from './sessionFetch.js';", '')
  .replace("import { previewApiPath, previewUserId } from './channelPreview.js';", '')
  .replace("import { getLocale, setLocale, startI18n } from './i18n.js';", '')
  .replace("import('./main.jsx')", 'globalThis.__loadApp()')
  .replace("import('./RevenueChart.jsx')", 'globalThis.__loadChart()')
  .replace("import('./ReportExplorer.jsx')", 'globalThis.__loadSecondary()')
  .replace("import('./AdminPages.jsx')", 'globalThis.__loadSecondary()');

function start({ loginResponse, loadApp, dashboardResponse, pathname = '/', sessionExpired = false }) {
  const listeners = {};
  const button = { disabled: false, textContent: '登录' };
  const form = {
    querySelector: () => button,
    addEventListener: (name, handler) => { listeners[name] = handler; },
    elements: { namedItem: name => ({ value: name === 'email' ? 'admin@example.test' : 'secret' }) }
  };
  const makeNode = () => ({ hidden: false, textContent: '',
    classList: { add() {}, remove() {} }, addEventListener() {}, setAttribute() {} });
  const status = makeNode();
  const retry = { ...makeNode(), hidden: true };
  const loginPage = makeNode();
  const calls = [];
  const nodes = new Map([['boot-login', form], ['boot-status', status], ['boot-retry', retry]]);
  const document = { getElementById: id => {
    if (!nodes.has(id)) nodes.set(id, makeNode());
    return nodes.get(id);
  }, querySelector: () => loginPage };
  const fetchStub = async (path, options) => {
    calls.push({ path, options });
    if (path === '/api/auth/me') return { ok: false };
    if (path.startsWith('/api/dashboard')) return dashboardResponse || { ok: true,
      json: async () => ({ summary: { revenue: 12, impressions: 34 }, trend: [], topUrls: [] }) };
    return loginResponse;
  };
  const context = {
    document, URLSearchParams, console, viewForPath, readCached: () => null, rememberRead() {},
    window: { location: { pathname, hostname: 'adx.geekforest.ai', search: '', reload() {} }, setTimeout() {} },
    sessionStorage: { getItem: key => sessionExpired && key === 'adx_session_reauth' ? '1' : null, setItem() {}, removeItem() {} },
    fetch: fetchStub, sessionFetch: fetchStub, previewApiPath: path => path, previewUserId: () => null,
    __loadApp: loadApp, getLocale: () => 'zh', setLocale() {}, startI18n: async () => {},
    __loadChart: async () => ({}),
    __loadSecondary: async () => ({})
  };
  vm.runInNewContext(boot, context);
  return { listeners, button, status, retry, calls, loginPage };
}

test('login submits immediately and keeps the page visible until the workspace is ready', async () => {
  assert.match(html, /<button type="submit">登录<\/button>/);
  assert.doesNotMatch(html, /boot-workspace|quick-page-preview|页面正在打开/);
  let resolveApp;
  const page = start({ loginResponse: { ok: true, json: async () => ({ user: { role: 'admin' } }) },
    loadApp: () => new Promise(resolve => { resolveApp = resolve; }) });
  assert.equal(page.button.disabled, false);
  const submit = page.listeners.submit({ preventDefault() {} });
  await new Promise(setImmediate);
  assert.equal(page.calls.some(call => call.path === '/api/auth/login'), true);
  assert.equal(page.loginPage.hidden, false);
  assert.equal(page.button.disabled, true);
  resolveApp({ mountApp: async () => { page.loginPage.hidden = true; } });
  await submit;
  assert.equal(page.loginPage.hidden, true);
});

test('successful login switches directly to the real application', async () => {
  let finishMount;
  let mountedUser;
  const page = start({ loginResponse: { ok: true, json: async () => ({ user: { role: 'admin' } }) },
    loadApp: async () => ({ mountApp: async (user, view, initialDashboard) => {
      mountedUser = user;
      assert.equal(view, 'dashboard');
      assert.ok(initialDashboard.promise);
      await new Promise(resolve => { finishMount = resolve; });
      page.loginPage.hidden = true;
    } }) });
  await new Promise(setImmediate);
  const submit = page.listeners.submit({ preventDefault() {} });
  await new Promise(setImmediate);
  assert.equal(page.calls.some(call => call.path === '/api/auth/login'), true);
  assert.equal(page.loginPage.hidden, false);
  assert.equal(page.button.textContent, '正在登录…');
  assert.doesNotMatch(boot, /正在进入后台/);
  finishMount();
  await submit;
  assert.equal(mountedUser.role, 'admin');
  assert.equal(page.loginPage.hidden, true);
  assert.equal(page.calls.some(call => call.path.startsWith('/api/dashboard?')), true);
});

test('restricted login skips dashboard prefetch and opens the first granted menu', async () => {
  let mountedView;
  const page = start({ loginResponse: { ok: true, json: async () => ({ user: {
    role: 'admin', isSuperAdmin: false, sidebarPermissions: ['reports']
  } }) }, loadApp: async () => ({ mountApp: async (_user, view) => {
    mountedView = view;
    page.loginPage.hidden = true;
  } }) });
  await page.listeners.submit({ preventDefault() {} });
  assert.equal(mountedView, 'reports');
  assert.equal(page.calls.some(call => call.path.startsWith('/api/dashboard?')), false);
});

test('application load failure leaves a retryable login page', async () => {
  const page = start({ loginResponse: { ok: true, json: async () => ({ user: { role: 'admin' } }) },
    loadApp: async () => { throw new Error('asset_failed'); } });
  await page.listeners.submit({ preventDefault() {} });
  assert.equal(page.loginPage.hidden, false);
  assert.equal(page.button.disabled, false);
  assert.equal(page.retry.hidden, false);
  assert.match(page.status.textContent, /后台资源加载失败/);
});

test('expired session opens a clean login screen without fetching old data', async () => {
  const page = start({ sessionExpired: true, loadApp: async () => ({}),
    loginResponse: { ok: false } });
  await new Promise(setImmediate);
  assert.match(page.status.textContent, /登录已过期/);
  assert.equal(page.calls.some(call => call.path === '/api/auth/me'), false);
  assert.equal(page.calls.some(call => call.path.startsWith('/api/dashboard')), false);
});

test('a cold dashboard mounts while its report is still pending', async () => {
  let mounted;
  const page = start({ loginResponse: { ok: true, json: async () => ({ user: { role: 'channel' } }) },
    dashboardResponse: new Promise(() => {}),
    loadApp: async () => ({ mountApp: (_user, view, initial) => { mounted = view; assert.ok(initial.promise); } }) });
  await page.listeners.submit({ preventDefault() {} });
  assert.equal(mounted, 'dashboard');
  assert.equal(page.calls.filter(call => call.path.startsWith('/api/dashboard')).length, 1);
});

test('opening a report directly skips dashboard queries', async () => {
  let mounted;
  const page = start({ pathname: '/reports', loginResponse: { ok: true, json: async () => ({ user: { role: 'channel' } }) },
    loadApp: async () => ({ mountApp: (_user, view, initial) => { mounted = view; assert.equal(initial, null); } }) });
  await page.listeners.submit({ preventDefault() {} });
  assert.equal(mounted, 'reports');
  assert.equal(page.calls.some(call => call.path.startsWith('/api/dashboard')), false);
});
