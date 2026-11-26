"""Install the AdX report-specific invalidation counter in the private schema."""
import pymysql

connection = pymysql.connect(
    read_default_file="/root/adx-mysql-setup/root.cnf",
    database="adx_platform",
    autocommit=True,
)
cursor = connection.cursor()
cursor.execute("SHOW COLUMNS FROM adx_storage_state LIKE 'revision'")
if cursor.fetchone() is None:
    cursor.execute("ALTER TABLE adx_storage_state ADD COLUMN revision BIGINT UNSIGNED NOT NULL DEFAULT 0")

cursor.execute("INSERT IGNORE INTO adx_storage_state(id,revision) VALUES(2,0)")

tables = (
    "channels", "upstream_accounts", "upstream_share_versions",
    "channel_share_versions", "channel_share_rules", "channel_domain_share_rules",
    "ad_unit_domains", "gam_channel_assignments", "gam_domain_channel_assignments",
    "link_metadata", "channel_domains", "soap_accounts",
)
for table in tables:
    for event in ("INSERT", "UPDATE", "DELETE"):
        trigger = f"adx_report_cache_{table}_{event.lower()}"
        cursor.execute(f"SELECT 1 FROM information_schema.triggers WHERE trigger_schema=DATABASE() AND trigger_name=%s", (trigger,))
        exists = cursor.fetchone()
        if exists:
            cursor.execute(f"DROP TRIGGER {trigger}")
        cursor.execute(
            f"CREATE TRIGGER {trigger} AFTER {event} ON {table} FOR EACH ROW "
            "UPDATE adx_storage_state SET revision=revision+1 WHERE id=2"
        )

for table, event, condition in (
    ("import_runs", "INSERT", "TRUE"),
    ("soap_sync_runs", "UPDATE", "NEW.status='success' AND (OLD.status<>'success' OR NOT(NEW.finished_at <=> OLD.finished_at))"),
):
    trigger = f"adx_report_cache_{table}_{event.lower()}"
    cursor.execute("SELECT 1 FROM information_schema.triggers WHERE trigger_schema=DATABASE() AND trigger_name=%s", (trigger,))
    exists = cursor.fetchone()
    if exists:
        cursor.execute(f"DROP TRIGGER {trigger}")
    cursor.execute(
        f"CREATE TRIGGER {trigger} AFTER {event} ON {table} FOR EACH ROW BEGIN "
        f"IF {condition} THEN UPDATE adx_storage_state SET revision=revision+1 WHERE id=2; END IF; END"
    )
print("ADX_REPORT_CACHE_REVISION_READY")
