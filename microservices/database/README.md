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

Run `gbl test -tags=gbl_acceptance -race -count=1 -v .` from this directory. The in-memory SQLite test covers BaseMapper, all four SQL annotations, commit after a handled error, rollback on a returned error, rollback on explicit and automatic panics, and nested savepoints. Plain `go test` skips proxy generation.

## Switch databases

The example imports all three dialects. Set the following environment variables and restart to switch databases. Use a dedicated test database. On first access, the example creates `gbl_demo_users` and writes the specified user records. Records in external databases persist after shutdown.

| Database | GBL_DATASOURCE_DRIVER | Example GBL_DATASOURCE_DSN |
| --- | --- | --- |
| MySQL | `mysql` | `user:password@tcp(127.0.0.1:3306)/gbl_test?parseTime=true&timeout=3s` |
| PostgreSQL | `pgx` | `host=127.0.0.1 user=user password=password dbname=gbl_test connect_timeout=3` |
| SQLite | `sqlite3` | `:memory:` |

Production applications only need to import their chosen dialect. See the [native SQL](https://github.com/lutme/contrib/blob/main/database/README.md) and [GORM](https://github.com/lutme/contrib/blob/main/orm/gorm/README.md) guides.

## PostgreSQL · 多数据源与主从读写分离

Use the [PostgreSQL guide](postgres/README.md) to prepare the schema, configure pgx and verify the actual server behind each request. Both profiles reuse the handlers above. The diagnostic route requires the `postgres_demo` build tag.

按 [PostgreSQL 操作指南](postgres/README.md)准备表结构、设置连接串并验证请求实际访问的节点。两套配置复用上面的业务接口，只有带 `postgres_demo` 标签构建时才会开放路由查询接口。

| Profile / 配置 | Topology / 拓扑 |
| --- | --- |
| [postgres-multi](application-postgres-multi.yaml) | Default primary and an independent reporting database · 业务主库与独立报表库 |
| [postgres-cluster](application-postgres-cluster.yaml) | Same sources plus two physical standbys for ordinary reads · 业务库增加两个流复制备库，报表库独立 |

## MySQL · Named sources and replicas · 多数据源与读写分离

[application-cluster.yaml](application-cluster.yaml) uses MySQL. Prepare a primary and two read-only replicas with replication already running. Prepare an independent reporting database containing the same `gbl_demo_users` table. A different row count in reporting makes source selection visible.

默认单机示例保持不变。集群示例需要已建立复制关系的 MySQL 主库和两个只读副本，另需一个独立报表库。先在报表库准备同结构的 `gbl_demo_users` 表，并放入与主库不同数量的数据。示例不负责建立数据库复制。

| Environment variable | Connection / 用途 |
| --- | --- |
| `MYSQL_PRIMARY_DSN` | Default primary / 默认主库 |
| `MYSQL_REPLICA_1_DSN`, `MYSQL_REPLICA_2_DSN` | Read-only replicas / 只读副本 |
| `REPORTING_DSN` | Independent reporting database / 报表库 |

Set all four environment variables using driver DSNs. Remove any prior `GBL_DATASOURCE_DSN` and `GBL_DATASOURCE_DRIVER` overrides. Start with `gbl run . --gbl.profiles.active=cluster`.

通过上面四个环境变量提供连接串，清除之前的默认数据源覆盖项，再以 `cluster` 环境启动。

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

强制读主立即得到 Ada，普通读取可能有复制延迟。事务内改名后可读到 Grace。最后一个接口复用 Mapper 查询报表库，未配置该库时返回 503。可通过各节点的查询计数核对读取分布。

Compare `/count` (GORM DBResolver) and `/sql/count` (native `database.ReadDB()`). Both use the same Boot pools. Stop both demo replicas and wait for the next health check. Both endpoints should still read the primary. Restore a replica, wait for the recovery log and confirm its query counter increases.

对比 `/count`（GORM DBResolver）和 `/sql/count`（原生 `database.ReadDB()`）。两者共享 Boot 连接池。停掉两个示例副本，等下一次健康检查后，两个接口都应能从主库读取。恢复一个副本，等到出现恢复日志，再核对该副本的查询计数。
