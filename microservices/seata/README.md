# Apache Seata · AT, XA, TCC and Saga

Use the [Nacos and Seata example](nacos/README.md) to inspect registered instances and live configuration in the Nacos console while testing global transactions. The two-database example below uses static service addresses.

Apache Seata Server coordinates transactions across separate MySQL or PostgreSQL databases for orders and stock. The [order service](order-service/main.go) inserts an order with a parameterized `@Insert` inside `@GlobalTransactional`, then calls the stock service through `@Client`. The [stock service](stock-service/main.go) verifies the caller and `TX_XID` before deducting stock with a custom `@Update` inside `@Transactional`. Both services call only `gbl.Run()` in `main`.

## Choose a profile

Run these examples from the service directories using the matching GBL CLI. Start Seata Server on `127.0.0.1:8091` or edit each service's `seata.yaml`. Use separate test databases and keep credentials out of version control.

| Database | Mode | Command in both services | Tables |
| --- | --- | --- | --- |
| MySQL | AT | `gbl run .` | `schema.sql` + [undo_log.sql](undo_log.sql) |
| PostgreSQL | AT | `gbl run . --gbl.profiles.active=postgres` | `schema-postgres.sql` + [undo_log-postgres.sql](undo_log-postgres.sql) |
| MySQL | XA | `gbl run . --gbl.profiles.active=xa` | `schema.sql` |
| PostgreSQL | XA | `gbl run . --gbl.profiles.active=postgres-xa` | `schema-postgres.sql` |

Use the [order schema](order-service/schema-postgres.sql) and [stock schema](stock-service/schema-postgres.sql) in their respective PostgreSQL databases. Set `GBL_DATASOURCE_DSN` to the matching pgx connection string, for example `postgres://app@127.0.0.1:5432/orders?sslmode=disable` for local development with credentials supplied separately. Set the same random `GBL_BUSINESS_BRANCH_TOKEN` (24+ characters) in both terminals. Start stock first. The SDK's PostgreSQL AT parser can reject GORM's quoted identifiers, so the example uses parameterized Mapper SQL. For PostgreSQL XA enable `max_prepared_transactions` and check `pg_prepared_xacts` after phase two. MySQL XA uses InnoDB and `XA RECOVER`.

## TCC and Saga

Run `gbl run .` in [tcc-service](tcc-service/main.go) or [saga-service](saga-service/main.go). Both use in-memory business records and need no SQL schema. In TCC the CLI registers the action marked with `@TCC`, and the TC decides between `Commit` and `Rollback`. In Saga the [state machine](saga-service/checkout.json) invokes `Reserve`, then `Pay`. A declined payment triggers `Release`.

```sh
curl -i -X POST http://127.0.0.1:9833/tcc/1
curl -i -X POST http://127.0.0.1:9833/tcc/2
curl -i -X POST http://127.0.0.1:9834/saga/1
curl -i -X POST http://127.0.0.1:9834/saga/2
```

For fresh order numbers, odd values succeed (200) and even values simulate declined payment (409). Check the TCC prepare/confirm/cancel and Saga reserve/paid/release logs. With the SDK's default nonpersistent Saga store, a successful release can still leave status `UN` and compensation `FA`. The example checks the business record before returning 409. Use durable idempotent records in production. Validate recovery with a configured SDK store before enabling retries.

### Persistent Saga and TC acknowledgements

The [Saga example](saga-service) includes a `persistent` profile. Apply `schema-mysql.sql` to a separate MySQL database, copy `saga-store.yaml.example` to a protected location, set `store_dsn` and point `GBL_CLOUD_SEATA_SAGA_CONFIG` to that copy. Run `gbl run . --gbl.profiles.active=persistent`. Use `transport.protocol: seata`, enable `store_enabled`, `tc_enabled` and `saga_branch_register_enable`, and set `"Persist": true` on the workflow. The SDK also loads a working-directory `config.yaml`, which can override these settings.

