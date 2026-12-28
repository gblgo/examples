# Apache Seata AT with two services

Use the [Nacos and Seata example](nacos/README.md) to inspect registered instances and live configuration in the Nacos console while testing global transactions. The two-database example below uses static service addresses.

Apache Seata Server coordinates transactions across separate MySQL databases for orders and stock. The [order service](order-service/main.go) inserts an order with BaseMapper inside `@GlobalTransactional`, then calls the stock service through `@Client`. The [stock service](stock-service/main.go) verifies the caller and `TX_XID` before deducting stock with a custom `@Update` inside `@Transactional`. Both services call only `gbl.Run()` in `main`.

## Run the services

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
