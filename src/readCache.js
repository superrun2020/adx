const prefix = 'adx:read-cache:v2:';
const maxEntries = 8;
// A preview lives inside an authenticated operations page. Keep its results
// only for this page lifetime and key them by the selected publisher.
const previewEntries = new Map();

function keyFor(user) {
  if (!user?.id || user.readOnlyPreview) return '';
  return prefix + [user.id, user.role, user.channelId || 0].join(':');
}

export function readCached(user, path) {
  if (user?.readOnlyPreview && user.id) return previewEntries.get(JSON.stringify([user.id,user.channelId,path])) || null;
  const key = keyFor(user);
  if (!key) return null;
  try {
    const entries = JSON.parse(sessionStorage.getItem(key) || '{}');
    const entry = entries[path];
    return entry?.data?.ok === true ? entry : null;
  } catch { return null; }
}

export function rememberRead(user, path, data) {
  if (user?.readOnlyPreview && user.id && data?.ok === true) {
    const key = JSON.stringify([user.id,user.channelId,path]);
    previewEntries.delete(key);
    previewEntries.set(key,{savedAt:Date.now(),data});
    if (previewEntries.size > maxEntries) previewEntries.delete(previewEntries.keys().next().value);
    return;
  }
  const key = keyFor(user);
  if (!key || data?.ok !== true) return;
  try {
    const entries = JSON.parse(sessionStorage.getItem(key) || '{}');
    entries[path] = { savedAt: Date.now(), data };
    const paths = Object.keys(entries).sort((a, b) => entries[a].savedAt - entries[b].savedAt);
    for (const old of paths.slice(0, Math.max(0, paths.length - maxEntries))) delete entries[old];
    sessionStorage.setItem(key, JSON.stringify(entries));
  } catch { /* A full or disabled storage must not interrupt the report. */ }
}

export function clearCachedUser(user) {
  previewEntries.clear();
  const key = keyFor(user);
  if (!key) return;
  try { sessionStorage.removeItem(key); } catch { /* Storage may be disabled. */ }
}
