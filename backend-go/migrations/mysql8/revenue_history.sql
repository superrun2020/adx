-- Run once after seeding existing GAM facts. Only completed publisher days
-- with a matching account + domain are used. Unobserved measures remain NULL.
START TRANSACTION;
SELECT id FROM adx_storage_state WHERE id=1 FOR UPDATE;
CREATE TEMPORARY TABLE first_observations AS
SELECT d.soap_account_id,d.report_date,d.domain,MIN(d.run_id) run_id
FROM regression_daily_snapshots d JOIN regression_runs r ON r.id=d.run_id
JOIN soap_accounts a ON a.id=d.soap_account_id
WHERE r.status='success' AND a.rest_network_timezone IN ('Asia/Singapore','Asia/Shanghai')
AND d.report_date<DATE(r.finished_at+INTERVAL 8 HOUR)
GROUP BY d.soap_account_id,d.report_date,d.domain;
INSERT INTO revenue_pull_batches(origin,run_id,pull_date,source_file,pulled_at)
SELECT DISTINCT 'history',r.id,DATE(r.finished_at+INTERVAL 8 HOUR),'regression_daily_snapshots',r.finished_at
FROM first_observations x JOIN regression_runs r ON r.id=x.run_id;
INSERT INTO revenue_raw_snapshots(pull_batch_id,pull_date,stat_date,site_domain,account_id,channel_id,source_kind,
 raw_revenue,upstream_payable,channel_settlement,requests,matched_requests,impressions,clicks)
SELECT b.id,b.pull_date,d.report_date,d.domain,u.account_key,k.channel_id,'G',d.revenue,
 NULL,NULL,
 d.requests,NULL,d.impressions,d.clicks
FROM first_observations x JOIN regression_daily_snapshots d
 ON x.run_id=d.run_id AND x.report_date=d.report_date AND x.domain=d.domain
JOIN revenue_pull_batches b ON b.origin='history' AND b.run_id=x.run_id
JOIN upstream_accounts u ON u.soap_account_id=d.soap_account_id
JOIN revenue_daily_keys k ON k.stat_date=d.report_date AND k.account_id=u.account_key AND k.site_domain=d.domain AND k.source_kind='G'
JOIN revenue_raw_snapshots s ON s.id=k.first_id
JOIN revenue_pull_batches base ON base.id=s.pull_batch_id AND base.origin='baseline';
UPDATE revenue_daily_keys k JOIN revenue_raw_snapshots h
 ON h.stat_date=k.stat_date AND h.site_domain=k.site_domain AND h.account_id=k.account_id AND h.channel_id=k.channel_id AND h.source_kind=k.source_kind
JOIN revenue_pull_batches b ON b.id=h.pull_batch_id AND b.origin='history'
LEFT JOIN revenue_period_locks l ON l.original_month=LEFT(k.stat_date,7)
SET k.first_id=h.id WHERE l.original_month IS NULL;
UPDATE adx_storage_state SET revision=revision+1 WHERE id=2;
COMMIT;
