CREATE TABLE IF NOT EXISTS adx_bill_source_snapshots (
    bill_id BIGINT NOT NULL PRIMARY KEY,
    account_key VARCHAR(255) NOT NULL,
    owner_stamp CHAR(64) NOT NULL,
    facts LONGBLOB NOT NULL,
    FOREIGN KEY (bill_id) REFERENCES adx_monthly_bills(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
