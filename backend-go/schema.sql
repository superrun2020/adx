CREATE TABLE IF NOT EXISTS ad_unit_creation_rules (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, subdomains_json TEXT NOT NULL, inventory_types_json TEXT NOT NULL,
  sizes_json TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS ad_unit_domains (
  id INTEGER PRIMARY KEY AUTOINCREMENT, ad_unit TEXT NOT NULL UNIQUE COLLATE NOCASE,
  domain TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS audit_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT, actor_email TEXT NOT NULL, action TEXT NOT NULL, target_type TEXT NOT NULL,
  target_id TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '', ip TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS channel_domain_share_rules (
  id INTEGER PRIMARY KEY AUTOINCREMENT, upstream_account_id INTEGER NOT NULL, channel_id INTEGER NOT NULL,
  domain TEXT NOT NULL COLLATE NOCASE, share_percent REAL NOT NULL CHECK(share_percent BETWEEN 0 AND 100),
  effective_from TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(upstream_account_id,channel_id,domain,effective_from),
  FOREIGN KEY(upstream_account_id) REFERENCES upstream_accounts(id) ON DELETE CASCADE,
  FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channel_domains (
  id INTEGER PRIMARY KEY AUTOINCREMENT, channel_id INTEGER NOT NULL, domain TEXT NOT NULL UNIQUE COLLATE NOCASE,
  gam_account_id INTEGER, adx_txt TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channel_share_rules (
  id INTEGER PRIMARY KEY AUTOINCREMENT, channel_id INTEGER NOT NULL, scope_type TEXT NOT NULL CHECK(scope_type IN ('account','ad_unit')),
  scope_value TEXT NOT NULL COLLATE NOCASE, share_percent REAL NOT NULL CHECK(share_percent BETWEEN 0 AND 100),
  effective_from TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(channel_id,scope_type,scope_value,effective_from), FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channel_share_versions (
  id INTEGER PRIMARY KEY AUTOINCREMENT, channel_id INTEGER NOT NULL, share_percent REAL NOT NULL CHECK(share_percent BETWEEN 0 AND 100),
  effective_from TEXT NOT NULL, created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(channel_id,effective_from), FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channels (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, email TEXT NOT NULL UNIQUE COLLATE NOCASE,
  share_percent REAL NOT NULL DEFAULT 100 CHECK(share_percent BETWEEN 0 AND 100), status TEXT NOT NULL DEFAULT 'active', api_secret_ciphertext TEXT,
  api_secret_hash TEXT, internal_only INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS gam_channel_assignments (
  soap_account_id INTEGER NOT NULL, channel_id INTEGER NOT NULL, effective_from TEXT NOT NULL,
  created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY(soap_account_id,effective_from),
  FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE,
  FOREIGN KEY(channel_id) REFERENCES channels(id)
);
CREATE TABLE IF NOT EXISTS gam_domain_channel_assignments (
  root_domain TEXT NOT NULL COLLATE NOCASE, channel_id INTEGER NOT NULL, effective_from TEXT NOT NULL,
  created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY(root_domain,effective_from), FOREIGN KEY(channel_id) REFERENCES channels(id)
);
CREATE TABLE IF NOT EXISTS dashboard_daily (report_date TEXT NOT NULL, channel_id INTEGER NOT NULL, domain TEXT NOT NULL, requests INTEGER NOT NULL, matched_requests INTEGER NOT NULL, impressions INTEGER NOT NULL, clicks INTEGER NOT NULL, revenue REAL NOT NULL, upstream_revenue REAL NOT NULL DEFAULT 0, settled_revenue REAL NOT NULL, PRIMARY KEY(report_date,channel_id,domain)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS dashboard_rest_daily (report_date TEXT NOT NULL, channel_id INTEGER NOT NULL, network_code TEXT NOT NULL, domain TEXT NOT NULL, requests INTEGER NOT NULL, matched_requests INTEGER NOT NULL, impressions INTEGER NOT NULL, clicks INTEGER NOT NULL, revenue REAL NOT NULL, upstream_revenue REAL NOT NULL DEFAULT 0, settled_revenue REAL NOT NULL, PRIMARY KEY(report_date,channel_id,network_code,domain)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS gam_ad_unit_creations (
  id INTEGER PRIMARY KEY AUTOINCREMENT, gam_account_id INTEGER NOT NULL, network_code TEXT NOT NULL,
  site_name TEXT NOT NULL, site_url TEXT NOT NULL, domain TEXT NOT NULL, parent_ad_unit TEXT NOT NULL,
  display_name TEXT NOT NULL, ad_unit_code TEXT NOT NULL COLLATE NOCASE, sizes_json TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '', adsense_enabled INTEGER NOT NULL DEFAULT 0,
  target_window TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'planned'
    CHECK(status IN ('planned','created','failed')), provider_id TEXT, publish_error TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, published_at TEXT,
  UNIQUE(network_code,ad_unit_code), FOREIGN KEY(gam_account_id) REFERENCES soap_accounts(id)
);
CREATE TABLE IF NOT EXISTS adx_bill_cash (
 bill_id BIGINT NOT NULL, channel_id BIGINT NOT NULL,
 amount DECIMAL(20,2) NOT NULL, memo VARCHAR(240) NOT NULL,
 updated_by VARCHAR(255) NOT NULL, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(bill_id,channel_id), CHECK(amount>=0)
);
CREATE TABLE IF NOT EXISTS adx_payment_statements (
  network_code VARCHAR(32) NOT NULL,
  bill_month CHAR(7) NOT NULL,
  currency CHAR(3) NOT NULL,
  gross DECIMAL(18,2) NOT NULL,
  early_deduction DECIMAL(18,2) NOT NULL,
  monthly_deduction DECIMAL(18,2) NOT NULL,
  PRIMARY KEY(network_code,bill_month)
);

CREATE TABLE IF NOT EXISTS link_metadata (
  network_code TEXT NOT NULL, domain TEXT NOT NULL COLLATE NOCASE, is_manual INTEGER NOT NULL DEFAULT 0,
  channel_assigned INTEGER NOT NULL DEFAULT 0, channel_start_date TEXT, adx_txt TEXT NOT NULL DEFAULT '',
  monitor_domains_json TEXT NOT NULL DEFAULT '[]', channel_id INTEGER, notes TEXT NOT NULL DEFAULT '',
  updated_by TEXT NOT NULL, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY(network_code,domain), FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE SET NULL
);
CREATE TABLE IF NOT EXISTS import_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT, actor_email TEXT NOT NULL, channel_id INTEGER NOT NULL, source_file TEXT NOT NULL,
  total_rows INTEGER NOT NULL, accepted_rows INTEGER NOT NULL, rejected_rows INTEGER NOT NULL, status TEXT NOT NULL,
  error_summary TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS managed_ad_units (
  id INTEGER PRIMARY KEY AUTOINCREMENT, code TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
  subdomain TEXT NOT NULL, inventory_type TEXT NOT NULL, size TEXT NOT NULL, source_row_json TEXT NOT NULL DEFAULT '{}',
  status TEXT NOT NULL DEFAULT 'planned' CHECK(status IN ('planned','created','failed')), provider_id TEXT,
  created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
, description TEXT NOT NULL DEFAULT '', adsense_enabled INTEGER NOT NULL DEFAULT 0, placement TEXT NOT NULL DEFAULT '', target_window TEXT NOT NULL DEFAULT '', label TEXT NOT NULL DEFAULT '', gam_network_code TEXT, gam_parent_ad_unit TEXT, publish_error TEXT NOT NULL DEFAULT '', published_at TEXT);
CREATE TABLE IF NOT EXISTS report_api_keys (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, key_prefix TEXT NOT NULL UNIQUE,
  key_hash TEXT NOT NULL UNIQUE, scope TEXT NOT NULL DEFAULT 'account_reports_read',
  status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoked')),
  created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  revoked_at TEXT
);
CREATE TABLE IF NOT EXISTS "revenue_facts" (id INTEGER PRIMARY KEY AUTOINCREMENT, channel_id INTEGER NOT NULL, report_date TEXT NOT NULL, hour INTEGER, url TEXT NOT NULL DEFAULT '', domain TEXT NOT NULL DEFAULT '', account TEXT NOT NULL DEFAULT '', ad_unit TEXT NOT NULL DEFAULT '', ad_unit_id TEXT NOT NULL DEFAULT '', country TEXT NOT NULL DEFAULT '', requests INTEGER NOT NULL DEFAULT 0, matched_requests INTEGER NOT NULL DEFAULT 0, impressions INTEGER NOT NULL DEFAULT 0, clicks INTEGER NOT NULL DEFAULT 0, revenue REAL NOT NULL DEFAULT 0, source_file TEXT NOT NULL, imported_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, raw_json TEXT NOT NULL DEFAULT '{}', UNIQUE(channel_id,report_date,hour,url,account,ad_unit,ad_unit_id,country), FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY, user_id INTEGER NOT NULL, expires_at TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS soap_accounts (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, network_code TEXT NOT NULL UNIQUE,
  credential_ciphertext TEXT NOT NULL, api_version TEXT NOT NULL DEFAULT 'v202602',
  account_email TEXT NOT NULL DEFAULT '', advertiser TEXT NOT NULL DEFAULT '', bd TEXT NOT NULL DEFAULT '',
  advertiser_share_percent REAL NOT NULL DEFAULT 0, operation_status TEXT NOT NULL DEFAULT 'unknown',
  enabled INTEGER NOT NULL DEFAULT 1, notes TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'untested', last_test_at TEXT, last_test_status TEXT,
  last_test_summary TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
, rest_report_name TEXT NOT NULL DEFAULT '', rest_channel_id INTEGER, rest_upstream_account_id INTEGER, rest_money_divisor INTEGER, rest_sync_enabled INTEGER NOT NULL DEFAULT 0, rest_last_preview_at TEXT, rest_last_preview_rows INTEGER NOT NULL DEFAULT 0, rest_network_timezone TEXT NOT NULL DEFAULT '', channel_locked_to_account INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS soap_sync_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT, soap_account_id INTEGER NOT NULL, channel_id INTEGER,
  window_start TEXT NOT NULL, window_end TEXT NOT NULL, status TEXT NOT NULL,
  rows_read INTEGER NOT NULL DEFAULT 0, rows_written INTEGER NOT NULL DEFAULT 0,
  error TEXT NOT NULL DEFAULT '', started_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, finished_at TEXT, stage TEXT NOT NULL DEFAULT '', timings_json TEXT NOT NULL DEFAULT '{}',
  FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS upstream_accounts (
  id INTEGER PRIMARY KEY AUTOINCREMENT, account_key TEXT NOT NULL UNIQUE COLLATE NOCASE,
  name TEXT NOT NULL, soap_account_id INTEGER, share_percent REAL NOT NULL DEFAULT 100 CHECK(share_percent BETWEEN 0 AND 100),
  status TEXT NOT NULL DEFAULT 'active', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
, advertiser TEXT NOT NULL DEFAULT '', bd TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS upstream_share_versions (id INTEGER PRIMARY KEY AUTOINCREMENT, upstream_account_id INTEGER NOT NULL, share_percent REAL NOT NULL CHECK(share_percent BETWEEN 0 AND 100), effective_from TEXT NOT NULL, created_by TEXT NOT NULL, UNIQUE(upstream_account_id,effective_from), FOREIGN KEY(upstream_account_id) REFERENCES upstream_accounts(id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
  password_hash TEXT NOT NULL, company_name TEXT NOT NULL DEFAULT '', role TEXT NOT NULL CHECK(role IN ('admin','channel')), channel_id INTEGER,
  status TEXT NOT NULL DEFAULT 'active', is_super_admin INTEGER NOT NULL DEFAULT 0, sidebar_permissions TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channel_registrations (
  id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL UNIQUE,
  company_name TEXT NOT NULL, contact_name TEXT NOT NULL, registration_number TEXT NOT NULL,
  country TEXT NOT NULL, registered_address TEXT NOT NULL, organization_email TEXT NOT NULL,
  phone TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'signed' CHECK(status IN ('signed','approved','rejected')),
  channel_id INTEGER, reviewer_id INTEGER, reviewer_signature TEXT NOT NULL DEFAULT '',
  reviewed_at TEXT, review_note TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE,
  FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE SET NULL,
  FOREIGN KEY(reviewer_id) REFERENCES users(id) ON DELETE SET NULL
);
CREATE TABLE IF NOT EXISTS channel_registration_contracts (
  id INTEGER PRIMARY KEY AUTOINCREMENT, registration_id INTEGER NOT NULL,
  version TEXT NOT NULL, contract_text TEXT NOT NULL, contract_hash TEXT NOT NULL,
  signer_name TEXT NOT NULL, signer_title TEXT NOT NULL, signer_email TEXT NOT NULL,
  signature_data TEXT NOT NULL, signature_hash TEXT NOT NULL, signed_at TEXT NOT NULL,
  signer_ip TEXT NOT NULL DEFAULT '', user_agent TEXT NOT NULL DEFAULT '',
  counter_signer TEXT NOT NULL DEFAULT '', countersigned_at TEXT,
  signed_pdf BLOB, signed_pdf_sha256 TEXT NOT NULL DEFAULT '', signed_pdf_created_at TEXT,
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(registration_id,version),
  FOREIGN KEY(registration_id) REFERENCES channel_registrations(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channel_contract_email_codes (
  user_id INTEGER PRIMARY KEY, email TEXT NOT NULL, contract_hash TEXT NOT NULL,
  code_hash TEXT NOT NULL, expires_at TEXT NOT NULL, sent_at TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0, consumed_at TEXT,
  FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS channel_contract_mail_deliveries (
  registration_id INTEGER NOT NULL, purpose TEXT NOT NULL CHECK(purpose IN ('channel','party_a')),
  recipient TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','sending','failed','sent')),
  attempts INTEGER NOT NULL DEFAULT 0, last_attempt_at TEXT, sent_at TEXT, last_error TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(registration_id,purpose),
  FOREIGN KEY(registration_id) REFERENCES channel_registrations(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_channel_contract_mail_pending ON channel_contract_mail_deliveries(status,last_attempt_at);
CREATE TABLE IF NOT EXISTS channel_registration_domains (
  id INTEGER PRIMARY KEY AUTOINCREMENT, registration_id INTEGER NOT NULL,
  domain TEXT NOT NULL COLLATE NOCASE, adx_txt TEXT NOT NULL DEFAULT '',
  channel_id INTEGER, gam_account_id INTEGER, status TEXT NOT NULL DEFAULT 'pending',
  approved_at TEXT, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(registration_id,domain),
  FOREIGN KEY(registration_id) REFERENCES channel_registrations(id) ON DELETE CASCADE,
  FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_channel_registration_status ON channel_registrations(status,created_at);
CREATE INDEX IF NOT EXISTS idx_channel_registration_domains_owner ON channel_registration_domains(channel_id,domain);
CREATE TABLE IF NOT EXISTS regression_settings (
  id INTEGER PRIMARY KEY CHECK(id=1), feishu_enabled INTEGER NOT NULL DEFAULT 0,
  coverage_feishu_enabled INTEGER NOT NULL DEFAULT 1,
  min_revenue REAL NOT NULL DEFAULT 50, min_drop_percent REAL NOT NULL DEFAULT 2,
  coverage_drop_points REAL NOT NULL DEFAULT 30, coverage_min_requests INTEGER NOT NULL DEFAULT 100,
  webhook_ciphertext TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS bot_report_settings (
  id INTEGER PRIMARY KEY CHECK(id=1), enabled INTEGER NOT NULL DEFAULT 0,
  webhook_ciphertext TEXT NOT NULL DEFAULT '', suppressed_networks TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS bot_report_deliveries (
  report_date TEXT PRIMARY KEY, status TEXT NOT NULL DEFAULT 'pending',
  attempts INTEGER NOT NULL DEFAULT 0, last_attempt_at TEXT,
  sent_at TEXT, error TEXT NOT NULL DEFAULT ''
);
INSERT OR IGNORE INTO bot_report_settings(id) VALUES(1);
CREATE TABLE IF NOT EXISTS regression_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT, soap_account_id INTEGER NOT NULL,
  cadence TEXT NOT NULL, period_start TEXT NOT NULL, period_end TEXT NOT NULL,
  baseline_start TEXT NOT NULL DEFAULT '', baseline_end TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '',
  started_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP, finished_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS regression_snapshots (
  run_id INTEGER NOT NULL, domain TEXT NOT NULL, revenue REAL NOT NULL,
  requests INTEGER NOT NULL, impressions INTEGER NOT NULL, clicks INTEGER NOT NULL,
  PRIMARY KEY(run_id,domain), FOREIGN KEY(run_id) REFERENCES regression_runs(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS regression_daily_snapshots (
  run_id INTEGER NOT NULL, soap_account_id INTEGER NOT NULL, report_date TEXT NOT NULL,
  domain TEXT NOT NULL, revenue REAL NOT NULL, requests INTEGER NOT NULL,
  impressions INTEGER NOT NULL, clicks INTEGER NOT NULL,
  PRIMARY KEY(run_id,report_date,domain),
  FOREIGN KEY(run_id) REFERENCES regression_runs(id) ON DELETE CASCADE,
  FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS regression_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT, run_id INTEGER NOT NULL, soap_account_id INTEGER NOT NULL,
  cadence TEXT NOT NULL, period_start TEXT NOT NULL, period_end TEXT NOT NULL,
  domain TEXT NOT NULL, old_revenue REAL NOT NULL, new_revenue REAL NOT NULL,
  old_requests INTEGER NOT NULL, new_requests INTEGER NOT NULL,
  old_impressions INTEGER NOT NULL, new_impressions INTEGER NOT NULL,
  old_clicks INTEGER NOT NULL, new_clicks INTEGER NOT NULL,
  alert_status TEXT NOT NULL DEFAULT 'not_triggered', alert_error TEXT NOT NULL DEFAULT '',
  drop_start_date TEXT, send_attempts INTEGER NOT NULL DEFAULT 0, last_attempt_at TEXT,
  alert_old_revenue REAL, alert_new_revenue REAL,
  notified_at TEXT, created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY(run_id) REFERENCES regression_runs(id) ON DELETE CASCADE,
  FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
INSERT OR IGNORE INTO regression_settings(id) VALUES(1);
CREATE TABLE IF NOT EXISTS coverage_alerts (
  id INTEGER PRIMARY KEY AUTOINCREMENT, soap_account_id INTEGER NOT NULL, report_date TEXT NOT NULL,
  report_hour INTEGER NOT NULL, domain TEXT NOT NULL, channel_id INTEGER NOT NULL,
  baseline_requests INTEGER NOT NULL, baseline_matched INTEGER NOT NULL,
  current_requests INTEGER NOT NULL, current_matched INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending', attempts INTEGER NOT NULL DEFAULT 0,
  last_attempt_at TEXT, sent_at TEXT, error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(soap_account_id,report_date,domain),
  FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS coverage_period_runs (
 soap_account_id INTEGER NOT NULL, cadence TEXT NOT NULL, period_end TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'waiting', last_attempt_at TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(soap_account_id,cadence,period_end)
);
CREATE TABLE IF NOT EXISTS coverage_period_alerts (
 id INTEGER PRIMARY KEY AUTOINCREMENT, soap_account_id INTEGER NOT NULL,
 cadence TEXT NOT NULL, period_start TEXT NOT NULL, report_date TEXT NOT NULL,
 baseline_start TEXT NOT NULL, baseline_end TEXT NOT NULL, domain TEXT NOT NULL, channel_id INTEGER NOT NULL,
 baseline_requests INTEGER NOT NULL, baseline_matched INTEGER NOT NULL,
 current_requests INTEGER NOT NULL, current_matched INTEGER NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending', attempts INTEGER NOT NULL DEFAULT 0,
 last_attempt_at TEXT, sent_at TEXT, error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 UNIQUE(soap_account_id,cadence,report_date,domain),
 FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_coverage_period_channel ON coverage_period_alerts(soap_account_id,domain,id);
CREATE TABLE IF NOT EXISTS coverage_unit_alerts (
 id INTEGER PRIMARY KEY AUTOINCREMENT, soap_account_id INTEGER NOT NULL,
 cadence TEXT NOT NULL, period_start TEXT NOT NULL, period_end TEXT NOT NULL, report_date TEXT NOT NULL,
 baseline_start TEXT NOT NULL, baseline_end TEXT NOT NULL, domain TEXT NOT NULL,
 ad_unit_id TEXT NOT NULL DEFAULT '', ad_unit TEXT NOT NULL DEFAULT '', channel_id INTEGER NOT NULL,
 baseline_requests INTEGER NOT NULL, baseline_matched INTEGER NOT NULL,
 current_requests INTEGER NOT NULL, current_matched INTEGER NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending', attempts INTEGER NOT NULL DEFAULT 0,
 last_attempt_at TEXT, sent_at TEXT, error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
 UNIQUE(soap_account_id,cadence,period_end,domain,ad_unit_id),
 FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_coverage_unit_channel ON coverage_unit_alerts(soap_account_id,domain,ad_unit_id,id);

CREATE TABLE IF NOT EXISTS gam_diagnostic_reports (
  account_id INTEGER NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('device','browser','demand')),
  network_code TEXT NOT NULL, report_name TEXT NOT NULL DEFAULT '', last_synced_at TEXT,
  last_attempt_at TEXT, last_error TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(account_id,kind), FOREIGN KEY(account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS gam_diagnostic_facts (
  account_id INTEGER NOT NULL, network_code TEXT NOT NULL, report_date TEXT NOT NULL,
  kind TEXT NOT NULL CHECK(kind IN ('device','browser','demand')), category TEXT NOT NULL,
  impressions INTEGER NOT NULL DEFAULT 0, revenue REAL NOT NULL DEFAULT 0,
  measurable_impressions INTEGER NOT NULL DEFAULT 0, viewable_impressions INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(account_id,network_code,report_date,kind,category),
  FOREIGN KEY(account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_gam_diagnostic_lookup ON gam_diagnostic_facts(report_date,kind,account_id);
CREATE INDEX IF NOT EXISTS idx_regression_runs_due ON regression_runs(soap_account_id,cadence,finished_at);
CREATE INDEX IF NOT EXISTS idx_regression_runs_retention ON regression_runs(cadence,finished_at);
CREATE INDEX IF NOT EXISTS idx_regression_events_filter ON regression_events(created_at,soap_account_id,cadence,domain);
CREATE INDEX IF NOT EXISTS idx_regression_channel_domain ON regression_events(soap_account_id,domain,id);
CREATE INDEX IF NOT EXISTS idx_coverage_channel_domain ON coverage_alerts(soap_account_id,domain,id);
CREATE INDEX IF NOT EXISTS idx_regression_daily_lookup ON regression_daily_snapshots(soap_account_id,report_date,domain,run_id DESC);
CREATE INDEX IF NOT EXISTS idx_revenue_account_unit ON revenue_facts(account, ad_unit, report_date);
CREATE INDEX IF NOT EXISTS idx_revenue_ad_unit_id ON revenue_facts(ad_unit_id, report_date);
CREATE INDEX IF NOT EXISTS idx_revenue_dashboard ON revenue_facts(report_date, channel_id, account, ad_unit, domain, revenue, requests, matched_requests, impressions, clicks);
CREATE INDEX IF NOT EXISTS idx_revenue_domain ON revenue_facts(domain, report_date);
CREATE INDEX IF NOT EXISTS idx_revenue_source_domain ON revenue_facts(source_file, domain);
CREATE INDEX IF NOT EXISTS idx_revenue_scope_date ON revenue_facts(channel_id, report_date);
CREATE INDEX IF NOT EXISTS idx_gam_channel_assignments_date ON gam_channel_assignments(soap_account_id,effective_from DESC);
CREATE INDEX IF NOT EXISTS idx_gam_domain_channel_assignments_date ON gam_domain_channel_assignments(effective_from DESC);

CREATE TABLE IF NOT EXISTS contract_signature_templates (
  id INTEGER PRIMARY KEY CHECK(id=1),
  signer_name TEXT NOT NULL,
  signer_title TEXT NOT NULL,
  signature_data TEXT NOT NULL,
  signature_hash TEXT NOT NULL,
  updated_by TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
UPDATE contract_signature_templates SET signer_title='Director', updated_at=CURRENT_TIMESTAMP
WHERE id=1 AND signer_name='Haijun Lyu' AND signer_title='VP';

CREATE TABLE IF NOT EXISTS adx_monthly_bills (
    id INTEGER PRIMARY KEY,
    bill_month TEXT NOT NULL,
    gam_account_id INTEGER NOT NULL,
    network_code TEXT NOT NULL,
    gam_account_name TEXT NOT NULL,
    settlement_account TEXT NOT NULL,
    currency TEXT NOT NULL,
    settlement_date TEXT NOT NULL,
    fx_rate TEXT NOT NULL,
    fx_date TEXT NOT NULL DEFAULT '',
    gross TEXT NOT NULL,
    upstream TEXT NOT NULL,
    upstream_percent TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    updated_by TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (bill_month, network_code)
);

CREATE TABLE IF NOT EXISTS adx_bill_source_snapshots (
    bill_id INTEGER PRIMARY KEY REFERENCES adx_monthly_bills(id) ON DELETE CASCADE,
    account_key TEXT NOT NULL, owner_stamp TEXT NOT NULL, facts BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS adx_monthly_bill_links (
    bill_id INTEGER NOT NULL,
    domain TEXT COLLATE NOCASE NOT NULL,
    channel_id INTEGER NOT NULL,
    channel_name TEXT NOT NULL,
    share_percent TEXT NOT NULL,
    gross TEXT NOT NULL,
    upstream TEXT NOT NULL,
    payout TEXT NOT NULL,
    payout_usd TEXT NOT NULL,
    PRIMARY KEY (bill_id, domain, channel_id),
    CONSTRAINT adx_billing_bill_fk FOREIGN KEY (bill_id) REFERENCES adx_monthly_bills (id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS adx_billing_channel ON adx_monthly_bill_links(channel_id,bill_id);

CREATE TABLE IF NOT EXISTS adx_channel_monthly_bills (
    channel_id INTEGER NOT NULL,
    bill_month TEXT NOT NULL,
    status TEXT NOT NULL,
    payout_currency TEXT NOT NULL,
    payout_amount TEXT NOT NULL,
    payout_usd TEXT,
    dispatched_by TEXT NOT NULL DEFAULT '',
    dispatched_at TEXT,
    invoice_file_name TEXT NOT NULL DEFAULT '',
    invoice_content_type TEXT NOT NULL DEFAULT '',
    invoice_sha256 TEXT NOT NULL DEFAULT '',
    invoice_data BLOB,
    invoice_uploaded_at TEXT,
    paid_by TEXT NOT NULL DEFAULT '',
    paid_at TEXT,
    proof_file_name TEXT NOT NULL DEFAULT '',
    proof_content_type TEXT NOT NULL DEFAULT '',
    proof_sha256 TEXT NOT NULL DEFAULT '',
    proof_data BLOB,
    proof_uploaded_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY(channel_id,bill_month),
    FOREIGN KEY(channel_id) REFERENCES channels(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS adx_monthly_bill_reports (
    network_code TEXT PRIMARY KEY,
    report_name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS adx_gam_report_domains (
    network_code TEXT NOT NULL, domain TEXT NOT NULL, PRIMARY KEY(network_code,domain)
);


CREATE TABLE IF NOT EXISTS revenue_pull_batches (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 origin VARCHAR(16) NOT NULL,
 run_id BIGINT NOT NULL,
 pull_date DATE NOT NULL,
 source_file VARCHAR(512) NOT NULL,
 pulled_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
 UNIQUE(origin,run_id)
);

CREATE TABLE IF NOT EXISTS revenue_raw_snapshots (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 pull_batch_id BIGINT NOT NULL,
 pull_date DATE NOT NULL,
 stat_date CHAR(10) NOT NULL,
 site_domain VARCHAR(253) NOT NULL,
 account_id VARCHAR(512) NOT NULL,
 channel_id BIGINT NOT NULL,
 source_kind CHAR(1) NOT NULL,
 raw_revenue DECIMAL(24,9) NOT NULL,
 upstream_payable DECIMAL(24,9) NOT NULL,
 channel_settlement DECIMAL(24,9) NOT NULL,
 requests BIGINT NOT NULL,
 matched_requests BIGINT NOT NULL,
 impressions BIGINT NOT NULL,
 clicks BIGINT NOT NULL,
 UNIQUE(pull_batch_id,stat_date,site_domain,account_id,channel_id,source_kind),
 FOREIGN KEY(pull_batch_id) REFERENCES revenue_pull_batches(id)
);

CREATE INDEX IF NOT EXISTS idx_snap_reconcile_day ON revenue_raw_snapshots(stat_date,site_domain,channel_id,source_kind,pull_date,account_id,pull_batch_id);
CREATE TABLE IF NOT EXISTS revenue_period_locks (
 original_month CHAR(7) PRIMARY KEY,
 locked_by VARCHAR(320) NOT NULL,
 locked_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS revenue_daily_keys (
 stat_date CHAR(10) NOT NULL,
 site_domain VARCHAR(253) NOT NULL,
 account_id VARCHAR(512) NOT NULL,
 channel_id BIGINT NOT NULL,
 source_kind CHAR(1) NOT NULL,
 first_id BIGINT NOT NULL,
 latest_id BIGINT NOT NULL,
 observed_id BIGINT NOT NULL,
 UNIQUE(stat_date,site_domain,account_id,channel_id,source_kind),
 FOREIGN KEY(first_id) REFERENCES revenue_raw_snapshots(id),
 FOREIGN KEY(latest_id) REFERENCES revenue_raw_snapshots(id),
 FOREIGN KEY(observed_id) REFERENCES revenue_raw_snapshots(id)
);

CREATE TABLE IF NOT EXISTS revenue_adjustments (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 original_month CHAR(7) NOT NULL,
 apply_month CHAR(7) NOT NULL,
 channel_id BIGINT NOT NULL,
 site_domain VARCHAR(253) NOT NULL,
 account_id VARCHAR(512) NOT NULL,
 adjustment_type VARCHAR(16) NOT NULL,
 reference_no VARCHAR(160) NOT NULL UNIQUE,
 raw_diff DECIMAL(24,9) NOT NULL,
 upstream_diff DECIMAL(24,9) NOT NULL,
 channel_diff DECIMAL(24,9) NOT NULL,
 remark VARCHAR(1000) NOT NULL,
 created_by VARCHAR(320) NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 CHECK (adjustment_type IN ('日常清洗','月结回扣','坏账','手动调账')),
 CHECK (original_month<apply_month AND raw_diff<>0),
 FOREIGN KEY(original_month) REFERENCES revenue_period_locks(original_month)
);

CREATE TABLE IF NOT EXISTS revenue_alert_settings (
 id INT PRIMARY KEY,
 threshold_percent DECIMAL(7,4) NOT NULL DEFAULT 5,
 CHECK (id=1 AND threshold_percent BETWEEN 0 AND 100)
);
INSERT OR IGNORE INTO revenue_alert_settings(id) VALUES(1);

CREATE TABLE IF NOT EXISTS revenue_rollback_alerts (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 pull_batch_id BIGINT NOT NULL,
 stat_date CHAR(10) NOT NULL,
 channel_id BIGINT NOT NULL,
 previous_revenue DECIMAL(24,9) NOT NULL,
 current_revenue DECIMAL(24,9) NOT NULL,
 threshold_percent DECIMAL(7,4) NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 UNIQUE(pull_batch_id,stat_date,channel_id),
 FOREIGN KEY(pull_batch_id) REFERENCES revenue_pull_batches(id)
);

CREATE TABLE IF NOT EXISTS revenue_roll_days (
 account_id BIGINT NOT NULL,
 stat_date CHAR(10) NOT NULL,
 pull_date CHAR(10) NOT NULL,
 PRIMARY KEY(account_id,stat_date)
);

CREATE TABLE IF NOT EXISTS revenue_bill_basis (
 bill_id BIGINT PRIMARY KEY,
 batch_cutoff BIGINT NOT NULL
);

CREATE VIEW IF NOT EXISTS revenue_daily_current AS
SELECT k.stat_date,k.site_domain,k.account_id,k.channel_id,k.source_kind,k.first_id,k.latest_id,k.observed_id,
 f.raw_revenue first_raw_revenue,f.channel_settlement first_channel_settlement,
 s.raw_revenue,s.raw_revenue-f.raw_revenue diff_amount,s.upstream_payable,
 s.upstream_payable-s.channel_settlement platform_fee,s.channel_settlement,
 s.requests,s.matched_requests,s.impressions,s.clicks,1000*s.raw_revenue/NULLIF(s.impressions,0) ecpm,
 s.pull_date,s.pull_batch_id,o.raw_revenue observed_revenue,
 CASE WHEN p.original_month IS NOT NULL THEN '已关账' WHEN s.raw_revenue<f.raw_revenue THEN '已核减' ELSE '预估中' END data_status
 FROM revenue_daily_keys k JOIN revenue_raw_snapshots f ON f.id=k.first_id
 JOIN revenue_raw_snapshots s ON s.id=k.latest_id JOIN revenue_raw_snapshots o ON o.id=k.observed_id
 LEFT JOIN revenue_period_locks p ON p.original_month=SUBSTR(k.stat_date,1,7);
