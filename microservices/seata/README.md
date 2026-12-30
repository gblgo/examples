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

## Raft failover · Raft 主节点切换

### Check all three members before starting clients · 启动前核对三个成员

Run [verify-raft.ps1](verify-raft.ps1) from this directory in PowerShell 7 after the three TC processes start and **before** starting the Go services. Use the same control addresses advertised by the cluster. This sample reads the official APIs only on loopback and never prints the token. Remote clusters should use an authenticated management endpoint.

三个 TC 启动后，**在启动 Go 客户端之前**，进入本目录用 PowerShell 7 运行 [verify-raft.ps1](verify-raft.ps1)。请填写 TC 实际上报的控制端口。该示例只访问回环地址的官方接口，不打印令牌。远程集群请使用经认证的管理入口。

```powershell
$credential = Get-Credential -Message 'Local Seata NamingServer'
./verify-raft.ps1 -Credential $credential -NamingServer 'http://127.0.0.1:18081' -Coordinators @('127.0.0.2:18091','127.0.0.2:18092','127.0.0.2:18093')
```

The command uses the local drill addresses. The three TCs advertised `-h 127.0.0.2` on ports 18091–18093 and used 19091–19093 for Raft peers. NamingServer listened on 127.0.0.1:18081. Adjust the addresses in the private SDK files and the check together.

上面的命令使用本次联调地址。三个 TC 通过 `-h 127.0.0.2` 上报 18091 至 18093 端口，Raft 节点间通信使用 19091 至 19093。NamingServer 监听 127.0.0.1:18081。请同步调整私有 SDK 配置和检查命令中的地址。

The check signs in to NamingServer and reads `GET /metadata/v1/cluster?group=default` on each TC. Wait for `Raft metadata ready`. The three views must agree on the term, leader and all three distinct control endpoints. A listening socket or one elected leader alone is insufficient. In a cold-start trial, stopping the only node in the first metadata snapshot left Seata Go v2.2.0 polling the old address. Wait for complete membership before starting clients. If a client is already stuck, first reconcile any uncertain business outcome, then restart the affected client after the check passes.

脚本登录 NamingServer，分别查询各 TC 的 `GET /metadata/v1/cluster?group=default`。等到 `Raft metadata ready`，核对任期、主节点和去重后的三个控制端点。仅端口可达或已有主节点都不足以证明成员已报齐。冷启动实测中，首份元数据只包含主节点时就将其停掉，Seata Go v2.2.0 会持续查询旧地址。请等成员完整后再启动客户端。若已有客户端停留在旧地址，先核对结果不明确的事务，检查通过后重启受影响的客户端。

### MySQL AT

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

### Other modes on the same Raft group · 其他模式切主验收

Use three independent TC processes and one NamingServer. The local exercise used Seata 2.6.0, Seata Go v2.2.0, Java 17 for the TCs and Java 25 for NamingServer. Each TC had its own directory, server port and Raft port. For several TCs on one host set `-Dserver.raftPort` individually to match the corresponding entry in `seata.server.raft.server-addr`. Use the TC metadata ports in the Go configuration. Keep one shared Raft group.

本机联调使用三个独立 TC 进程和一个 NamingServer。版本为 Seata 2.6.0、Seata Go v2.2.0，TC 使用 Java 17，NamingServer 使用 Java 25。每个 TC 有独立的数据目录、服务端口和 Raft 端口。同机部署时逐个设置 `-Dserver.raftPort`，对应 `seata.server.raft.server-addr` 中各自的地址。Go 端连接 TC 元数据端口，所有服务映射到同一 Raft 组。

Prepare a protected copy for each service using its [order](order-service/seata-cluster.yaml), [stock](stock-service/seata-cluster.yaml), [TCC](tcc-service/seata-cluster.yaml) or [Saga](saga-service/seata-cluster.yaml) template. Set the endpoints and NamingServer credentials. In each terminal set `GBL_CLOUD_SEATA_CONFIG` to that service's absolute file path. This leaves the Boot profile free to select the transaction mode. For persistent Saga also set `GBL_CLOUD_SEATA_SAGA_CONFIG` as described above.

