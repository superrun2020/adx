import { previewApiPath, previewUserId } from './channelPreview.js';

const reauthKey = 'adx_session_reauth';
let redirecting = false;

// A stale tab can outlive its session. Return to the login screen once instead
// of letting every report display its own "unauthorized" error.
export async function sessionFetch(path, options) {
  const response = await fetch(previewApiPath(path), options);
  if (response.status !== 401 || previewUserId() !== null) return response;
  if (!redirecting) {
    redirecting = true;
    try { sessionStorage.setItem(reauthKey, '1'); } catch { /* Private mode may block storage. */ }
    window.location.reload();
  }
  // The document is navigating; do not deliver an obsolete response to a view.
  return new Promise(() => {});
}

// A proxy's HTML error page or a truncated response must never look like an
// empty report or a successful mutation. Do not retry writes automatically.
async function fetchJson(path, options) {
  const headers = new Headers(options.headers);
  if (typeof options.body === 'string' && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  const response = await sessionFetch(path, { credentials:'include', ...options, headers });
  let data;
  try {
    data = await response.json();
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new Error(response.ok ? 'invalid_json_response' : 'http_' + response.status);
  }
  if (!response.ok || data?.ok === false) throw new Error(data?.error || 'http_' + response.status);
  if (!data || typeof data !== 'object' || Array.isArray(data)) throw new Error('invalid_json_response');
  return data;
}

export function records(value) {
  if (value == null) return [];
  if (!Array.isArray(value) || value.some(row => !row || typeof row !== 'object' || Array.isArray(row))) {
    throw new Error('invalid_list_response');
  }
  return value;
}

// Only the first render of the selected page may consume these GETs. No
// response is cached across navigations, users, previews or mutations.
const prepared = new Map();
function discardReads() {
  for (const entry of prepared.values()) {
    clearTimeout(entry.expiry);
    entry.controller.abort();
  }
  prepared.clear();
}

export function prepareReads(paths) {
  discardReads();
  for (const path of new Set(paths)) {
    const key = previewApiPath(path);
    const controller = new AbortController();
    const promise = fetchJson(path, { signal:controller.signal, cache:'no-store' });
    // A navigation may be abandoned before the component claims the result.
    promise.catch(() => {});
    const expiry = setTimeout(() => {
      prepared.delete(key);
      controller.abort();
    }, 10000);
    prepared.set(key, { controller, promise, expiry });
  }
}

export async function sessionJson(path, options = {}) {
  if ((options.method || 'GET').toUpperCase() !== 'GET') {
    discardReads();
    return fetchJson(path, options);
  }
  const key = previewApiPath(path);
  const entry = prepared.get(key);
  if (!entry || Object.keys(options).some(k => !['signal','cache','method'].includes(k)) ||
      (options.cache && options.cache !== 'no-store')) return fetchJson(path, options);
  prepared.delete(key);
  clearTimeout(entry.expiry);
  const signal = options.signal;
  const abort = () => entry.controller.abort();
  if (signal?.aborted) abort();
  signal?.addEventListener('abort', abort, {once:true});
  try {
    const data = await entry.promise;
    signal?.throwIfAborted();
    return data;
  } finally {
    signal?.removeEventListener('abort', abort);
  }
}
