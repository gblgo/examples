# Apache Seata · AT, XA, TCC and Saga

Use the [Nacos and Seata example](nacos/README.md) to inspect registered instances and live configuration in the Nacos console while testing global transactions. The two-database example below uses static service addresses.

Apache Seata Server coordinates transactions across separate MySQL or PostgreSQL databases for orders and stock. The [order service](order-service/main.go) inserts an order with a parameterized `@Insert` inside `@GlobalTransactional`, then calls the stock service through `@Client`. The [stock service](stock-service/main.go) verifies the caller and `TX_XID` before deducting stock with a custom `@Update` inside `@Transactional`. Both services call only `gbl.Run()` in `main`.

## Choose a profile · 选择运行配置

Run these examples from the service directories using the matching GBL CLI. Start Seata Server on `127.0.0.1:8091` or edit each service's `seata.yaml`. Use separate test databases and keep credentials out of version control.

在各服务目录中使用同一版本的 GBL CLI。先启动 Seata Server，默认地址为 `127.0.0.1:8091`。使用独立的测试数据库，凭据通过环境变量注入。订单与库存服务必须选择同一行配置。

| Database / 数据库 | Mode / 模式 | Command in both services / 两端启动命令 | Tables / 建表 |
| --- | --- | --- | --- |
| MySQL | AT | `gbl run .` | `schema.sql` + [undo_log.sql](undo_log.sql) |
| PostgreSQL | AT | `gbl run . --gbl.profiles.active=postgres` | `schema-postgres.sql` + [undo_log-postgres.sql](undo_log-postgres.sql) |
| MySQL | XA | `gbl run . --gbl.profiles.active=xa` | `schema.sql` |
| PostgreSQL | XA | `gbl run . --gbl.profiles.active=postgres-xa` | `schema-postgres.sql` |

Use the [order schema](order-service/schema-postgres.sql) and [stock schema](stock-service/schema-postgres.sql) in their respective PostgreSQL databases. Set `GBL_DATASOURCE_DSN` to the matching pgx connection string, for example `postgres://app@127.0.0.1:5432/orders?sslmode=disable` for local development with credentials supplied separately. Set the same random `GBL_BUSINESS_BRANCH_TOKEN` (24+ characters) in both terminals. Start stock first. The SDK's PostgreSQL AT parser can reject GORM's quoted identifiers, so the example uses parameterized Mapper SQL. For PostgreSQL XA enable `max_prepared_transactions` and check `pg_prepared_xacts` after phase two. MySQL XA uses InnoDB and `XA RECOVER`.

PostgreSQL 分别执行[订单脚本](order-service/schema-postgres.sql)和[库存脚本](stock-service/schema-postgres.sql)，AT 还要在两个库执行回滚日志脚本。两端各自设置 `GBL_DATASOURCE_DSN`，使用相同的 `GBL_BUSINESS_BRANCH_TOKEN`（随机值至少 24 字符）。先启动库存，再启动订单。PostgreSQL AT 使用参数化 Mapper SQL，避开 SDK 对带双引号表名的限制。PostgreSQL XA 需开启 `max_prepared_transactions`。MySQL XA 使用 InnoDB。二阶段结束后检查是否存在遗留的预备事务。

## TCC and Saga · 业务预留与状态机补偿

Run `gbl run .` in [tcc-service](tcc-service/main.go) or [saga-service](saga-service/main.go). Both use in-memory business records and need no SQL schema. In TCC the CLI registers the action, and the TC decides between `Commit` and `Rollback`. In Saga the [state machine](saga-service/checkout.json) invokes `Reserve`, then `Pay`. A declined payment triggers `Release`.

在 [tcc-service](tcc-service/main.go) 或 [saga-service](saga-service/main.go) 目录运行 `gbl run .`。两者都用内存演示业务记录，无需建表。TCC 的 `@TCC` 注册预留动作，TC 根据全局结果通知确认或取消。Saga 的 [JSON 状态机](saga-service/checkout.json)编排预留和支付，在支付被拒后触发释放。