分别从[订单](order-service/seata-cluster.yaml)、[库存](stock-service/seata-cluster.yaml)、[TCC](tcc-service/seata-cluster.yaml)、[Saga](saga-service/seata-cluster.yaml) 模板创建私有副本，填写节点及 NamingServer 凭据。各服务终端用 `GBL_CLOUD_SEATA_CONFIG` 指向自己的绝对路径，运行配置用于选择事务模式。持久化 Saga 还要按上文设置 `GBL_CLOUD_SEATA_SAGA_CONFIG`。

| Mode / 模式 | Command in each service directory / 服务目录启动命令 | Before → after / 切主前后 |
| --- | --- | --- |
| PostgreSQL AT | `gbl run . --gbl.profiles.active=postgres` | Two empty undo logs / 两库撤销日志清空 |
| PostgreSQL XA | `gbl run . --gbl.profiles.active=postgres-xa` | No entries in `pg_prepared_xacts` / 无遗留预备事务 |
| MySQL XA | `gbl run . --gbl.profiles.active=xa` | `XA RECOVER` empty / 无遗留分支 |
| TCC | `gbl run .` | Confirm 1 and 3, cancel 2 and 4 / 1、3 确认，2、4 取消 |
| Saga | `gbl run . --gbl.profiles.active=persistent` | Pay 1 and 3, release 2 and 4 / 1、3 支付，2、4 释放 |

Run one SQL pair at a time on the default ports or assign separate ports, stock client addresses, application identifiers and fresh databases to each pair. Start stock before orders. Each pair starts with ten items. Verify `Using Seata Raft discovery` at startup. For each mode, complete the first pair of requests, stop the current TC leader, confirm a higher term and a new leader, then wait for resource registration logs before the second pair.

SQL 双服务可以按默认端口逐组运行。若并行运行，每组需独立端口、库存调用地址、应用标识和空数据库，先启动库存再启动订单，初始库存均为 10。启动时核对 `Using Seata Raft discovery`。每个模式完成前两次请求后，停掉当前 TC 主节点，确认任期递增且新主已就绪。等待资源重新登记日志，再发后两次请求。

```sh
# Before stopping the leader / 停主前
curl -X POST http://127.0.0.1:9831/orders/1/2
curl -X POST http://127.0.0.1:9831/orders/2/9
curl -X POST http://127.0.0.1:9833/tcc/1
curl -X POST http://127.0.0.1:9833/tcc/2
curl -X POST http://127.0.0.1:9834/saga/1
curl -X POST http://127.0.0.1:9834/saga/2
# After election and resource registration / 新主选出并完成资源登记后
curl -X POST http://127.0.0.1:9831/orders/3/3
curl -X POST http://127.0.0.1:9831/orders/4/9
curl -X POST http://127.0.0.1:9833/tcc/3
curl -X POST http://127.0.0.1:9833/tcc/4
curl -X POST http://127.0.0.1:9834/saga/3
curl -X POST http://127.0.0.1:9834/saga/4
```

All eight application processes re-registered without a restart. Each SQL pair returned 200, 409, 200, 409 and retained only orders 1 and 3, with stock 5. Check `TCC confirm` and `TCC cancel` for callback outcomes. For Saga, compare `Saga release` and `Saga report acknowledged by TC` with the state history queries above. A declined payment ends in `FA` and the explicit release can succeed with a NULL `compensation_status`. Do not infer the business result from that column alone.

八个应用进程均未重启，全部完成重新登记。每组 SQL 请求依次返回 200、409、200、409，最终只保留订单 1 和 3，库存为 5。通过 `TCC confirm` 和 `TCC cancel` 核对回调。Saga 对照上文状态历史查询、`Saga release` 和 `Saga report acknowledged by TC` 日志。拒付流程最终是 `FA`，显式释放成功时 `compensation_status` 也可能为空，单看这一列无法判断业务结果。

### Second election and XA rollback check · 第二次切主与 XA 连续回滚

Bring back the first leader with its original data. Run the membership check again and confirm it rejoined as a follower. Stop the current leader, wait for a higher term and a new registration message from each service. Continue with the same databases and processes. Run the SQL requests once for each pair, then run the XA sequence only for the two XA pairs.

使用原数据目录重启第一任主节点，再次执行成员检查，确认它以跟随节点身份加入。停掉当前主节点，等待任期递增且每个业务服务再次记录资源登记成功。沿用原进程和数据库，三组 SQL 服务分别执行下面的订单请求，最后的连续回滚仅对两组 XA 执行。

