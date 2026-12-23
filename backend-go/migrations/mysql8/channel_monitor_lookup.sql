CREATE INDEX idx_regression_channel_domain ON regression_events(soap_account_id,domain,id);
CREATE INDEX idx_coverage_channel_domain ON coverage_alerts(soap_account_id,domain,id);