```sh
curl -i -X POST http://127.0.0.1:9833/tcc/1
curl -i -X POST http://127.0.0.1:9833/tcc/2
curl -i -X POST http://127.0.0.1:9834/saga/1
curl -i -X POST http://127.0.0.1:9834/saga/2
```

For fresh order numbers, odd values succeed (200) and even values simulate declined payment (409). Check the TCC prepare/confirm/cancel and Saga reserve/paid/release logs. With the SDK's default nonpersistent Saga store, a successful release can still leave status `UN` and compensation `FA`. The example checks the business record before returning 409. Use durable idempotent records in production. Validate recovery with a configured SDK store before enabling retries.

首次请求时奇数订单成功（200），偶数订单模拟支付失败（409）。核对 TCC 预留、确认、取消以及 Saga 预留、支付、释放日志。SDK 默认内存模式下，释放库存后仍可能返回 `UN/FA`。示例核对业务记录已释放才返回 409。生产环境需要持久化的幂等业务记录和 SDK 状态存储，并单独验证重启恢复。

### Persistent Saga and TC acknowledgements

The [Saga example](saga-service) includes a `persistent` profile. Apply `schema-mysql.sql` to a separate MySQL database, copy `saga-store.yaml.example` to a protected location, set `store_dsn` and point `GBL_CLOUD_SEATA_SAGA_CONFIG` to that copy. Run `gbl run . --gbl.profiles.active=persistent`. Use `transport.protocol: seata`, enable `store_enabled`, `tc_enabled` and `saga_branch_register_enable`, and set `"Persist": true` on the workflow. The SDK also loads a working-directory `config.yaml`, which can override these settings.

The v2.2.0 high-level `GlobalReport` is a stub. The adapter uses the official transaction template extension point, `GlobalReportRequest`, SDK codecs and the existing Getty connection. On a missing acknowledgement, check `errors.Is(err, seata.ErrOutcome)` and reconcile with the TC and business records. The persistent workflow explicitly routes `Catch → Release → Rejected` in JSON. A declined payment leaves the workflow at `FA` and the release task at `SU`. This avoids the incorrect `CompensationTrigger` status and coordinator retries observed with this version. The example persists workflow history while inventory remains in memory.

### 持久化 Saga 与 TC 应答

在 [Saga 示例](saga-service)中，`persistent` 配置使用独立 MySQL 库。执行 `schema-mysql.sql`，复制 `saga-store.yaml.example` 到受保护的位置，填写 `store_dsn`，将 `GBL_CLOUD_SEATA_SAGA_CONFIG` 指向副本，再运行 `gbl run . --gbl.profiles.active=persistent`。使用 SDK 的 `transport.protocol: seata`，启用 `store_enabled`、`tc_enabled` 和 `saga_branch_register_enable`，状态机根节点设置 `"Persist": true`。避免工作目录中额外的 `config.yaml` 覆盖 SDK 设置。

Seata Go v2.2.0 的高层 `GlobalReport` 尚未实现。适配器通过官方事务模板扩展点，使用 SDK 的 `GlobalReportRequest`、编解码器和现有 Getty 连接报告结果。未收到成功应答时检查 `errors.Is(err, seata.ErrOutcome)`，核对 TC 与业务记录。持久化示例在 JSON 中显式声明 `Catch → Release → Rejected`，支付被拒时流程为 `FA`，释放步骤为 `SU`。这是为了避免此版本 `CompensationTrigger` 的状态误判和 TC 重试。状态机历史入库，示例库存仍是进程内数据。

```sql
SELECT business_key, status, compensation_status FROM seata_state_machine_inst;
SELECT machine_inst_id, name, status FROM seata_state_inst ORDER BY gmt_started;
```

## SQL verification · 数据库验收

With fresh data, the three requests below should return 200, 409 and 409 in all four SQL profiles. Local verification used Seata Server 2.6.0, Seata Go v2.2.0, MySQL 8.0.46 and PostgreSQL 17.7. The final state was one order, eight units available, and no pending undo records or prepared transactions.