```sh
# After the second election / 第二次切主后
curl -X POST http://127.0.0.1:9831/orders/5/1
curl -X POST http://127.0.0.1:9831/orders/6/9
curl -X POST http://127.0.0.1:9833/tcc/5
curl -X POST http://127.0.0.1:9833/tcc/6
curl -X POST http://127.0.0.1:9834/saga/5
curl -X POST http://127.0.0.1:9834/saga/6

# XA only. Expect four 409 responses, then 200.
# 仅 XA。预期连续四次 409，最后返回 200。
for id in 7 8 9 10; do curl -i -X POST "http://127.0.0.1:9831/orders/$id/9"; done
curl -i -X POST http://127.0.0.1:9831/orders/11/1
```

| Check / 检查 | Result / 实测结果 |
| --- | --- |
| PostgreSQL AT, MySQL XA, PostgreSQL XA | Only 1, 3, 5 persisted, stock 4 / 仅保留订单 1、3、5，库存 4 |
| TCC | Confirm 5, cancel 6 / 5 确认，6 取消 |
| Persistent Saga / 持久化 Saga | Pay 5 and release 6 both `SU`, six TC acknowledgements in total / 5 支付成功，6 释放成功，累计收到六次 TC 确认 |
| XA after order 11 / XA 提交订单 11 后 | Orders 1, 3, 5, 11 with stock 3. Both `XA RECOVER` and `pg_prepared_xacts` empty / 订单 1、3、5、11，库存 3，两个数据库均未遗留预备事务 |

Seata Go v2.2.0 can retain a rollback flag when an XA connection is reused. In the MySQL drill, repeated rollbacks left a branch `ACTIVE` and the next order returned 503. For `mode: xa`, GBL retires each connection on return to the shared default primary pool or standalone Seata pool. This overrides the idle count and lifetime for that pool and adds connection setup cost. The open connection limit still applies. A checked-out transaction keeps its connection. Replicas, named sources and other modes retain their pool settings.

Seata Go v2.2.0 复用 XA 连接时可能保留上一次的回滚标记。MySQL 实测连续回滚后分支仍为 `ACTIVE`，下一笔订单返回 503。配置 `mode: xa` 时，GBL 在连接归还时关闭它，范围仅限共享数据源的默认主库或 Seata 独立连接池。此策略覆盖该池的空闲连接数和连接寿命设置，增加建连开销。最大连接数仍生效，已借出的事务连接不会被中断。读库、命名数据源和其他模式保留原池配置。

## Interrupt an active transaction · 事务中途切主与进程重启

Use disposable databases with stock 10. Repeat separately for MySQL AT, PostgreSQL AT and the two XA profiles. In the local exercise an HTTP relay held the successful stock reply before the order service could decide the transaction. The client timeout was raised to 50 seconds while the global timeout stayed at 15 seconds. Confirm phase one in the databases before stopping a process.

使用全新的测试库，初始库存 10，分别运行 MySQL 和 PostgreSQL 的 AT、XA 示例。本次联调用临时 HTTP 代理暂扣库存服务的成功响应，使订单服务尚未发起全局决策。客户端超时设为 50 秒，全局事务仍为 15 秒。停机前先核对两库第一阶段状态。

| Request / 请求 | Action / 操作 | Observed result / 实测 |
| --- | --- | --- |
| `POST /orders/1/2` | Commit normally / 正常提交 | 200, stock / 库存 8 |
| `POST /orders/2/1` | Stop the TC leader after phase one and release the response after re-registration / 两分支完成第一阶段后停主，资源重新登记后放行响应 | 503, then rollback confirmed / 结果待确认，事后核对已回滚 |
| `POST /orders/3/1` | Restore the first TC, check all three members, stop both services after phase one and stop the new leader / 恢复首任主节点并检查三节点，在第一阶段结束后停掉两个应用和新主节点 | The request disconnected. Two branches remained pending until restart / 请求中断，重启前仍有两个待处理分支 |
| `POST /orders/4/1` and `POST /orders/5/99` | Restart the services against the same databases, verify cleanup and send new requests / 使用原数据库重启服务，核对清理结果后再发新请求 | 200, 409. Orders 1 and 4, stock 7 / 仅订单 1、4，库存 7 |

