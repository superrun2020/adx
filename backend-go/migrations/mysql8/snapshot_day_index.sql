-- Existing installations only. Skip the online build if already applied.
SET @snapshot_ddl=IF(EXISTS(SELECT 1 FROM information_schema.statistics
 WHERE table_schema=DATABASE() AND table_name='revenue_raw_snapshots' AND index_name='idx_snap_reconcile_day'),
 'SELECT 1','ALTER TABLE revenue_raw_snapshots ADD INDEX idx_snap_reconcile_day (stat_date,site_domain(80),channel_id,source_kind,pull_date,account_id(64),pull_batch_id), ALGORITHM=INPLACE, LOCK=NONE');
PREPARE snapshot_index FROM @snapshot_ddl;
EXECUTE snapshot_index;
DEALLOCATE PREPARE snapshot_index;
