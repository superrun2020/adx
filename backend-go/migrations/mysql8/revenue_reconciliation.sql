-- Revenue reconciliation tables for MySQL 8.0.
-- This migration is additive. It does not alter or delete revenue_facts.

CREATE TABLE IF NOT EXISTS revenue_raw_snapshots (
  id BIGINT NOT NULL AUTO_INCREMENT,
  pull_batch_id BIGINT NOT NULL COMMENT 'soap_sync_runs.id or another immutable pull batch id',
  pull_date DATE NOT NULL COMMENT 'date on which the upstream API was pulled',
  stat_date DATE NOT NULL COMMENT 'upstream reporting date',
  site_domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  account_id VARCHAR(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  channel_id BIGINT NOT NULL DEFAULT 0 COMMENT '0 means unassigned',
  raw_revenue DECIMAL(20,6) NOT NULL DEFAULT 0,
  requests BIGINT NOT NULL DEFAULT 0,
  impressions BIGINT NOT NULL DEFAULT 0,
  clicks BIGINT NOT NULL DEFAULT 0,
  source_file VARCHAR(512) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uq_revenue_raw_snapshot_batch (pull_batch_id,stat_date,site_domain,account_id,channel_id),
  KEY idx_revenue_raw_snapshot_stat (stat_date,site_domain,account_id,channel_id),
  KEY idx_revenue_raw_snapshot_pull (pull_date,pull_batch_id),
  CONSTRAINT fk_revenue_raw_snapshot_batch FOREIGN KEY (pull_batch_id) REFERENCES soap_sync_runs(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_daily_current (
  stat_date DATE NOT NULL,
  site_domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  account_id VARCHAR(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  channel_id BIGINT NOT NULL DEFAULT 0,
  first_snapshot_id BIGINT NOT NULL,
  latest_snapshot_id BIGINT NOT NULL,
  first_raw_revenue DECIMAL(20,6) NOT NULL DEFAULT 0,
  current_raw_revenue DECIMAL(20,6) NOT NULL DEFAULT 0,
  diff_amount DECIMAL(20,6) NOT NULL DEFAULT 0 COMMENT 'current_raw_revenue - first_raw_revenue',
  requests BIGINT NOT NULL DEFAULT 0,
  impressions BIGINT NOT NULL DEFAULT 0,
  clicks BIGINT NOT NULL DEFAULT 0,
  data_status VARCHAR(16) NOT NULL DEFAULT '预估中' COMMENT '预估中/已核减/已关账',
  first_seen_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  latest_seen_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (stat_date,site_domain,account_id,channel_id),
  KEY idx_revenue_daily_current_domain (site_domain,stat_date),
  KEY idx_revenue_daily_current_channel (channel_id,stat_date),
  KEY idx_revenue_daily_current_status (data_status,stat_date),
  CONSTRAINT fk_revenue_daily_current_first FOREIGN KEY (first_snapshot_id) REFERENCES revenue_raw_snapshots(id),
  CONSTRAINT fk_revenue_daily_current_latest FOREIGN KEY (latest_snapshot_id) REFERENCES revenue_raw_snapshots(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_period_locks (
  original_month CHAR(7) NOT NULL,
  channel_id BIGINT NOT NULL DEFAULT 0,
  site_domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL DEFAULT '',
  account_id VARCHAR(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL DEFAULT '',
  locked_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  locked_by VARCHAR(320) NOT NULL,
  PRIMARY KEY (original_month,channel_id,site_domain,account_id),
  KEY idx_revenue_period_locks_month (original_month,channel_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_adjustments (
  id BIGINT NOT NULL AUTO_INCREMENT,
  original_month CHAR(7) NOT NULL,
  apply_month CHAR(7) NOT NULL,
  channel_id BIGINT NOT NULL DEFAULT 0,
  site_domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  account_id VARCHAR(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  adjustment_type VARCHAR(16) NOT NULL COMMENT '日常清洗/月结回扣/坏账/手动调账',
  raw_diff DECIMAL(20,6) NOT NULL COMMENT 'negative for a deduction',
  upstream_diff DECIMAL(20,6) NOT NULL DEFAULT 0,
  channel_diff DECIMAL(20,6) NOT NULL DEFAULT 0,
  remark VARCHAR(1000) NOT NULL DEFAULT '',
  created_by VARCHAR(320) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_revenue_adjustments_apply (apply_month,channel_id),
  KEY idx_revenue_adjustments_original (original_month,site_domain,account_id),
  CONSTRAINT chk_revenue_adjustment_type CHECK (adjustment_type IN ('日常清洗','月结回扣','坏账','手动调账'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_rollback_alerts (
  id BIGINT NOT NULL AUTO_INCREMENT,
  stat_date DATE NOT NULL,
  site_domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  account_id VARCHAR(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  channel_id BIGINT NOT NULL DEFAULT 0,
  previous_revenue DECIMAL(20,6) NOT NULL,
  current_revenue DECIMAL(20,6) NOT NULL,
  diff_amount DECIMAL(20,6) NOT NULL,
  drop_percent DECIMAL(10,4) NOT NULL,
  threshold_percent DECIMAL(10,4) NOT NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'pending' COMMENT 'pending/sent/suppressed/failed',
  notified_at DATETIME NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uq_revenue_rollback_alert (stat_date,site_domain,account_id,channel_id),
  KEY idx_revenue_rollback_alert_status (status,created_at),
  KEY idx_revenue_rollback_alert_channel (channel_id,stat_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS settlement_rate_rules (
  id BIGINT NOT NULL AUTO_INCREMENT,
  account_id VARCHAR(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL DEFAULT '',
  channel_id BIGINT NOT NULL DEFAULT 0,
  site_domain VARCHAR(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL DEFAULT '',
  effective_from DATE NOT NULL,
  effective_to DATE NULL,
  upstream_share_percent DECIMAL(7,4) NOT NULL DEFAULT 100,
  platform_fee_percent DECIMAL(7,4) NOT NULL DEFAULT 0,
  channel_share_percent DECIMAL(7,4) NOT NULL DEFAULT 100,
  created_by VARCHAR(320) NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_settlement_rate_lookup (account_id,channel_id,site_domain,effective_from,effective_to),
  CONSTRAINT chk_settlement_rate_range CHECK (
    upstream_share_percent BETWEEN 0 AND 100 AND
    platform_fee_percent BETWEEN 0 AND 100 AND
    channel_share_percent BETWEEN 0 AND 100
  )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
