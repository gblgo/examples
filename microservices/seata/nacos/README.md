# Nacos configuration, service discovery and Seata AT

In the [Nacos console](http://127.0.0.1:8080/next/), select the `public` namespace and filter the service or configuration list by the `GBL_TX_DEMO` group.

| Service | Data ID | Active configuration |
| --- | --- | --- |
| [gbl-order-service](order-service/main.go) | [gbl-order-service.yaml](config/gbl-order-service.yaml) | [Store and minimum stock](http://127.0.0.1:9851/config) |
| [gbl-stock-service](stock-service/main.go) | [gbl-stock-service.yaml](config/gbl-stock-service.yaml) | [Warehouse](http://127.0.0.1:9852/config) |

[Query stock through the order service](http://127.0.0.1:9851/stock). The order service's `@Client("gbl-stock-service")` uses Nacos to select a healthy instance by name, so the configuration needs no static stock service address. Change `warehouse` in the Nacos stock configuration to another nonempty value, publish it and refresh both endpoints to verify the update. The files in `config/` seed the initial configuration. The applications use `config.Bind` to read and watch remote settings.

## Local setup

The example accepts HTTP requests only from the local machine. Start Nacos on ports 8848 and 9848, Apache Seata Server on 8091 and MySQL 8. The official Seata Go SDK connects to the transaction coordinator (TC). Nacos handles registration, discovery and configuration. The services use separate databases on one MySQL instance, each with its own connection pool and AT undo log.

| Service | Database | Application table | AT undo log |
| --- | --- | --- | --- |
| gbl-order-service | `mall_order` | `gbl_nacos_orders` | `mall_order.gbl_nacos_undo_log` |
| gbl-stock-service | `mall_product` | `gbl_nacos_stock` | `mall_product.gbl_nacos_undo_log` |

Before the first run, verify that both databases exist and contain no tables with the demo names. Run [schema.sql](schema.sql) once with an account that can create tables in both databases. The script switches databases with `USE` and initializes stock to 10. It leaves data from the older single-database example untouched.

Set the following environment variables for the two processes. Use the same random branch token in both. The commands that publish and inspect configuration require only the Nacos credentials.

| Variable | Purpose |
| --- | --- |
| `GBL_CLOUD_NACOS_USERNAME` and `GBL_CLOUD_NACOS_PASSWORD` | Local Nacos credentials |
| `MALL_ORDER_DSN` | Order service connection string, e.g. `user:password@tcp(127.0.0.1:3306)/mall_order?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&timeout=4s` |
| `MALL_PRODUCT_DSN` | Stock service connection string, e.g. `user:password@tcp(127.0.0.1:3306)/mall_product?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&timeout=4s` |
| `GBL_BUSINESS_BRANCH_TOKEN` | Random string of at least 24 characters shared by both services to authenticate stock writes |

Unset any old `GBL_DATASOURCE_DSN` value before startup so it cannot override the per-service settings. Keep database passwords and service tokens out of Nacos. Seata Go v2.2.0 may include DSN credentials in AT resource IDs. Use low-privilege accounts in an isolated environment and protect application and TC logs.

1. Run `go run ./cmd/demo publish` from this directory. The official Nacos SDK publishes the sample documents and reads them back. Existing nonempty configurations are preserved.
2. Use the workspace CLI to run `gbl run .` in `stock-service`, then `gbl run .` in `order-service`.
3. Run `go run ./cmd/demo status` from this directory to check the configuration and health of both local instances.

## Commit and rollback

The order service begins a global transaction with `@GlobalTransactional`, writes the order to `mall_order` and calls the stock service. The stock service verifies the internal token and XID, then deducts inventory from `mall_product` inside `@Transactional`. After both local commits, the order service checks the minimum stock threshold. If stock falls below the reserve, the order service deliberately triggers a `panic`. Seata rolls back both branches, and the outer HTTP handler catches the business error and returns 409.

Before the global decision, [ReadBranch](internal/shop/shop.go) looks up committed AT logs in both databases by the same XID. The example verifies the actual database names and two distinct branch IDs. A successful response includes `xid`, `orderBranch` and `stockBranch`. If the minimum stock check fails, `beforeRollback` captures the state just before rollback. These extra log queries are only for demonstration.

In a fresh environment with 10 units in stock and a minimum of 2, use the following requests to test the behavior manually. Choose unused order IDs.

```sh
curl -i -X POST http://127.0.0.1:9851/orders/1001/2
curl -i -X POST http://127.0.0.1:9851/orders/1002/9
curl -i -X POST http://127.0.0.1:9851/orders/1003/7
curl http://127.0.0.1:9851/stock
curl http://127.0.0.1:9851/orders/1001
```

The first order succeeds. The second exceeds available stock. The third breaches the minimum stock threshold after deduction. Both failures return 409. Only the first order remains, with 8 units left in stock.

Query both databases once Seata completes the second phase. The third order's snapshot shows 1 unit before rollback. Actual stock should have returned to 8, and order 1003 should be absent. If no other transactions are in progress, both undo log tables should be empty.

```sql
SELECT id, quantity FROM mall_order.gbl_nacos_orders WHERE id IN (1001, 1002, 1003);
SELECT available FROM mall_product.gbl_nacos_stock WHERE id = 1;
SELECT COUNT(*) FROM mall_order.gbl_nacos_undo_log;
SELECT COUNT(*) FROM mall_product.gbl_nacos_undo_log;
```

### Automated acceptance tests

These commands require local test files. The manual commit and rollback checks above work from a fresh checkout.

Use the default example configuration and verify that at least 4 units remain. Run the following PowerShell commands in this directory. The test temporarily changes the warehouse name and restores it with Nacos compare-and-set (CAS). It checks duplicate orders, insufficient stock and rollback across both branches. Each successful run leaves one new order and consumes two units of demo stock. The test leaves service startup and shutdown to you.

```powershell
$env:GBL_NACOS_DEMO_E2E = '1'
go test -v -count=1 -timeout 135s ./cmd/demo
```

To check cross-database transactions alone, keep the environment variables above and run `go test -v -count=1 -timeout 135s -run '^TestTransactions$' ./cmd/demo`. This case leaves the Nacos configuration unchanged and prints the XID, branch IDs from both databases and stock level before each global decision.
