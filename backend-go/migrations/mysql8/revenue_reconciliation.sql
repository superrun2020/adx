-- AdX MySQL 8.0.16+ / UTC, amounts in USD. Apply once to adx_platform.
-- Existing versioned upstream and channel share tables are the fee configuration.
CREATE TABLE IF NOT EXISTS revenue_pull_batches (
 id BIGINT AUTO_INCREMENT PRIMARY KEY COMMENT '对账批次',
 origin VARCHAR(16) NOT NULL COMMENT 'gam / import / baseline / history',
 run_id BIGINT NOT NULL COMMENT '同步或导入任务 ID，独立命名空间',
 pull_date DATE NOT NULL COMMENT '拉取日，GAM 按账号时区',
 source_file VARCHAR(512) NOT NULL COMMENT '报表来源或文件名',
 pulled_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) COMMENT '写入时间 UTC',
 UNIQUE(origin,run_id),
 KEY idx_pull_date(pull_date,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_raw_snapshots (
 id BIGINT AUTO_INCREMENT PRIMARY KEY COMMENT '只追加的快照 ID',
 pull_batch_id BIGINT NOT NULL COMMENT '拉取批次',
 pull_date DATE NOT NULL COMMENT '拉取日期',
 stat_date CHAR(10) NOT NULL COMMENT '数据日 YYYY-MM-DD',
 site_domain VARCHAR(253) NOT NULL COMMENT '标准化域名',
 account_id VARCHAR(512) NOT NULL COMMENT '上游账号键',
 account_digest BINARY(32) GENERATED ALWAYS AS (UNHEX(SHA2(account_id,256))) STORED COMMENT '账号索引键',
 channel_id BIGINT NOT NULL COMMENT '拉取时渠道，0 待分配',
 source_kind CHAR(1) NOT NULL COMMENT 'G 为 GAM，I 为导入',
 raw_revenue DECIMAL(24,9) NOT NULL COMMENT '原始流水 USD',
 upstream_payable DECIMAL(24,9) NULL COMMENT '数据日有效上游应结',
 channel_settlement DECIMAL(24,9) NULL COMMENT '按数据日有效渠道比例分成',
 requests BIGINT NOT NULL COMMENT '请求数',
 matched_requests BIGINT NULL COMMENT '匹配数',
 impressions BIGINT NOT NULL COMMENT '展示数',
 clicks BIGINT NOT NULL COMMENT '点击数',
 UNIQUE(pull_batch_id,stat_date,site_domain,account_digest,channel_id,source_kind),
 KEY idx_snap_link(account_id(100),site_domain(100),stat_date,id),
 KEY idx_snap_channel(channel_id,stat_date),
 KEY idx_snap_reconcile_day (stat_date,site_domain(80),channel_id,source_kind,pull_date,account_id(64),pull_batch_id),
 FOREIGN KEY(pull_batch_id) REFERENCES revenue_pull_batches(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_period_locks (
 original_month CHAR(7) PRIMARY KEY COMMENT '关账月份 YYYY-MM',
 locked_by VARCHAR(320) NOT NULL COMMENT '关账人',
 locked_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '关账时间 UTC'
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_daily_keys (
 stat_date CHAR(10) NOT NULL COMMENT '数据日',
 site_domain VARCHAR(253) NOT NULL COMMENT '域名',
 account_id VARCHAR(512) NOT NULL COMMENT '上游账号键',
 account_digest BINARY(32) GENERATED ALWAYS AS (UNHEX(SHA2(account_id,256))) STORED COMMENT '账号索引键',
 channel_id BIGINT NOT NULL COMMENT '渠道 ID',
 source_kind CHAR(1) NOT NULL COMMENT 'G 或 I',
 first_id BIGINT NOT NULL COMMENT '首次拉取',
 latest_id BIGINT NOT NULL COMMENT '有效快照，关账后冻结',
 observed_id BIGINT NOT NULL COMMENT '最后一次观测，含关账后',
 UNIQUE(stat_date,site_domain,account_digest,channel_id,source_kind),
 KEY idx_daily_channel(channel_id,stat_date),
 KEY idx_daily_account(account_id(100),stat_date),
 FOREIGN KEY(first_id) REFERENCES revenue_raw_snapshots(id),
 FOREIGN KEY(latest_id) REFERENCES revenue_raw_snapshots(id),
 FOREIGN KEY(observed_id) REFERENCES revenue_raw_snapshots(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_adjustments (
 id BIGINT AUTO_INCREMENT PRIMARY KEY COMMENT '调整单号',
 original_month CHAR(7) NOT NULL COMMENT '已关账原月',
 apply_month CHAR(7) NOT NULL COMMENT '入账月',
 channel_id BIGINT NOT NULL COMMENT '原账渠道',
 site_domain VARCHAR(253) NOT NULL COMMENT '原账域名',
 account_id VARCHAR(512) NOT NULL COMMENT '原账账号键',
 adjustment_type VARCHAR(16) NOT NULL COMMENT '日常清洗/月结回扣/坏账/手动调账',
 reference_no VARCHAR(160) NOT NULL UNIQUE COMMENT '上游凭证或调账流水号，防重',
 raw_diff DECIMAL(24,9) NOT NULL COMMENT '流水变动 USD，扣减为负',
 upstream_diff DECIMAL(24,9) NOT NULL COMMENT '上游变动 USD',
 channel_diff DECIMAL(24,9) NOT NULL COMMENT '渠道变动 USD',
 remark VARCHAR(1000) NOT NULL COMMENT '核对依据',
 created_by VARCHAR(320) NOT NULL COMMENT '操作人',
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间 UTC',
 CHECK (adjustment_type IN ('日常清洗','月结回扣','坏账','手动调账')),
 CHECK (original_month<apply_month AND raw_diff<>0),
 KEY idx_apply(apply_month,channel_id),
 KEY idx_original(original_month,account_id(100),site_domain(100),channel_id),
 FOREIGN KEY(original_month) REFERENCES revenue_period_locks(original_month)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_alert_settings (
 id INT PRIMARY KEY COMMENT '全局配置',
 threshold_percent DECIMAL(7,4) NOT NULL DEFAULT 5 COMMENT '超过此百分比触发',
 CHECK (id=1 AND threshold_percent BETWEEN 0 AND 100)
) ENGINE=InnoDB;
INSERT INTO revenue_alert_settings(id) VALUES(1) ON DUPLICATE KEY UPDATE id=1;

CREATE TABLE IF NOT EXISTS revenue_rollback_alerts (
 id BIGINT AUTO_INCREMENT PRIMARY KEY COMMENT '告警编号',
 pull_batch_id BIGINT NOT NULL COMMENT '触发批次',
 stat_date CHAR(10) NOT NULL COMMENT '数据日',
 channel_id BIGINT NOT NULL COMMENT '汇总渠道',
 previous_revenue DECIMAL(24,9) NOT NULL COMMENT '拉取前全渠道日流水',
 current_revenue DECIMAL(24,9) NOT NULL COMMENT '拉取后全渠道日流水',
 threshold_percent DECIMAL(7,4) NOT NULL COMMENT '触发时阈值',
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '告警时间 UTC',
 UNIQUE(pull_batch_id,stat_date,channel_id),
 KEY idx_alert_channel(stat_date,channel_id,id),
 FOREIGN KEY(pull_batch_id) REFERENCES revenue_pull_batches(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS revenue_roll_days (
 account_id BIGINT NOT NULL COMMENT 'GAM 账号 ID',
 stat_date CHAR(10) NOT NULL COMMENT '重拉数据日',
 pull_date CHAR(10) NOT NULL COMMENT '最近成功重拉日期',
 PRIMARY KEY(account_id,stat_date)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS revenue_bill_basis (
 bill_id BIGINT PRIMARY KEY COMMENT '原始整月 GAM 报表对应账单',
 batch_cutoff BIGINT NOT NULL COMMENT '只采用其后成功重拉的数据日'
) ENGINE=InnoDB;

CREATE OR REPLACE VIEW revenue_daily_current AS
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

-- Derive end-exclusive validity intervals from the existing configuration screens.
CREATE OR REPLACE VIEW settlement_rate_rules AS
SELECT 'upstream' rule_type,upstream_account_id,0 channel_id,'' scope_value,effective_from,
 LEAD(effective_from) OVER(PARTITION BY upstream_account_id ORDER BY effective_from) effective_to,
 share_percent upstream_share_percent,NULL platform_fee_percent FROM upstream_share_versions
UNION ALL
SELECT 'channel',0,channel_id,'',effective_from,
 LEAD(effective_from) OVER(PARTITION BY channel_id ORDER BY effective_from),NULL,100-share_percent FROM channel_share_versions
UNION ALL
SELECT 'domain',upstream_account_id,channel_id,domain,effective_from,
 LEAD(effective_from) OVER(PARTITION BY upstream_account_id,channel_id,domain ORDER BY effective_from),NULL,100-share_percent FROM channel_domain_share_rules
UNION ALL
SELECT scope_type,0,channel_id,scope_value,effective_from,
 LEAD(effective_from) OVER(PARTITION BY channel_id,scope_type,scope_value ORDER BY effective_from),NULL,100-share_percent FROM channel_share_rules;

-- Existing issues freeze their accounting month.
INSERT INTO revenue_period_locks(original_month,locked_by)
 SELECT DISTINCT bill_month,'previous-dispatch' FROM adx_channel_monthly_bills
 ON DUPLICATE KEY UPDATE original_month=revenue_period_locks.original_month;

-- Only append to accounting journals, even when an old sync task is pruned.
CREATE TRIGGER revenue_raw_no_update BEFORE UPDATE ON revenue_raw_snapshots FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='immutable revenue snapshot';
CREATE TRIGGER revenue_raw_no_delete BEFORE DELETE ON revenue_raw_snapshots FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='immutable revenue snapshot';
CREATE TRIGGER revenue_adj_no_update BEFORE UPDATE ON revenue_adjustments FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='immutable adjustment';
CREATE TRIGGER revenue_adj_no_delete BEFORE DELETE ON revenue_adjustments FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='immutable adjustment';
