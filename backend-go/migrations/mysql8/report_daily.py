"""Build AdX report-day aggregates while holding the same lock as fact writers."""
import time
import pymysql

started = time.monotonic()
db = pymysql.connect(read_default_file="/root/adx-mysql-setup/root.cnf", database="adx_platform")
cursor = db.cursor()
cursor.execute("""CREATE TABLE IF NOT EXISTS adx_report_daily (
 report_date VARCHAR(10) NOT NULL,
 source_file VARCHAR(512) NOT NULL,
 account VARCHAR(512) NOT NULL,
 ad_unit VARCHAR(512) NOT NULL,
 ad_unit_id VARCHAR(512) NOT NULL,
 domain VARCHAR(253) NOT NULL,
 country VARCHAR(512) NOT NULL,
 channel_id BIGINT NOT NULL,
 revenue DOUBLE NOT NULL,
 requests BIGINT NOT NULL,
 matched_requests BIGINT NOT NULL,
 impressions BIGINT NOT NULL,
 clicks BIGINT NOT NULL,
 factRows BIGINT NOT NULL,
 KEY adx_report_date_channel(report_date,channel_id),
 KEY adx_report_account_date(account(128),report_date),
 KEY adx_report_unit_date(ad_unit_id(128),report_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin""")
db.begin()
try:
    cursor.execute("SELECT id FROM adx_storage_state WHERE id=1 FOR UPDATE")
    cursor.execute("DELETE FROM adx_report_daily")
    cursor.execute("""INSERT INTO adx_report_daily
      (report_date,source_file,account,ad_unit,ad_unit_id,domain,country,channel_id,
       revenue,requests,matched_requests,impressions,clicks,factRows)
      SELECT report_date,source_file,account,ad_unit,ad_unit_id,domain,country,channel_id,
       SUM(revenue),SUM(requests),SUM(matched_requests),SUM(impressions),SUM(clicks),COUNT(*)
      FROM revenue_facts
      GROUP BY report_date,source_file,account,ad_unit,ad_unit_id,domain,country,channel_id""")
    grouped = cursor.rowcount
    cursor.execute("SELECT COUNT(*),COALESCE(SUM(revenue),0),COALESCE(SUM(requests),0),COALESCE(SUM(matched_requests),0),COALESCE(SUM(impressions),0),COALESCE(SUM(clicks),0) FROM revenue_facts")
    expected = cursor.fetchone()
    cursor.execute("SELECT COALESCE(SUM(factRows),0),COALESCE(SUM(revenue),0),COALESCE(SUM(requests),0),COALESCE(SUM(matched_requests),0),COALESCE(SUM(impressions),0),COALESCE(SUM(clicks),0) FROM adx_report_daily")
    actual = cursor.fetchone()
    assert expected[0] == actual[0]
    assert abs(float(expected[1])-float(actual[1])) < .000001
    assert expected[2:] == actual[2:]
    cursor.execute("UPDATE adx_storage_state SET revision=revision+1 WHERE id=2")
    db.commit()
    print("ADX_REPORT_DAILY_READY", "facts", expected[0], "groups", grouped, "seconds", round(time.monotonic()-started,2), flush=True)
except BaseException:
    db.rollback()
    raise
