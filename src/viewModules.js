export const loadReports = () => import('./ReportExplorer.jsx');
export const loadAdmin = () => import('./AdminPages.jsx');
export const loadLinks = () => import('./LinkManager.jsx');
export const loadMonitor = () => import('./RegressionMonitor.jsx');
export const loadBot = () => import('./BotReport.jsx');
export const loadPortal = () => import('./ChannelPortalPage.jsx');
export const loadBilling = () => import('./BillingCenter.jsx');
export const loadKey = () => import('./ChannelApiKeyPage.jsx');

const views = {
  reports:loadReports, links:loadLinks, regression:loadMonitor, 'channel-regression':loadMonitor,
  'bot-report':loadBot, 'channel-links':loadPortal, 'channel-contract':loadPortal,
  settlement:loadBilling, 'channel-billing':loadBilling, 'channel-api-key':loadKey,
};

export function preloadView(view) {
  if (view !== 'dashboard') (views[view] || loadAdmin)().catch(() => {});
}
