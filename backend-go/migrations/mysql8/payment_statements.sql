CREATE TABLE IF NOT EXISTS adx_payment_statements (
  network_code VARCHAR(32) NOT NULL,
  bill_month CHAR(7) NOT NULL,
  currency CHAR(3) NOT NULL,
  gross DECIMAL(18,2) NOT NULL,
  early_deduction DECIMAL(18,2) NOT NULL,
  monthly_deduction DECIMAL(18,2) NOT NULL,
  PRIMARY KEY(network_code,bill_month)
);
