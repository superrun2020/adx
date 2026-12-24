import React from 'react';

// Give narrow cells a natural wrap point without changing the copied address.
export function AccountLabel({value}) {
  const label = String(value || '—');
  const at = label.indexOf('@');
  return at < 1 ? label : <>{label.slice(0, at)}<wbr/>{label.slice(at)}</>;
}
