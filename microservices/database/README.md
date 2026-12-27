# Database example

The default SQLite database runs in memory and resets on restart. Use Go 1.27, CGO and a C compiler with GBL, Boot, CLI and Contrib in the same workspace. Install the workspace CLI and run `gbl run .` from this directory.

Run these commands in a second terminal. On Windows PowerShell, use `curl.exe`.

```sh
curl -X PUT http://127.0.0.1:9841/users/42/Ada
curl http://127.0.0.1:9841/users/42
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl http://127.0.0.1:9841/count
```

The first two requests return `{"id":42,"name":"Ada"}`. The PATCH handler calls a custom `@Update` method inside `@Transactional` and reads Grace back with `GetByID` in the same transaction. Starting with an empty database, the final `Count()` returns `1`. Press Ctrl+C to stop.

Run `gbl test -tags=gbl_acceptance -race -count=1 -v .` from this directory. The in-memory SQLite test covers BaseMapper, all four SQL annotations, commit after a handled error, rollback on a returned error, rollback on explicit and automatic panics, and nested savepoints. Plain `go test` skips proxy generation.

## Switch databases

The example imports all three dialects. Set the following environment variables and restart to switch databases. Use a dedicated test database. On first access, the example creates `gbl_demo_users` and writes the specified user records. Records in external databases persist after shutdown.

| Database | GBL_DATASOURCE_DRIVER | Example GBL_DATASOURCE_DSN |
| --- | --- | --- |
| MySQL | `mysql` | `user:password@tcp(127.0.0.1:3306)/gbl_test?parseTime=true&timeout=3s` |
| PostgreSQL | `pgx` | `host=127.0.0.1 user=user password=password dbname=gbl_test connect_timeout=3` |
| SQLite | `sqlite3` | `:memory:` |

Production applications only need to import their chosen dialect. See the [native SQL](https://github.com/lutme/contrib/blob/main/database/README.md) and [GORM](https://github.com/lutme/contrib/blob/main/orm/gorm/README.md) guides.
