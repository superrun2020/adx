CREATE TABLE IF NOT EXISTS coverage_unit_alerts (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, soap_account_id BIGINT NOT NULL,
 cadence VARCHAR(20) NOT NULL, period_start CHAR(16) NOT NULL, period_end CHAR(16) NOT NULL, report_date CHAR(10) NOT NULL,
 baseline_start CHAR(16) NOT NULL, baseline_end CHAR(16) NOT NULL, domain VARCHAR(253) NOT NULL,
 ad_unit_id VARCHAR(128) NOT NULL DEFAULT '', ad_unit VARCHAR(255) NOT NULL DEFAULT '', channel_id BIGINT NOT NULL,
 baseline_requests BIGINT NOT NULL, baseline_matched BIGINT NOT NULL,
 current_requests BIGINT NOT NULL, current_matched BIGINT NOT NULL,
 status VARCHAR(30) NOT NULL DEFAULT 'pending', attempts BIGINT NOT NULL DEFAULT 0,
 last_attempt_at VARCHAR(40), sent_at VARCHAR(40), error TEXT NOT NULL, created_at VARCHAR(40) NOT NULL,
 UNIQUE KEY coverage_unit_period_domain(soap_account_id,cadence,period_end,domain,ad_unit_id),
 KEY idx_coverage_unit_channel(soap_account_id,domain,ad_unit_id,id),
 CONSTRAINT coverage_unit_account FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
