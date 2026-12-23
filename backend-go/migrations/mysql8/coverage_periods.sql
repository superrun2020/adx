CREATE TABLE IF NOT EXISTS coverage_period_runs (
 soap_account_id BIGINT NOT NULL, cadence VARCHAR(20) NOT NULL, period_end CHAR(10) NOT NULL,
 status VARCHAR(20) NOT NULL DEFAULT 'waiting', last_attempt_at VARCHAR(40) NOT NULL, detail TEXT NOT NULL,
 PRIMARY KEY(soap_account_id,cadence,period_end)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE TABLE IF NOT EXISTS coverage_period_alerts (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, soap_account_id BIGINT NOT NULL,
 cadence VARCHAR(20) NOT NULL, period_start CHAR(10) NOT NULL, report_date CHAR(10) NOT NULL,
 baseline_start CHAR(10) NOT NULL, baseline_end CHAR(10) NOT NULL, domain VARCHAR(253) NOT NULL, channel_id BIGINT NOT NULL,
 baseline_requests BIGINT NOT NULL, baseline_matched BIGINT NOT NULL,
 current_requests BIGINT NOT NULL, current_matched BIGINT NOT NULL,
 status VARCHAR(30) NOT NULL DEFAULT 'pending', attempts BIGINT NOT NULL DEFAULT 0,
 last_attempt_at VARCHAR(40), sent_at VARCHAR(40), error TEXT NOT NULL, created_at VARCHAR(40) NOT NULL,
 UNIQUE KEY coverage_period_domain(soap_account_id,cadence,report_date,domain),
 KEY idx_coverage_period_channel(soap_account_id,domain,id),
 CONSTRAINT coverage_period_account FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
UPDATE coverage_alerts SET status='hourly_disabled',error='Replaced by completed daily and multi-day comparisons' WHERE status IN ('pending','failed');
