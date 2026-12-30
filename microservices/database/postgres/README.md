# PostgreSQL · Multiple data sources and read replicas

Run commands from [microservices/database](../) with the [workspace CLI](../../README.md#run-from-sibling-checkouts). Both profiles load on top of `application.yaml` and reuse [the same handlers](../main.go). Clear any `GBL_DATASOURCE_DRIVER` and `GBL_DATASOURCE_DSN` overrides first.

| Profile | Default | Reporting |
| --- | --- | --- |
| [postgres-multi](../application-postgres-multi.yaml) | Reads and writes on the primary | Independent database |
| [postgres-cluster](../application-postgres-cluster.yaml) | Primary for writes and transactions, two streaming standbys for reads | Same independent database |

## 1. Prepare two databases

Use empty demo databases on separate instances. On the business primary, make `gbl_writer` the owner of `gbl_main`. The example runs `CREATE TABLE IF NOT EXISTS` on first use. Create the login `gbl_reader` here if using replicas. On the reporting instance, create `gbl_reports` and the login `gbl_reporter`. Set passwords separately.

### Optional local setup

Skip this section if you already have the databases and roles above. With PostgreSQL 17 tools on `PATH`, use an empty directory outside the repository and a regular OS account. Keep this terminal for `pg_ctl` and `pg_basebackup`. Use the application terminal for SQL files and `gbl run`.

```sh
initdb -D main -U postgres -A scram-sha-256 -W -E UTF8 --no-locale
initdb -D reports -U postgres -A scram-sha-256 -W -E UTF8 --no-locale
pg_ctl -D main -l main.log -o "-h 127.0.0.1 -p 15432 -c cluster_name=main -c wal_level=replica -c wal_keep_size=128MB" -w start
pg_ctl -D reports -l reports.log -o "-h 127.0.0.1 -p 15435 -c cluster_name=reports" -w start
psql -X -h 127.0.0.1 -p 15432 -U postgres -d postgres
```

In that `psql` session, create the business roles and database. The reader and replication roles are optional for `postgres-multi`. Use the password prompts to avoid writing secrets in SQL.

```sql
CREATE ROLE gbl_writer LOGIN;
\password gbl_writer
CREATE DATABASE gbl_main OWNER gbl_writer;
CREATE ROLE gbl_reader LOGIN;
\password gbl_reader
CREATE ROLE gbl_stream LOGIN REPLICATION;
\password gbl_stream
\q
```

Before creating the reporting role and database, connect to the reporting instance with `psql -X -h 127.0.0.1 -p 15435 -U postgres -d postgres`.

```sql
CREATE ROLE gbl_reporter LOGIN;
\password gbl_reporter
CREATE DATABASE gbl_reports;
\q
```

### Initialize the tables

From the application directory, run the following in Bash or PowerShell. Use the reporting database owner in place of `postgres` if needed.

```sh
psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 15432 -U gbl_writer -d gbl_main -f postgres/schema.sql
psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 15435 -U postgres -d gbl_reports -f postgres/schema.sql -f postgres/reporting.sql -c "GRANT SELECT ON gbl_demo_users TO gbl_reporter"
```

[The schema](schema.sql) is shared. [The seed script](reporting.sql) inserts users 9001 and 9002 only in reporting. With no business writes, `/count` should return `0` and `/reporting/count` should return `2`.

## 2. Connect and run

Use a private [PostgreSQL password file](https://www.postgresql.org/docs/17/libpq-pgpass.html) with an entry per host, port, database and user. Point `PGPASSFILE` at it. The following PowerShell DSNs disable TLS only for a loopback demo. Use verified TLS for remote connections. In Bash use `export NAME='value'`.

The application file uses the following format. Replace the placeholders locally and limit file access to the owner (`chmod 600` on Unix). Keep replication credentials in a separate file read by the PostgreSQL OS account.

```text
127.0.0.1:15432:gbl_main:gbl_writer:<writer-password>
127.0.0.1:15435:gbl_reports:gbl_reporter:<reporter-password>
127.0.0.1:15433:gbl_main:gbl_reader:<reader-password>
127.0.0.1:15434:gbl_main:gbl_reader:<reader-password>
```

```powershell
# Use a private file outside the repository.
$env:PGPASSFILE = "$HOME/pg-demo.conf"
$env:PG_PRIMARY_DSN   = 'host=127.0.0.1 port=15432 user=gbl_writer dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=primary'
$env:PG_REPORTING_DSN = 'host=127.0.0.1 port=15435 user=gbl_reporter dbname=gbl_reports sslmode=disable connect_timeout=2 target_session_attrs=primary'
gbl run -tags=postgres_demo . --gbl.profiles.active=postgres-multi
```

Try the requests in section 4. To add standby reads, stop the service, keep these two DSNs and continue below.

## 3. Add two physical standbys

Grant read access on the primary. Create the two standbys with PostgreSQL [streaming replication](https://www.postgresql.org/docs/17/warm-standby.html#STREAMING-REPLICATION). If replication already exists, wait for the grant to replay. Never run the schema or seed scripts on a standby.

```sh
psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 15432 -U gbl_writer -d gbl_main -c "GRANT SELECT ON gbl_demo_users TO gbl_reader"
```

For an isolated local setup, allow the replication-only login `gbl_stream` from loopback in `pg_hba.conf`. Give the PostgreSQL process access to a password file with a `replication` entry. Run [pg_basebackup](https://www.postgresql.org/docs/17/app-pgbasebackup.html) twice as the database OS user, outside the repository, using fresh data directories. `-R` records the upstream connection. Keep the password file available on restart.

In the PostgreSQL terminal, set `PGPASSFILE` to the absolute path of a separate private file containing `127.0.0.1:15432:replication:gbl_stream:<stream-password>`. Keep the application terminal’s password file unchanged.

```sh
pg_basebackup -h 127.0.0.1 -p 15432 -U gbl_stream -D standby1 -X stream -R -c fast
pg_basebackup -h 127.0.0.1 -p 15432 -U gbl_stream -D standby2 -X stream -R -c fast
pg_ctl -D standby1 -l standby1.log -o "-h 127.0.0.1 -p 15433 -c cluster_name=replica1 -c hot_standby=on" -w start
pg_ctl -D standby2 -l standby2.log -o "-h 127.0.0.1 -p 15434 -c cluster_name=replica2 -c hot_standby=on" -w start
```

```sql
-- Primary: two streaming rows.
SELECT application_name, state, sync_state, replay_lsn FROM pg_stat_replication;
-- Each standby: true and on.
SELECT pg_is_in_recovery(), current_setting('transaction_read_only');
```

Back in the application directory, add both reader DSNs and restart.

```powershell
$env:PG_REPLICA_1_DSN = 'host=127.0.0.1 port=15433 user=gbl_reader dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=standby'
$env:PG_REPLICA_2_DSN = 'host=127.0.0.1 port=15434 user=gbl_reader dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=standby'
gbl run -tags=postgres_demo . --gbl.profiles.active=postgres-cluster
```

## 4. Observe real routing

Use a second terminal. On Windows use `curl.exe`. Only the `postgres_demo` build includes [these diagnostic routes](../postgres.go). They reveal server metadata, so keep them local. Omit the tag to run just the business endpoints.

```sh
curl http://127.0.0.1:9841/postgres/route/mapper
curl http://127.0.0.1:9841/postgres/route/mapper
curl http://127.0.0.1:9841/postgres/route/sql
curl http://127.0.0.1:9841/postgres/route/sql
curl http://127.0.0.1:9841/postgres/route/primary
curl http://127.0.0.1:9841/postgres/route/transaction
curl http://127.0.0.1:9841/postgres/route/reporting
```

Example response from a standby

```json
{"source":"default","database":"gbl_main","node":"replica1","port":15433,"standby":true}
```

`source` comes from the GBL callback. PostgreSQL returns the other four fields. `node` can be empty if `cluster_name` is unset. Compare consecutive requests with no other traffic. The two paths share the same selection policy, so the first port can vary.

| Target | API | postgres-multi | postgres-cluster |
| --- | --- | --- | --- |
| `mapper` | `@Select` / GORM DBResolver | 15432 | 15433 ↔ 15434 |
| `sql` | `database.ReadDB()` | 15432 | 15433 ↔ 15434 |
| `primary` | `database.WithPrimary` | 15432 | 15432 |
| `transaction` | `@Transactional` | 15432 | 15432 |
| `reporting` | `database.WithSource("reporting", …)` | 15435 | 15435 |

```sh
curl -X PUT http://127.0.0.1:9841/users/42/Ada
curl http://127.0.0.1:9841/users/42/primary
curl http://127.0.0.1:9841/users/42
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl http://127.0.0.1:9841/count
curl http://127.0.0.1:9841/sql/count
curl http://127.0.0.1:9841/reporting/count
```

The primary returns Ada immediately. The rename reads Grace in the same transaction. After replay, the counts are `1`, `1` and `2` on initially empty databases with the supplied reporting seed. A standby can temporarily return older data or 404 after a new insert.

## 5. Replication and outage checks

Verified locally on PostgreSQL 17.7 with one primary, two asynchronous physical standbys and one independent reporting instance. Use only disposable instances for these checks. Keep pauses brief and always resume replay on both standbys. See [PostgreSQL recovery controls](https://www.postgresql.org/docs/17/functions-admin.html#FUNCTIONS-RECOVERY-CONTROL).

1. Repeat the PUT and confirm Ada on both standbys. As an administrator, run `SELECT pg_wal_replay_pause();` on each and wait for `SELECT pg_get_wal_replay_pause_state();` to return `paused`. Repeat the PATCH. The transaction and `/users/42/primary` return Grace while `/users/42` returns Ada.
2. Run `SELECT pg_wal_replay_resume();` on **both** standbys. Capture `SELECT pg_current_wal_flush_lsn();` on the primary. Wait for `pg_last_wal_replay_lsn()` on each standby to reach that position. Both then return Grace.
3. Stop standby 1 with `pg_ctl -D standby1 -m fast -w stop` and wait for the unavailable log. Both read paths now use 15434. Stop standby 2 the same way. After detection, both paths use 15432. Rename the user again and confirm reporting still contains only 9001 and 9002.
4. Repeat the `pg_ctl … start` commands from section 3 one at a time. After each recovery log and WAL catch-up, verify both read paths. They use 15433 first, then both standbys. The application stays running throughout.

Health checks probe connectivity every 10 seconds. They do not measure replay lag. A query during detection can fail and is never automatically replayed. The exercise covers reader fallback only. PostgreSQL or the deployment platform manages primary promotion.

## 6. Promote a standby and reconnect

Use a new disposable cluster prepared as above with all three business nodes online. Keep the reporting DSN unchanged. Before starting the application, include 15433 in the writer's password file and in the separate replication password file. The writer entry uses database `gbl_main` and the replication entry uses `replication`. Give the first read pool both standby addresses. pgx pairs hosts and ports in order.

```powershell
$env:PG_PRIMARY_DSN = 'host=127.0.0.1,127.0.0.1 port=15432,15433 user=gbl_writer dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=primary'
$env:PG_REPLICA_1_DSN = 'host=127.0.0.1,127.0.0.1 port=15433,15434 user=gbl_reader dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=standby'
# Keep PG_REPLICA_2_DSN and PG_REPORTING_DSN.
gbl run -tags=postgres_demo . --gbl.profiles.active=postgres-cluster
```

1. Write Ada with `PUT /users/42/Ada`. Confirm it on **both** standbys and verify that `GET /postgres/route/primary` returns 15432.
2. In the setup directory, stop and isolate the old primary before [promoting the first standby](https://www.postgresql.org/docs/17/warm-standby-failover.html). The second command must run only after the first succeeds and the old primary cannot accept writes.

```sh
pg_ctl -D main -m fast -w stop
pg_ctl -D standby1 -w promote
```

3. On 15434, use an administrator session to change `primary_conninfo` and reload. Replace the passfile path with the absolute path readable by the database process. Wait for a `streaming` row on 15433.

```sql
ALTER SYSTEM SET primary_conninfo = 'host=127.0.0.1 port=15433 user=gbl_stream application_name=replica2 passfile=/absolute/path/to/replication.pgpass sslmode=disable';
SELECT pg_reload_conf();
```

4. Leave GBL running. Compare the HTTP output with `PostgreSQL route resolved` logs. The probe logs the route, logical source, port and role.

```sh
curl http://127.0.0.1:9841/postgres/route/primary
curl http://127.0.0.1:9841/postgres/route/transaction
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl -X PUT http://127.0.0.1:9841/users/43/Alan
curl http://127.0.0.1:9841/postgres/route/mapper
curl http://127.0.0.1:9841/postgres/route/sql
```

Both primary probes returned 15433. The transaction and insert reached 15434, and reporting still contained two records. pgx checks `target_session_attrs` when opening connections. A reader connected before promotion briefly kept using 15433. With the demo's `conn-max-lifetime: 30s`, both read paths converged on 15434 without terminating sessions or restarting GBL. The observed delay of about 29 seconds is specific to this run.

Keep 15432 offline until it has been rebuilt or rewound to follow the new primary. Do not start two writable copies. PostgreSQL or your HA manager handles promotion. A failed in-flight write must be reconciled before retrying.

## 7. Stop the demo

After promotion, skip the final command for the old primary because it is already stopped. Stop the application with Ctrl+C. From the local setup directory, stop only the instances you created. Skip the first two commands for a two-database setup. Remove temporary password files when finished.

```sh
pg_ctl -D standby2 -m fast -w stop
pg_ctl -D standby1 -m fast -w stop
pg_ctl -D reports -m fast -w stop
pg_ctl -D main -m fast -w stop
```
