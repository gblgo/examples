# PostgreSQL · Multiple data sources and read replicas / 多数据源与主从读写分离

Run commands from [microservices/database](../) with the [workspace CLI](../../README.md#run-from-sibling-checkouts). Both profiles load on top of `application.yaml` and reuse [the same handlers](../main.go). Clear any `GBL_DATASOURCE_DRIVER` and `GBL_DATASOURCE_DSN` overrides first.

按[工作区说明](../../README.md#run-from-sibling-checkouts)准备 CLI，进入 [microservices/database](../) 执行命令。两套配置都叠加在 `application.yaml` 上，复用[同一组业务接口](../main.go)。先清除已有的 `GBL_DATASOURCE_DRIVER` 和 `GBL_DATASOURCE_DSN` 覆盖项。

| Profile / 配置 | Default / 业务库 | Reporting / 报表库 |
| --- | --- | --- |
| [postgres-multi](../application-postgres-multi.yaml) | Reads and writes on the primary · 主库读写 | Independent database · 独立数据库 |
| [postgres-cluster](../application-postgres-cluster.yaml) | Primary for writes and transactions, two streaming standbys for reads · 主库写入和执行事务，两个流复制备库分担读取 | Same independent database · 同一个独立报表库 |

## 1. Prepare two databases / 准备两个独立数据库

Use empty demo databases on separate instances. On the business primary, make `gbl_writer` the owner of `gbl_main`. The example runs `CREATE TABLE IF NOT EXISTS` on first use. Create the login `gbl_reader` here if using replicas. On the reporting instance, create `gbl_reports` and the login `gbl_reporter`. Set passwords separately.

使用两个独立实例上的空演示库。将业务主库 `gbl_main` 的所有者设为 `gbl_writer`，示例首次访问会执行 `CREATE TABLE IF NOT EXISTS`。需要备库时，在业务主库创建登录角色 `gbl_reader`。报表实例单独创建 `gbl_reports` 和登录角色 `gbl_reporter`。密码单独设置。

### Optional local setup / 可选的本机初始化

Skip this section if you already have the databases and roles above. With PostgreSQL 17 tools on `PATH`, use an empty directory outside the repository and a regular OS account. Keep this terminal for `pg_ctl` and `pg_basebackup`. Use the application terminal for SQL files and `gbl run`.

已有上述数据库和账号可跳过这节。将 PostgreSQL 17 工具加入 `PATH`，用普通系统用户在仓库外的空目录执行以下命令。这个终端用于 `pg_ctl` 和 `pg_basebackup`，另一个终端在示例目录执行 SQL 文件和 `gbl run`。

```sh
initdb -D main -U postgres -A scram-sha-256 -W -E UTF8 --no-locale
initdb -D reports -U postgres -A scram-sha-256 -W -E UTF8 --no-locale
pg_ctl -D main -l main.log -o "-h 127.0.0.1 -p 15432 -c cluster_name=main -c wal_level=replica -c wal_keep_size=128MB" -w start
pg_ctl -D reports -l reports.log -o "-h 127.0.0.1 -p 15435 -c cluster_name=reports" -w start
psql -X -h 127.0.0.1 -p 15432 -U postgres -d postgres
```

In that `psql` session, create the business roles and database. The reader and replication roles are optional for `postgres-multi`. Use the password prompts to avoid writing secrets in SQL.

在刚才打开的 `psql` 会话中创建业务库和账号。仅运行 `postgres-multi` 可以跳过只读和复制账号。通过提示输入密码，避免将密码写入 SQL。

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

Connect to the reporting instance with `psql -X -h 127.0.0.1 -p 15435 -U postgres -d postgres`. / 执行这条命令连接报表实例，再创建报表账号和数据库。

```sql
CREATE ROLE gbl_reporter LOGIN;
\password gbl_reporter
CREATE DATABASE gbl_reports;
\q
```

### Initialize the tables / 初始化表结构

From the application directory, run the following in Bash or PowerShell. Use the reporting database owner in place of `postgres` if needed.

回到应用目录，在 Bash 或 PowerShell 中执行下列命令。报表库可用实际库所有者替换 `postgres`。

```sh
psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 15432 -U gbl_writer -d gbl_main -f postgres/schema.sql
psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 15435 -U postgres -d gbl_reports -f postgres/schema.sql -f postgres/reporting.sql -c "GRANT SELECT ON gbl_demo_users TO gbl_reporter"
```

[The schema](schema.sql) is shared. [The seed script](reporting.sql) inserts users 9001 and 9002 only in reporting. With no business writes, `/count` should return `0` and `/reporting/count` should return `2`.

两库共用[表结构](schema.sql)，[初始数据](reporting.sql)只在报表库插入编号 9001、9002 的记录。业务库第一次写入前，`/count` 应为 `0`，`/reporting/count` 应为 `2`。

## 2. Connect and run / 配置连接并启动

Use a private [PostgreSQL password file](https://www.postgresql.org/docs/17/libpq-pgpass.html) with an entry per host, port, database and user. Point `PGPASSFILE` at it. The following PowerShell DSNs disable TLS only for a loopback demo. Use verified TLS for remote connections. In Bash use `export NAME='value'`.

为每组主机、端口、库名和用户配置[密码文件](https://www.postgresql.org/docs/17/libpq-pgpass.html)，用 `PGPASSFILE` 指向其绝对路径。下面的 PowerShell 连接串只在本机回环地址上关闭 TLS，远程环境应校验证书。Bash 可改用 `export 变量名='值'`。

The application file uses the following format. Replace the placeholders locally and limit file access to the owner (`chmod 600` on Unix). Keep replication credentials in a separate file read by the PostgreSQL OS account.

应用密码文件格式如下。请在本机替换占位符，文件只允许所有者访问，Unix 下执行 `chmod 600`。复制账号凭据另存到 PostgreSQL 系统用户可读的独立文件。

```text
127.0.0.1:15432:gbl_main:gbl_writer:<writer-password>
127.0.0.1:15435:gbl_reports:gbl_reporter:<reporter-password>
127.0.0.1:15433:gbl_main:gbl_reader:<reader-password>
127.0.0.1:15434:gbl_main:gbl_reader:<reader-password>
```

```powershell
# Use a private file outside the repository. / 使用仓库外的私有密码文件。
$env:PGPASSFILE = "$HOME/pg-demo.conf"
$env:PG_PRIMARY_DSN   = 'host=127.0.0.1 port=15432 user=gbl_writer dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=primary'
$env:PG_REPORTING_DSN = 'host=127.0.0.1 port=15435 user=gbl_reporter dbname=gbl_reports sslmode=disable connect_timeout=2 target_session_attrs=primary'
gbl run -tags=postgres_demo . --gbl.profiles.active=postgres-multi
```

Try the requests in section 4. To add standby reads, stop the service, keep these two DSNs and continue below.

现在即可执行第 4 节的请求。需要主从读写分离时，先停止应用，保留前两个连接串，继续下一节。

## 3. Add two physical standbys / 增加两个物理备库

Grant read access on the primary. Create the two standbys with PostgreSQL [streaming replication](https://www.postgresql.org/docs/17/warm-standby.html#STREAMING-REPLICATION). If replication already exists, wait for the grant to replay. Never run the schema or seed scripts on a standby.

在业务主库授予读取权限。用 PostgreSQL [流复制](https://www.postgresql.org/docs/17/warm-standby.html#STREAMING-REPLICATION)建立两个备库。已有主备时等权限变更回放完成即可，无需在备库执行建表或初始化脚本。

```sh
psql -X -v ON_ERROR_STOP=1 -h 127.0.0.1 -p 15432 -U gbl_writer -d gbl_main -c "GRANT SELECT ON gbl_demo_users TO gbl_reader"
```

For an isolated local setup, allow the replication-only login `gbl_stream` from loopback in `pg_hba.conf`. Give the PostgreSQL process access to a password file with a `replication` entry. Run [pg_basebackup](https://www.postgresql.org/docs/17/app-pgbasebackup.html) twice as the database OS user, outside the repository, using fresh data directories. `-R` records the upstream connection. Keep the password file available on restart.

本地隔离环境可在 `pg_hba.conf` 允许专用复制账号 `gbl_stream` 从回环地址连接。给数据库进程准备包含 `replication` 条目的密码文件。用数据库系统用户在仓库外的全新目录分别执行 [pg_basebackup](https://www.postgresql.org/docs/17/app-pgbasebackup.html)。`-R` 写入上游连接信息，重启时也要能读取密码文件。

In the PostgreSQL terminal, set `PGPASSFILE` to the absolute path of a separate private file containing `127.0.0.1:15432:replication:gbl_stream:<stream-password>`. Keep the application terminal’s password file unchanged.

在数据库终端设置 `PGPASSFILE`，指向包含上述复制账号条目的私有文件绝对路径。应用终端仍使用自己的密码文件。

```sh
pg_basebackup -h 127.0.0.1 -p 15432 -U gbl_stream -D standby1 -X stream -R -c fast
pg_basebackup -h 127.0.0.1 -p 15432 -U gbl_stream -D standby2 -X stream -R -c fast
pg_ctl -D standby1 -l standby1.log -o "-h 127.0.0.1 -p 15433 -c cluster_name=replica1 -c hot_standby=on" -w start
pg_ctl -D standby2 -l standby2.log -o "-h 127.0.0.1 -p 15434 -c cluster_name=replica2 -c hot_standby=on" -w start
```

```sql
-- Primary: two streaming rows. / 业务主库应返回两行 streaming。
SELECT application_name, state, sync_state, replay_lsn FROM pg_stat_replication;
-- Each standby: true and on. / 分别在备库执行，应返回 true 和 on。
SELECT pg_is_in_recovery(), current_setting('transaction_read_only');
```

Back in the application directory, add both reader DSNs and restart. / 回到应用目录，补充两个只读连接串后启动。

```powershell
$env:PG_REPLICA_1_DSN = 'host=127.0.0.1 port=15433 user=gbl_reader dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=standby'
$env:PG_REPLICA_2_DSN = 'host=127.0.0.1 port=15434 user=gbl_reader dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=standby'
gbl run -tags=postgres_demo . --gbl.profiles.active=postgres-cluster
```

## 4. Observe real routing / 查看实际路由

Use a second terminal. On Windows use `curl.exe`. Only the `postgres_demo` build includes [these diagnostic routes](../postgres.go). They reveal server metadata, so keep them local. Omit the tag to run just the business endpoints.

另开一个终端，Windows 请使用 `curl.exe`。[诊断接口](../postgres.go)会返回节点信息，只在隔离演示环境加 `postgres_demo` 标签。去掉标签后业务接口仍可用。

```sh
curl http://127.0.0.1:9841/postgres/route/mapper
curl http://127.0.0.1:9841/postgres/route/mapper
curl http://127.0.0.1:9841/postgres/route/sql
curl http://127.0.0.1:9841/postgres/route/sql
curl http://127.0.0.1:9841/postgres/route/primary
curl http://127.0.0.1:9841/postgres/route/transaction
curl http://127.0.0.1:9841/postgres/route/reporting
```

Example response from a standby / 备库响应示例

```json
{"source":"default","database":"gbl_main","node":"replica1","port":15433,"standby":true}
```

`source` comes from the GBL callback. PostgreSQL returns the other four fields. `node` can be empty if `cluster_name` is unset. Compare consecutive requests with no other traffic. The two paths share the same selection policy, so the first port can vary.

`source` 来自 GBL 回调，其余四项由执行查询的 PostgreSQL 实例返回。未设置 `cluster_name` 时 `node` 可为空。请在无其他流量时连续请求同一路径，两种读取共用轮询策略，首个端口不固定。

| Target / 路径末段 | API | postgres-multi | postgres-cluster |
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

强制读主立即返回 Ada，改名事务在提交前读到 Grace。使用空业务库和配套报表数据时，回放追平后三个计数依次为 `1`、`1`、`2`。异步复制期间，普通读取可能看到旧值，新插入的记录也可能暂时返回 404。

## 5. Replication and outage checks / 真实主从联调验收

Verified locally on PostgreSQL 17.7 with one primary, two asynchronous physical standbys and one independent reporting instance. Use only disposable instances for these checks. Keep pauses brief and always resume replay on both standbys. See [PostgreSQL recovery controls](https://www.postgresql.org/docs/17/functions-admin.html#FUNCTIONS-RECOVERY-CONTROL).

本地 PostgreSQL 17.7 一主两备异步物理流复制和独立报表实例已通过以下验收。仅在可丢弃的演示实例上操作，暂停时间要短，结束时务必恢复两台备库的回放。参见 [PostgreSQL 恢复控制函数](https://www.postgresql.org/docs/17/functions-admin.html#FUNCTIONS-RECOVERY-CONTROL)。

1. Repeat the PUT and confirm Ada on both standbys. As an administrator, run `SELECT pg_wal_replay_pause();` on each and wait for `SELECT pg_get_wal_replay_pause_state();` to return `paused`. Repeat the PATCH. The transaction and `/users/42/primary` return Grace while `/users/42` returns Ada.
   在两台备库都能查到重新写入的 Ada 后，分别执行上述暂停命令并确认状态。再次改名，事务和强制读主都返回 Grace，普通读取仍返回 Ada。
2. Run `SELECT pg_wal_replay_resume();` on **both** standbys. Capture `SELECT pg_current_wal_flush_lsn();` on the primary. Wait for `pg_last_wal_replay_lsn()` on each standby to reach that position. Both then return Grace.
   **两台备库**分别执行恢复命令。记录主库的 WAL 刷盘位置，等待两台备库的回放位置都达到该值，再读均返回 Grace。
3. Stop standby 1 with `pg_ctl -D standby1 -m fast -w stop` and wait for the unavailable log. Both read paths now use 15434. Stop standby 2 the same way. After detection, both paths use 15432. Rename the user again and confirm reporting still contains only 9001 and 9002.
   在初始化目录逐台停止备库，每次等到不可用日志再检查。Mapper 和原生 SQL 先只读 15434，再回到 15432。此时仍能改名，报表库仍只有编号 9001、9002。
4. Repeat the `pg_ctl … start` commands from section 3 one at a time. After each recovery log and WAL catch-up, verify both read paths. They use 15433 first, then both standbys. The application stays running throughout.
   依次用第 3 节的启动命令恢复备库，等每台出现恢复日志且回放追平后复查。先验证读取只走 15433，再验证双备轮询，全程无需重启应用。

Health checks probe connectivity every 10 seconds. They do not measure replay lag. A query during detection can fail and is never automatically replayed. The exercise covers reader fallback only. PostgreSQL or the deployment platform manages primary promotion.

健康检查每 10 秒探测连通性，不判断复制延迟。检测窗口内的查询仍可能失败，框架不会自动重放。这里验收的是读库降级与恢复，主库提升由 PostgreSQL 或部署平台负责。

## 6. Promote a standby and reconnect / 提升备库并验证应用重连

Use a new disposable cluster prepared as above with all three business nodes online. Keep the reporting DSN unchanged. Before starting the application, include 15433 in the writer's password file and in the separate replication password file. The writer entry uses database `gbl_main` and the replication entry uses `replication`. Give the first read pool both standby addresses. pgx pairs hosts and ports in order.

使用上面步骤新建的隔离集群，确认三个业务节点在线，报表库配置不变。启动应用前，分别在应用密码文件和复制密码文件中补充 15433 端口对应的写账号和复制账号。前者使用库名 `gbl_main`，后者使用 `replication`。第一个读池填入两个备库地址，pgx 按顺序匹配主机和端口。

```powershell
$env:PG_PRIMARY_DSN = 'host=127.0.0.1,127.0.0.1 port=15432,15433 user=gbl_writer dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=primary'
$env:PG_REPLICA_1_DSN = 'host=127.0.0.1,127.0.0.1 port=15433,15434 user=gbl_reader dbname=gbl_main sslmode=disable connect_timeout=2 target_session_attrs=standby'
# Keep PG_REPLICA_2_DSN and PG_REPORTING_DSN. / 保留第二个读池和报表连接串。
gbl run -tags=postgres_demo . --gbl.profiles.active=postgres-cluster
```

1. Write Ada with `PUT /users/42/Ada`. Confirm it on **both** standbys and verify that `GET /postgres/route/primary` returns 15432. / 写入 Ada，在**两个备库**分别查询到该记录后，确认强制读主命中 15432。
2. In the setup directory, stop and isolate the old primary before [promoting the first standby](https://www.postgresql.org/docs/17/warm-standby-failover.html). The second command must run only after the first succeeds and the old primary cannot accept writes. / 在初始化目录停止并隔离旧主库。只有确认旧主库无法再接受写入，才执行第二条[提升命令](https://www.postgresql.org/docs/17/warm-standby-failover.html)。

```sh
pg_ctl -D main -m fast -w stop
pg_ctl -D standby1 -w promote
```

3. On 15434, use an administrator session to change `primary_conninfo` and reload. Replace the passfile path with the absolute path readable by the database process. Wait for a `streaming` row on 15433. / 在 15434 的管理员会话执行以下命令，替换为数据库进程可读的复制密码文件绝对路径，等待 15433 上出现 `streaming` 记录。

```sql
ALTER SYSTEM SET primary_conninfo = 'host=127.0.0.1 port=15433 user=gbl_stream application_name=replica2 passfile=/absolute/path/to/replication.pgpass sslmode=disable';
SELECT pg_reload_conf();
```

4. Leave GBL running. Compare the HTTP output with `PostgreSQL route resolved` logs. The probe logs the route, logical source, port and role. / 保持原应用运行。接口结果可与 `PostgreSQL route resolved` 日志中的路由、逻辑数据源、端口和角色交叉核对。

```sh
curl http://127.0.0.1:9841/postgres/route/primary
curl http://127.0.0.1:9841/postgres/route/transaction
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl -X PUT http://127.0.0.1:9841/users/43/Alan
curl http://127.0.0.1:9841/postgres/route/mapper
curl http://127.0.0.1:9841/postgres/route/sql
```

Both primary probes returned 15433. The transaction and insert reached 15434, and reporting still contained two records. pgx checks `target_session_attrs` when opening connections. A reader connected before promotion briefly kept using 15433. With the demo's `conn-max-lifetime: 30s`, both read paths converged on 15434 without terminating sessions or restarting GBL. The observed delay of about 29 seconds is specific to this run.

实测两个主库探针均返回 15433，事务改名和新增都复制到 15434，报表仍有两条记录。pgx 在建连时检查 `target_session_attrs`，原读连接短时间内仍可能命中已升主的 15433。示例将连接寿命限制为 30 秒，实测约 29 秒后两种读取都转到 15434，未手动断开会话或重启 GBL。实际耗时取决于连接年龄和负载。

Keep 15432 offline until it has been rebuilt or rewound to follow the new primary. Do not start two writable copies. PostgreSQL or your HA manager handles promotion. A failed in-flight write must be reconciled before retrying.

旧主库 15432 必须保持离线，直至重新构建或回退为跟随新主的备库，避免双主写入。提升由 PostgreSQL 或高可用平台负责。切换时结果不明确的写入，应先核对业务记录再重试。

## 7. Stop the demo / 停止演示

After promotion, skip the final command for the old primary because it is already stopped. Stop the application with Ctrl+C. From the local setup directory, stop only the instances you created. Skip the first two commands for a two-database setup. Remove temporary password files when finished.

完成提升演练后，旧主库已停止，跳过最后一条停机命令。用 Ctrl+C 停止应用，在本机初始化目录中只停止本次创建的实例。仅使用两个独立数据库时跳过前两条命令。完成后清理临时密码文件。

```sh
pg_ctl -D standby2 -m fast -w stop
pg_ctl -D standby1 -m fast -w stop
pg_ctl -D reports -m fast -w stop
pg_ctl -D main -m fast -w stop
```