The v2.2.0 high-level `GlobalReport` is a stub. The adapter uses the official transaction template extension point, `GlobalReportRequest`, SDK codecs and the existing Getty connection. On a missing acknowledgement, check `errors.Is(err, seata.ErrOutcome)` and reconcile with the TC and business records. The persistent workflow explicitly routes `Catch → Release → Rejected` in JSON. A declined payment leaves the workflow at `FA` and the release task at `SU`. This avoids the incorrect `CompensationTrigger` status and coordinator retries observed with this version. The example persists workflow history while inventory remains in memory.

```sql
SELECT business_key, status, compensation_status FROM seata_state_machine_inst;
SELECT machine_inst_id, name, status FROM seata_state_inst ORDER BY gmt_started;
```

## SQL verification

With fresh data, the three requests below should return 200, 409 and 409 in all four SQL profiles. Local verification used Seata Server 2.6.0, Seata Go v2.2.0, MySQL 8.0.46 and PostgreSQL 17.7. The final state was one order, eight units available, and no pending undo records or prepared transactions.

The examples set `gbl.server.write-timeout: 45s` to allow for delayed coordinator replies and SDK retries. After a disconnect or an uncertain outcome, reconcile the original order with the TC before retrying.

## MySQL AT walkthrough

1. Start [Apache Seata Server](https://seata.apache.org/download/seata-server/) and MySQL 8. Check the transaction group, cluster and transaction coordinator (TC) address in both `seata.yaml` files. The default TC address is `127.0.0.1:8091`.
2. Create a separate empty database for each service. Run [undo_log.sql](undo_log.sql) in both databases. Apply the [order schema](order-service/schema.sql) to the order database and the [stock schema](stock-service/schema.sql) to the stock database. Initial stock is 10.
3. Set `GBL_BUSINESS_BRANCH_TOKEN` to the same random string of at least 24 characters in both terminals. Set `GBL_DATASOURCE_DSN` separately in each terminal. For example, the order service can use `user:password@tcp(127.0.0.1:3306)/orders?parseTime=true&timeout=3s`. Substitute the stock service's own account and database name in its terminal. SDK resource IDs may contain plaintext passwords. Use isolated test accounts and protect client and TC logs.
4. With the matching workspace CLI, run `gbl run .` in `stock-service` first, then run the same command in `order-service`. Use this plaintext HTTP example only in an isolated development environment.

```sh
curl -i -X POST http://127.0.0.1:9831/orders/1/2
curl -i -X POST http://127.0.0.1:9831/orders/2/9
curl -i -X POST http://127.0.0.1:9831/orders/1/2
```

The first order returns 200. The second exceeds available stock, and the third repeats an order identifier. Both return 409. Once the second phase finishes, the order database contains only order 1 and the stock database has 8 units left. The order table's primary key prevents duplicates and the API reports a conflict. If the outcome is uncertain, check the original order before retrying.

## Reproduce the integration test

These commands require local test files. For a fresh checkout, follow the MySQL AT walkthrough above.

The acceptance test requires dedicated local MySQL and Seata Server instances. The test account needs permission to create and drop temporary databases prefixed with `gblseata` and work with their tables. The test only drops the two randomly named databases it successfully creates. It uses a proxy to simulate a lost acknowledgment and forcibly stops the order process it started. Keep it isolated from business environments.

Run the following PowerShell commands in this directory. Replace the placeholders with credentials for the dedicated test account. Each service runs in its own temporary directory. The test supplies ports, service credentials and database names.

```powershell
$bin = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $bin | Out-Null
foreach ($service in 'stock-service','order-service') {
    Push-Location $service
    try { gbl build -tags=gbl_acceptance -o "$bin/$service.exe" . } finally { Pop-Location }
}
$env:GBL_SEATA_BIN = $bin
$env:GBL_SEATA_TEST_PANIC = '1'
$env:GBL_SEATA_TC = '127.0.0.1:8091'
$env:GBL_SEATA_TEST_DSN = 'user:password@tcp(127.0.0.1:3306)/?parseTime=true&timeout=3s'
go test -v -count=1 -timeout 100s ./acceptance
```

The following scenarios were verified on Windows amd64 with Go 1.27.5, Seata Go v2.2.0, Seata Server 2.6.0 with file storage, JDK 17 and MySQL 8.0.46.

| Scenario | Observed result |
| --- | --- |
| Successful commit | Both `undo_log` tables recorded the same XID issued by the TC. After commit, one order remained and stock was 8. |
| Insufficient stock | The order insert rolled back. |
| Proxy returned 503 after both local commits | Both databases returned to their state before the failure. |
| Duplicate order identifier | The order service made no additional call to the stock service. |
| A mapper without an error result hit a duplicate key after both writes | Both databases rolled back. The outer handler caught the original MySQL 1062 error. This fault injection route is only available in test binaries built with the `gbl_acceptance` tag. |
| The order service crashed after both local commits but before the global decision | After the order service restarted and the TC timed out, both branches rolled back. The order count fell from 2 to 1 and stock returned from 4 to 8. |

The test used one TC and two databases on the same MySQL instance. It did not cover TC high availability, cross-host failures or message delivery consistency. See the [Seata adapter guide](https://github.com/lutme/cloud-alibaba/blob/main/seata/README.md).

## Raft failover

### Check all three members before starting clients

Run [verify-raft.ps1](verify-raft.ps1) from this directory in PowerShell 7 after the three TC processes start and **before** starting the Go services. Use the same control addresses advertised by the cluster. This sample reads the official APIs only on loopback and never prints the token. Remote clusters should use an authenticated management endpoint.

```powershell
$credential = Get-Credential -Message 'Local Seata NamingServer'
./verify-raft.ps1 -Credential $credential -NamingServer 'http://127.0.0.1:18081' -Coordinators @('127.0.0.2:18091','127.0.0.2:18092','127.0.0.2:18093')
```

The command uses the local drill addresses. The three TCs advertised `-h 127.0.0.2` on ports 18091–18093 and used 19091–19093 for Raft peers. NamingServer listened on 127.0.0.1:18081. Adjust the addresses in the private SDK files and the check together.

The check signs in to NamingServer and reads `GET /metadata/v1/cluster?group=default` on each TC. Wait for `Raft metadata ready`. The three views must agree on the term, leader and all three distinct control endpoints. A listening socket or one elected leader alone is insufficient. In a cold-start trial, stopping the only node in the first metadata snapshot left Seata Go v2.2.0 polling the old address. Wait for complete membership before starting clients. If a client is already stuck, first reconcile any uncertain business outcome, then restart the affected client after the check passes.

### MySQL AT

1. Deploy [three Seata Raft nodes](https://seata.apache.org/docs/ops/deploy-server-raft/) and NamingServer. The example uses Seata Server 2.6.0, Seata Go v2.2.0 and two fresh MySQL 8 databases prepared as above. Keep the branch token and the two DSNs.
2. Edit protected copies of [order-service/seata-cluster.yaml](order-service/seata-cluster.yaml) and [stock-service/seata-cluster.yaml](stock-service/seata-cluster.yaml). Set the three metadata endpoints, group mapping and NamingServer login details. Do not commit credentials. The SDK uses the TC metadata ports, not Raft peer ports.
3. Start both services using the command below. For mounted files, point `GBL_CLOUD_SEATA_CONFIG` at the correct copy in each terminal.

```bash
gbl run . --gbl.profiles.active=cluster
```

| Step | Order | HTTP | Orders | Stock |
| --- | --- | --- | --- | --- |
| Commit | `POST /orders/1/2` | 200 | 1 | 8 |
| Rollback | `POST /orders/2/9` | 409 | 1 | 8 |
| Stop the leader and wait for both registration logs | — | — | 1 | 8 |
| Commit | `POST /orders/3/3` | 200 | 1, 3 | 5 |
| Rollback | `POST /orders/4/8` | 409 | 1, 3 | 5 |

These results were observed with port 9831 remapped locally. After each pair, both `undo_log` tables drained. Wait for `Branch resources registered after a Raft leader change` on both services. A 503 during election can mean an unconfirmed outcome. Check the transaction and both tables before retrying.

### Other modes on the same Raft group

Use three independent TC processes and one NamingServer. The local exercise used Seata 2.6.0, Seata Go v2.2.0, Java 17 for the TCs and Java 25 for NamingServer. Each TC had its own directory, server port and Raft port. For several TCs on one host set `-Dserver.raftPort` individually to match the corresponding entry in `seata.server.raft.server-addr`. Use the TC metadata ports in the Go configuration. Keep one shared Raft group.

Prepare a protected copy for each service using its [order](order-service/seata-cluster.yaml), [stock](stock-service/seata-cluster.yaml), [TCC](tcc-service/seata-cluster.yaml) or [Saga](saga-service/seata-cluster.yaml) template. Set the endpoints and NamingServer credentials. In each terminal set `GBL_CLOUD_SEATA_CONFIG` to that service's absolute file path. This leaves the Boot profile free to select the transaction mode. For persistent Saga also set `GBL_CLOUD_SEATA_SAGA_CONFIG` as described above.

| Mode | Command in each service directory | Before → after |
| --- | --- | --- |
| PostgreSQL AT | `gbl run . --gbl.profiles.active=postgres` | Two empty undo logs |
| PostgreSQL XA | `gbl run . --gbl.profiles.active=postgres-xa` | No entries in `pg_prepared_xacts` |
| MySQL XA | `gbl run . --gbl.profiles.active=xa` | `XA RECOVER` empty |
| TCC | `gbl run .` | Confirm 1 and 3, cancel 2 and 4 |
| Saga | `gbl run . --gbl.profiles.active=persistent` | Pay 1 and 3, release 2 and 4 |

Run one SQL pair at a time on the default ports or assign separate ports, stock client addresses, application identifiers and fresh databases to each pair. Start stock before orders. Each pair starts with ten items. Verify `Using Seata Raft discovery` at startup. For each mode, complete the first pair of requests, stop the current TC leader, confirm a higher term and a new leader, then wait for resource registration logs before the second pair.

```sh
# Before stopping the leader
curl -X POST http://127.0.0.1:9831/orders/1/2
curl -X POST http://127.0.0.1:9831/orders/2/9
curl -X POST http://127.0.0.1:9833/tcc/1
curl -X POST http://127.0.0.1:9833/tcc/2
curl -X POST http://127.0.0.1:9834/saga/1
curl -X POST http://127.0.0.1:9834/saga/2
# After election and resource registration
curl -X POST http://127.0.0.1:9831/orders/3/3
curl -X POST http://127.0.0.1:9831/orders/4/9
curl -X POST http://127.0.0.1:9833/tcc/3
curl -X POST http://127.0.0.1:9833/tcc/4
curl -X POST http://127.0.0.1:9834/saga/3
curl -X POST http://127.0.0.1:9834/saga/4
```

All eight application processes re-registered without a restart. Each SQL pair returned 200, 409, 200, 409 and retained only orders 1 and 3, with stock 5. Check `TCC confirm` and `TCC cancel` for callback outcomes. For Saga, compare `Saga release` and `Saga report acknowledged by TC` with the state history queries above. A declined payment ends in `FA` and the explicit release can succeed with a NULL `compensation_status`. Do not infer the business result from that column alone.

### Second election and XA rollback check

Bring back the first leader with its original data. Run the membership check again and confirm it rejoined as a follower. Stop the current leader, wait for a higher term and a new registration message from each service. Continue with the same databases and processes. Run the SQL requests once for each pair, then run the XA sequence only for the two XA pairs.

```sh
# After the second election
curl -X POST http://127.0.0.1:9831/orders/5/1
curl -X POST http://127.0.0.1:9831/orders/6/9
curl -X POST http://127.0.0.1:9833/tcc/5
curl -X POST http://127.0.0.1:9833/tcc/6
curl -X POST http://127.0.0.1:9834/saga/5
curl -X POST http://127.0.0.1:9834/saga/6

# XA only. Expect four 409 responses, then 200.
for id in 7 8 9 10; do curl -i -X POST "http://127.0.0.1:9831/orders/$id/9"; done
curl -i -X POST http://127.0.0.1:9831/orders/11/1
```

| Check | Result |
| --- | --- |
| PostgreSQL AT, MySQL XA, PostgreSQL XA | Only 1, 3, 5 persisted, stock 4 |
| TCC | Confirm 5, cancel 6 |
| Persistent Saga | Pay 5 and release 6 both `SU`, six TC acknowledgements in total |
| XA after order 11 | Orders 1, 3, 5, 11 with stock 3. Both `XA RECOVER` and `pg_prepared_xacts` empty |

Seata Go v2.2.0 can retain a rollback flag when an XA connection is reused. In the MySQL drill, repeated rollbacks left a branch `ACTIVE` and the next order returned 503. For `mode: xa`, GBL retires each connection on return to the shared default primary pool or standalone Seata pool. This overrides the idle count and lifetime for that pool and adds connection setup cost. The open connection limit still applies. A checked-out transaction keeps its connection. Replicas, named sources and other modes retain their pool settings.

## Interrupt an active transaction

Use disposable databases with stock 10. Repeat separately for MySQL AT, PostgreSQL AT and the two XA profiles. In the local exercise an HTTP relay held the successful stock reply before the order service could decide the transaction. The client timeout was raised to 50 seconds while the global timeout stayed at 15 seconds. Confirm phase one in the databases before stopping a process.

| Request | Action | Observed result |
| --- | --- | --- |
| `POST /orders/1/2` | Commit normally | 200, stock 8 |
| `POST /orders/2/1` | Stop the TC leader after phase one and release the response after re-registration | 503, then rollback confirmed |
| `POST /orders/3/1` | Restore the first TC, check all three members, stop both services after phase one and stop the new leader | The request disconnected. Two branches remained pending until restart |
| `POST /orders/4/1` and `POST /orders/5/99` | Restart the services against the same databases, verify cleanup and send new requests | 200, 409. Orders 1 and 4, stock 7 |

For AT, check the same XID in each `undo_log` before failure. For XA, check two prepared branches with `XA RECOVER` or `pg_prepared_xacts`. After recovery all four scenarios had no remaining entries. HTTP 503 or a disconnect alone cannot tell you whether to retry an order.

### Restart while one TC is offline

Seata Go v2.2.0 can pick an unavailable seed on cold start. Use the full membership check by default. When an operator has confirmed one specific outage, pass that endpoint explicitly. The two remaining views must agree on term and leader. The script reads metadata and prints client addresses without editing any configuration.

```powershell
# Replace the offline endpoint with the actual stopped TC.
./verify-raft.ps1 -Credential $credential -NamingServer 'http://127.0.0.1:18081' -Coordinators @('127.0.0.2:18091','127.0.0.2:18092','127.0.0.2:18093') -OfflineCoordinator '127.0.0.2:18092'
```

Set `seata.registry.raft.server-addr` in the private **client** file to the two verified endpoints before restarting. Leave server membership intact. Restore the three client addresses after the full membership check succeeds. Preserve application identifiers, transaction groups and databases throughout recovery.

### Restart results for TCC and Saga

The TCC and Saga demos keep business reservations in memory. This separate crash drill used durable MySQL reservation records and the SDK's MySQL Saga store. TCC received the cancellation callback after restart and released the original reservation. Reloading a completed Saga via `ForwardSaga` preserved its two step records without repeating the demo payment.

| Crash point | Outcome with Seata Go v2.2.0 |
| --- | --- |
| After TCC Try, before the global decision | The restarted process received Cancel and changed the matching branch from `held` to `released` |
| Saga stopped before payment completed | `Reserve=SU`, `Pay=RU`, `is_running=1`. The reservation remained `held` after 60 seconds. The local recovery probe returned 503 when `CompensateSaga` was called |

**Interrupted Saga compensation did not pass with Seata Go v2.2.0.** The process stopped after `Reserve` succeeded, with `Pay` running. After 60 seconds of SDK retries, explicit compensation still returned a recovery conflict. The workflow stayed at `RU` and the reservation remained held. Reconcile the payment provider, reservation, state history and TC before intervening. Never replay a payment solely because a call failed or clear a recovery lock by hand.