四组配置都用新建的测试库执行下面三个请求。实测成功、库存不足和重复下单分别返回 200、409、409。二阶段结束后仅保留订单 1，库存剩 8，两个 AT 回滚日志表均为空，XA 无遗留预备事务。

The examples set `gbl.server.write-timeout: 45s` to allow for delayed coordinator replies and SDK retries. After a disconnect or an uncertain outcome, reconcile the original order with the TC before retrying.

示例设置 `gbl.server.write-timeout: 45s`，为 SDK 等待协调器应答和重试留出时间。HTTP 断开或事务结果未确认时，先核对原订单和 TC 状态，避免重复扣款。

## MySQL AT walkthrough · MySQL AT 操作步骤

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

The [acceptance test](acceptance/seata_test.go) requires dedicated local MySQL and Seata Server instances. The test account needs permission to create and drop temporary databases prefixed with `gblseata` and work with their tables. The test only drops the two randomly named databases it successfully creates. It uses a proxy to simulate a lost acknowledgment and forcibly stops the order process it started. Keep it isolated from business environments.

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

## Raft failover · Raft 主节点切换

1. Deploy [three Seata Raft nodes](https://seata.apache.org/docs/ops/deploy-server-raft/) and NamingServer. The example uses Seata Server 2.6.0, Seata Go v2.2.0 and two fresh MySQL 8 databases prepared as above. Keep the branch token and the two DSNs.
2. Edit protected copies of [order-service/seata-cluster.yaml](order-service/seata-cluster.yaml) and [stock-service/seata-cluster.yaml](stock-service/seata-cluster.yaml). Set the three metadata endpoints, group mapping and NamingServer login details. Do not commit credentials. The SDK uses the TC metadata ports, not Raft peer ports.
3. Start both services using the command below. For mounted files, point `GBL_CLOUD_SEATA_CONFIG` at the correct copy in each terminal.

1. 部署[三个同组的 Seata Raft 节点](https://seata.apache.org/zh-cn/docs/ops/deploy-server-raft/)和 NamingServer。示例使用 Seata Server 2.6.0、Seata Go v2.2.0 和按上文准备的两个全新 MySQL 8 数据库。保留分支令牌和两份连接串。
2. 为订单和库存服务分别准备受保护的 `seata-cluster.yaml` 副本，填写三个元数据地址、组映射和 NamingServer 登录信息。客户端使用 TC 元数据端口。Raft 节点间通信端口只在服务端设置。不要提交真实凭据。
3. 分别在两个服务目录执行以下命令。如果使用挂载文件，在对应终端中通过 `GBL_CLOUD_SEATA_CONFIG` 指定文件路径。

```bash
gbl run . --gbl.profiles.active=cluster
```

| Step · 步骤 | Order · 请求 | HTTP | Orders · 保留订单 | Stock · 库存 |
| --- | --- | --- | --- | --- |
| Commit · 提交 | `POST /orders/1/2` | 200 | 1 | 8 |
| Rollback · 回滚 | `POST /orders/2/9` | 409 | 1 | 8 |
| Stop the leader and wait for both registration logs · 停掉主节点，等两个服务完成登记 | — | — | 1 | 8 |
| Commit · 提交 | `POST /orders/3/3` | 200 | 1, 3 | 5 |
| Rollback · 回滚 | `POST /orders/4/8` | 409 | 1, 3 | 5 |

These results were observed with port 9831 remapped locally. After each pair, both `undo_log` tables drained. Wait for `Branch resources registered after a Raft leader change` on both services. A 503 during election can mean an unconfirmed outcome. Check the transaction and both tables before retrying.

上表为本地映射 9831 端口后的实测结果，每轮结束后两个库的 `undo_log` 均已清空。主节点切换后，等待两个服务都出现 `Branch resources registered after a Raft leader change`。选举期间返回 503 时事务结果可能尚未确定，重试前先核对事务和两张业务表。
