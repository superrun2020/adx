# AdX MySQL 8.0 migration

Production uses the private `adx_platform` database on the AdX host. The application connects through `/run/adx-mysql/mysql.sock` as `adx_app`. Credentials belong in the server environment. The database account has data access only to this schema.

Build the production backend from `backend-go` with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags adxmysql -o adx-server .`. The SQLite build supports the existing local regression suite and the pre-migration recovery binary. Deployments to the MySQL instance must use the `adxmysql` build tag.

`schema.mysql.sql` records the migrated schema. Initialize `adx_storage_state` with `INSERT INTO adx_storage_state(id) VALUES(1)` on a fresh installation. MySQL must enable GTID and binary logging because response caches use the committed GTID set to detect database changes. Use strict SQL mode and UTC for server timestamps. GAM report dates retain each account's reporting timezone.

`import.py` imports a verified, consistent SQLite snapshot into an empty `adx_platform` schema. It preserves primary keys, foreign keys, nullable unique-key behavior, PDF bytes and credential ciphertext. Text dimensions in the long revenue identity use a generated full-value digest to fit InnoDB's index size limit. Secondary lookup indexes use prefixes without changing matching semantics.

`catchup.py` is the one-time cutover tool for this installation. `track` installs change capture in the source SQLite database. `base` compares the rehearsal snapshot with a live read transaction. `tail` applies changes after the last committed migration position. Stop all application writers before the final `tail`, verify the imported records, then switch the application. `finish` removes source capture after cutover. The source and snapshot paths are explicit at the top of the script.

`compare.py` verifies account/day/channel counters and income, domain settlement summaries, signed PDF bytes, signatures and encrypted GAM credentials. The source snapshot must match the reconciliation point. Retain the final SQLite source and the old executable for recovery. Any rollback after new MySQL writes requires reconciling those writes first.

`adx_unit_daily` contains raw counters grouped by day, source, account, ad unit, domain and channel. Ownership and share percentages are still evaluated at query time. Every fact writer takes the `adx_storage_state` row lock before changing revenue records and rebuilds the affected summary dates within that transaction. The application uses READ COMMITTED isolation so a waiting writer sees preceding committed changes.

The MySQL runtime regression test checks upserts, email-code cooldowns and summary accuracy inside a rolled-back transaction. It requires the isolated imported database and `ADX_MYSQL_VERIFY=true`. Build the test executable from the production Go files and `mysql_runtime_test.go`, excluding the SQLite backend files and other test files. Run it with `-test.run TestMySQLRuntime -test.v`. The usual `go test ./...` continues to run the SQLite regression suite.
