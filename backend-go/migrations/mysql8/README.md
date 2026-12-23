# AdX MySQL 8.0 migration

Production uses the private `adx_platform` database on the AdX host. The application connects through `/run/adx-mysql/mysql.sock` as `adx_app`. Credentials belong in the server environment. The database account has data access only to this schema.

Build the production backend from `backend-go` with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags adxmysql -o adx-server .`. The SQLite build supports the existing local regression suite and the pre-migration recovery binary. Deployments to the MySQL instance must use the `adxmysql` build tag.

`schema.mysql.sql` records the migrated schema. Initialize `adx_storage_state` with `INSERT INTO adx_storage_state(id) VALUES(1)` on a fresh installation, then run `report_cache_revision.py` and `report_daily.py` before starting the current application. Response caches use the report revision counter, rather than the global GTID, so login, audit and mail activity cannot evict report responses. Use strict SQL mode and UTC for server timestamps. GAM report dates retain each account's reporting timezone.

`import.py` imports a verified, consistent SQLite snapshot into an empty `adx_platform` schema. It preserves primary keys, foreign keys, nullable unique-key behavior, PDF bytes and credential ciphertext. Text dimensions in the long revenue identity use a generated full-value digest to fit InnoDB's index size limit. Secondary lookup indexes use prefixes without changing matching semantics.

`catchup.py` is the one-time cutover tool for this installation. `track` installs change capture in the source SQLite database. `base` compares the rehearsal snapshot with a live read transaction. `tail` applies changes after the last committed migration position. Stop all application writers before the final `tail`, verify the imported records, then switch the application. `finish` removes source capture after cutover. The source and snapshot paths are explicit at the top of the script.

`compare.py` verifies account/day/channel counters and income, domain settlement summaries, signed PDF bytes, signatures and encrypted GAM credentials. The source snapshot must match the reconciliation point. Retain the final SQLite source and the old executable for recovery. Any rollback after new MySQL writes requires reconciling those writes first.

`adx_unit_daily` contains raw counters grouped by day, source, account, ad unit, domain and channel. Ownership and share percentages are still evaluated at query time. Every fact writer takes the `adx_storage_state` row lock before changing revenue records and rebuilds the affected summary dates within that transaction. The application uses READ COMMITTED isolation so a waiting writer sees preceding committed changes.

`adx_report_daily` also retains ad unit ID, country and original fact counts. Non-hourly reports aggregate these rows before evaluating settlement rules. Weighted share averages preserve the original fact weighting; hourly reports continue to read original facts. Both daily tables and the revision are updated in the same fact-write transaction. The migration verifies revenue, counters and fact counts before committing its initial rebuild. During upgrade from an older binary, stop its writers and run the rebuild again immediately before switching executables.

Apply `monthly_billing.sql` once before starting the monthly billing worker. It adds the locked rate date, allows one site to have multiple channels in a month and stores each network's dedicated GAM report name. Existing bills are retained.

Apply `billing_workflow.sql` before starting the bill-dispatch release. It creates per-channel monthly bill states and keeps invoice and payment-proof attachments in the AdX database.

Apply `billing_workflow_usd.sql` and `billing_workflow_usd_backfill.sql` before starting the dispatch USD snapshot release. They store the USD equivalent in each issued channel bill so later bill refreshes cannot change the amount already sent. Existing IDR bills are backfilled from their locked IDR total and the unique exchange rate on their monthly GAM bills.

`report_cache_revision.py` installs invalidation triggers on ownership, domain and share configuration. Fact imports and dashboard refreshes increment the same counter from the application. Keep this coverage updated when adding a new source of report data. Concurrent identical cold requests share one computation; expensive report and public API requests share a six-query limit. Warm responses bypass that limit. Client cancellation cancels report SQL, while pooled MySQL version reads recover for subsequent requests.

The report revision uses storage-state row 2, separate from the fact-writer serialization lock in row 1. This prevents configuration triggers from reversing the lock order used by fact imports and their channel foreign keys. The MySQL runtime tests verify this lock isolation and roll back their configuration changes.

On this 7 GB production host, the private MySQL service is capped at 1536 MB, with `temptable_max_ram=128M`, `temptable_max_mmap=128M`, a 384 MB buffer pool and 256 MB redo capacity. Defaults allow temporary calculations alone to use 1 GB, exceeding the former whole-service cap during large aggregate rebuilds. Keep temporary memory below the service limit and account for InnoDB and connection overhead.

The MySQL runtime regression test checks upserts, email-code cooldowns and summary accuracy inside a rolled-back transaction. It requires the isolated imported database and `ADX_MYSQL_VERIFY=true`. Build the test executable from the production Go files and `mysql_runtime_test.go`, excluding the SQLite backend files and other test files. Run it with `-test.run TestMySQLRuntime -test.v`. The usual `go test ./...` continues to run the SQLite regression suite.
