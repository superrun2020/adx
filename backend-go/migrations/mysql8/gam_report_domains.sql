CREATE TABLE IF NOT EXISTS adx_gam_report_domains (
  network_code VARCHAR(32) CHARACTER SET ascii NOT NULL,
  domain VARCHAR(253) CHARACTER SET ascii NOT NULL,
  PRIMARY KEY (network_code, domain)
) ENGINE=InnoDB;
