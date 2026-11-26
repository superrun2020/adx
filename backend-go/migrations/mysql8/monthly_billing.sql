ALTER TABLE adx_monthly_bills ADD COLUMN fx_date VARCHAR(10) NOT NULL DEFAULT '';
ALTER TABLE adx_monthly_bill_links DROP PRIMARY KEY, ADD PRIMARY KEY (bill_id,domain,channel_id);
CREATE TABLE adx_monthly_bill_reports (
    network_code VARCHAR(64) COLLATE utf8mb4_0900_bin NOT NULL PRIMARY KEY,
    report_name VARCHAR(160) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
