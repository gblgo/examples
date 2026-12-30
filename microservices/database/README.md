# Database example

The default SQLite database runs in memory and resets on restart. Use Go 1.27, CGO and a C compiler with GBL, Boot, CLI and Contrib in the same workspace. Install the workspace CLI and run `gbl run .` from this directory.

Run these commands in a second terminal. On Windows PowerShell, use `curl.exe`.

```sh
curl -X PUT http://127.0.0.1:9841/users/42/Ada
curl http://127.0.0.1:9841/users/42
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl http://127.0.0.1:9841/count
```

The first two requests return `{"id":42,"name":"Ada"}`. The PATCH handler calls a custom `@Update` method inside `@Transactional` and reads Grace back with `GetById` in the same transaction. Starting with an empty database, the final `Count()` returns `1`. Press Ctrl+C to stop.

If you have the local acceptance test, run `gbl test -tags=gbl_acceptance -race -count=1 -v .` from this directory. The in-memory SQLite test covers BaseMapper, all four SQL annotations, commit after a handled error, rollback on a returned error, rollback on explicit and automatic panics, and nested savepoints. Plain `go test` skips proxy generation.

## Switch databases

The example imports all three dialects. Set the following environment variables and restart to switch databases. Use a dedicated test database. On first access, the example creates `gbl_demo_users` and writes the specified user records. Records in external databases persist after shutdown.

| Database | GBL_DATASOURCE_DRIVER | Example GBL_DATASOURCE_DSN |
| --- | --- | --- |
| MySQL | `mysql` | `user:password@tcp(127.0.0.1:3306)/gbl_test?parseTime=true&timeout=3s` |
| PostgreSQL | `pgx` | `host=127.0.0.1 user=user password=password dbname=gbl_test connect_timeout=3` |
| SQLite | `sqlite3` | `:memory:` |

Production applications only need to import their chosen dialect. See the [native SQL](https://github.com/lutme/contrib/blob/main/database/README.md) and [GORM](https://github.com/lutme/contrib/blob/main/orm/gorm/README.md) guides.

## PostgreSQL sources and read replicas

Use the [PostgreSQL guide](postgres/README.md) to prepare the schema, configure pgx and verify the actual server behind each request. Both profiles reuse the handlers above. The diagnostic route requires the `postgres_demo` build tag.

| Profile | Topology |
| --- | --- |
| [postgres-multi](application-postgres-multi.yaml) | Default primary and an independent reporting database |
| [postgres-cluster](application-postgres-cluster.yaml) | Same sources plus two physical standbys for ordinary reads |

## MySQL · Named sources and replicas

[application-cluster.yaml](application-cluster.yaml) uses MySQL. Prepare a primary and two read-only replicas with replication already running. Prepare an independent reporting database containing the same `gbl_demo_users` table. A different row count in reporting makes source selection visible.

| Environment variable | Connection |
| --- | --- |
| `MYSQL_PRIMARY_DSN` | Default primary |
| `MYSQL_REPLICA_1_DSN`, `MYSQL_REPLICA_2_DSN` | Read-only replicas |
| `REPORTING_DSN` | Independent reporting database |

Set all four environment variables using driver DSNs. Remove any prior `GBL_DATASOURCE_DSN` and `GBL_DATASOURCE_DRIVER` overrides. Start with `gbl run . --gbl.profiles.active=cluster`.

```bash
curl -X PUT http://127.0.0.1:9841/users/42/Ada
curl http://127.0.0.1:9841/users/42/primary
curl http://127.0.0.1:9841/users/42
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl http://127.0.0.1:9841/count
curl http://127.0.0.1:9841/sql/count
curl http://127.0.0.1:9841/reporting/count
```

The forced primary read sees Ada immediately. Ordinary reads can lag. The transactional rename sees Grace before commit. The final request runs the same mapper on `reporting`. Without a configured reporting source, that last endpoint returns 503. Confirm replica selection with per-node query counters.

Compare `/count` (GORM DBResolver) and `/sql/count` (native `database.ReadDB()`). Both use the same Boot pools. Stop both demo replicas and wait for the next health check. Both endpoints should still read the primary. Restore a replica, wait for the recovery log and confirm its query counter increases.

### MySQL 8 GTID drill

Use an isolated [GTID replication setup](https://dev.mysql.com/doc/refman/8.0/en/replication-gtids-howto.html) with distinct server IDs and data directories. The local run used MySQL 8.0.46 with automatic positioning, a primary on 13306 and `super_read_only` replicas on 13307 and 13308. Reporting used a separate schema on the same MySQL server as the primary. Give readers only SELECT access.

1. Run [replication-status.sql](mysql/replication-status.sql) on each replica as a monitoring user. Check the source UUID, both threads ON and no worker errors. Write user 42 as Ada. Wait for the source GTID set on both replicas before testing.
2. Compare the SELECT counters before and after four calls to `/count`. Repeat for `/sql/count` without competing traffic. Both paths recorded two queries per replica.
3. On both disposable replicas, issue `STOP REPLICA SQL_THREAD`. Rename Ada to Grace using PATCH. The transaction and forced primary read returned Grace while the replica read still returned Ada. Always run `START REPLICA SQL_THREAD` on both and wait for catch-up.
4. Stop 13307, then 13308. After each `Replica default/N unavailable` log, repeat step 2. The surviving reader handled all four requests, then the primary handled all four. Update to Lin with both replicas down. Restore each replica and wait for both the recovery log and GTID catch-up. Both contained Lin and reads returned to 2+2.

This checks reader fallback while the source stays online. Boot checks connectivity every ten seconds. Queries can fail before detection.
