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
export async function sessionJson(path, options = {}) {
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