For AT, check the same XID in each `undo_log` before failure. For XA, check two prepared branches with `XA RECOVER` or `pg_prepared_xacts`. After recovery all four scenarios had no remaining entries. HTTP 503 or a disconnect alone cannot tell you whether to retry an order.

AT 停机前在两库 `undo_log` 中核对同一个 XID。XA 通过 `XA RECOVER` 或 `pg_prepared_xacts` 核对两个预备分支。恢复后四组均无残留记录。仅凭 503 或连接中断无法决定是否重发订单。

### Restart while one TC is offline · 单节点停机时重启应用

Seata Go v2.2.0 can pick an unavailable seed on cold start. Use the full membership check by default. When an operator has confirmed one specific outage, pass that endpoint explicitly. The two remaining views must agree on term and leader. The script reads metadata and prints client addresses without editing any configuration.

Seata Go v2.2.0 冷启动可能选到不可用的地址。默认执行完整三节点检查。仅在明确知道哪个节点已停机时指定该端点，两个存活节点必须认可同一任期和主节点。脚本只读取元数据并输出客户端地址，不修改配置。

```powershell
# Replace the offline endpoint with the actual stopped TC.
# 按本次停机情况填写明确离线的 TC。
./verify-raft.ps1 -Credential $credential -NamingServer 'http://127.0.0.1:18081' -Coordinators @('127.0.0.2:18091','127.0.0.2:18092','127.0.0.2:18093') -OfflineCoordinator '127.0.0.2:18092'
```

Set `seata.registry.raft.server-addr` in the private **client** file to the two verified endpoints before restarting. Leave server membership intact. Restore the three client addresses after the full membership check succeeds. Preserve application identifiers, transaction groups and databases throughout recovery.

重启前将客户端私有配置的 `seata.registry.raft.server-addr` 临时改为检查通过的两个端点。保持服务端成员配置不变。完整三节点检查通过后再恢复客户端的三个地址。恢复期间保持应用标识、事务组和业务数据库不变。

### Restart results for TCC and Saga · TCC 与 Saga 重启结果

The TCC and Saga demos keep business reservations in memory. This separate crash drill used durable MySQL reservation records and the SDK's MySQL Saga store. TCC received the cancellation callback after restart and released the original reservation. Reloading a completed Saga via `ForwardSaga` preserved its two step records without repeating the demo payment.

TCC 和 Saga 示例的业务预留保存在内存中。本次另用 MySQL 持久化业务预留，并启用 SDK 的 MySQL 状态存储。重启后，TCC 收到取消回调并释放原预留。通过 `ForwardSaga` 重新加载已完成的 Saga 后仍只有两条步骤记录，未重复执行示例支付。

| Crash point / 停机位置 | Outcome with Seata Go v2.2.0 / 实测结果 |
| --- | --- |
| After TCC Try, before the global decision / TCC 预留后、全局决策前 | The restarted process received Cancel and changed the matching branch from `held` to `released` / 重启后收到取消回调，原分支预留已释放 |
| Saga stopped before payment completed / Saga 支付过程中停机 | `Reserve=SU`, `Pay=RU`, `is_running=1`. The reservation remained `held` after 60 seconds. The local recovery probe returned 503 when `CompensateSaga` was called / 等待 60 秒后仍占用预留，显式补偿也未通过 |

**Interrupted Saga compensation did not pass with Seata Go v2.2.0.** The process stopped after `Reserve` succeeded, with `Pay` running. After 60 seconds of SDK retries, explicit compensation still returned a recovery conflict. The workflow stayed at `RU` and the reservation remained held. Reconcile the payment provider, reservation, state history and TC before intervening. Never replay a payment solely because a call failed or clear a recovery lock by hand.

**Seata Go v2.2.0 的中断补偿验收未通过。** 在 `Reserve` 成功、`Pay` 执行中时停掉进程，重启后等待 60 秒再显式补偿，SDK 仍提示其他执行者正在恢复，拒绝补偿。状态机仍为 `RU`，预留仍处于占用状态。应先核对支付渠道、业务预留、状态机历史和 TC 决策。不要仅因请求失败而重发支付，也不要手工清除恢复锁。
