import { useSyncExternalStore } from 'react';

const viewport = globalThis.matchMedia?.('(max-width: 850px)');
function subscribe(listener) {
  viewport?.addEventListener('change', listener);
  return () => viewport?.removeEventListener('change', listener);
}
export default function useMobileLayout() {
  return useSyncExternalStore(subscribe, () => viewport?.matches ?? false, () => false);
}
