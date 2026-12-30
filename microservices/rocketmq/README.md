# RocketMQ order and stock example

The order service publishes JSON events. The stock service receives them through `@Consumer("GBL_Orders")`. Both services call only `gbl.Run()` in `main`. Redis is independent and can remain offline for this example.

## Adapter and CLI

Both services use `github.com/gblgo/contrib/mq/rocketmq` and `gbl.mq.rocketmq`. Use the [shared workspace](../README.md#run-from-sibling-checkouts) until the Contrib tag `mq/rocketmq/v0.2.0` and CLI `v0.2.1` are available. CLI `v0.2.0` generates subscriptions for the legacy adapter. See the [migration guide](https://github.com/gblgo/contrib/tree/main/mq/rocketmq#migration-from-cloud-alibaba) before upgrading an existing application.

Override a single proxy with `GBL_MQ_ROCKETMQ_ENDPOINT`. For the cluster profile, clear that variable before starting either service. Both services use the same proxy list.

## Prerequisites

Use matching versions of the CLI, GBL, Boot and the [RocketMQ adapter](https://github.com/gblgo/contrib/blob/main/mq/rocketmq/README.md) from this workspace. Follow the [Apache RocketMQ quick start](https://rocketmq.apache.org/docs/quickStart/01quickstart/) to launch NameServer, Broker and Proxy. In an isolated environment, create the normal topic `GBL_Orders` and consumer group `GBL_Stock`. The example's `endpoint` points to the Proxy gRPC port and defaults to `127.0.0.1:8081`.

The following PowerShell commands require local test files. For a fresh checkout, [verify manually](#verify-manually). Use the SSL environment setting shown here only for a local plaintext test proxy. For other environments, match the SDK transport settings to the proxy.

```powershell
$env:GOWORK = (Resolve-Path ../../../go.work).Path
$bin = Join-Path ([IO.Path]::GetTempPath()) ("gbl-mq-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $bin | Out-Null
go -C ../../../cli build -o "$bin/gbl.exe" ./cmd/gbl
foreach ($svc in 'stock-service','order-service') {
    Push-Location $svc
    try { & "$bin/gbl.exe" build -o "$bin/$svc.exe" . }
    finally { Pop-Location }
}
[Environment]::SetEnvironmentVariable('rocketmq.client.enableSsl','false','Process')
$env:GBL_ROCKETMQ_BIN = $bin
$env:GBL_ROCKETMQ_TEST_PROXY = '127.0.0.1:8081'
go test -count=1 -v -timeout 135s ./acceptance
```

The acceptance test publishes real messages. Use a fresh topic and consumer group with no other producers or consumers. The test accepts only a loopback address, allocates temporary directories and ports, and stops the services when it finishes. You manage the external RocketMQ instance and topic. The test suite skips the cross-process test unless both acceptance variables are set.

## Verify manually

Use the same CLI version in two terminals. Run `gbl run .` in `stock-service` first, then in `order-service`. To simulate a lost acknowledgment after a local commit, set `GBL_BUSINESS_FAIL_AFTER_COMMIT=true` before starting the stock service. For a local plaintext proxy, set the SDK environment variable shown above in both terminals.

```sh
curl -X POST -H "Content-Type: application/json" -d "{}" http://127.0.0.1:9821/orders/87
curl http://127.0.0.1:9822/stock
```

Stock starts at 1000. After publishing once, wait for `available` to reach 999. With fault injection enabled, the first deduction succeeds and the handler returns an error. The broker redelivers the message after the invisibility period. The `redeliveries` counter increases while stock stays at 999. Restart the stock service and publish the same order again. The `publications` counter increases and `orders` stays at 1.

The stock service stores reservations in bbolt using the order identifier as a unique key. Each reservation accounts for one unit of stock. Duplicate messages update only delivery statistics. The service reuses `stock.db` in its working directory across restarts. This example tests local transactions on a single instance. Multiple replicas need shared transactional storage with a uniqueness constraint. The example does not make publication atomic with a producer-side database write.

## Test coverage

The local test used Windows amd64, Go 1.27.5, Apache RocketMQ 5.5.1, Go SDK v5.1.4, JDK 17 and bbolt v1.5.1. It ran an isolated NameServer, one Broker and a local Proxy serving gRPC over loopback. The CLI built both services with race detection. A temporary test entry point called `gbl.Shutdown`. Two publications and one redelivery produced three handler calls and one stock deduction. No further delivery arrived in the 17 seconds after acknowledgment. A separate Controller exercise below covers Broker failover.

## Multiple proxies

Update the [producer](order-service/application-cluster.yaml) and [consumer](stock-service/application-cluster.yaml) with the same list of Proxy gRPC addresses in `endpoints`. Use `endpoint: ""` to clear the inherited single address. Keep the existing topic, group and transport settings. Clear `GBL_MQ_ROCKETMQ_ENDPOINT`, which would otherwise override the empty scalar in each profile. Start stock first and then orders, each from its own directory.

```bash
gbl run . --gbl.profiles.active=cluster
```

```bash
curl -X POST http://127.0.0.1:9821/orders/101
curl http://127.0.0.1:9822/stock
```

With a fresh ledger, wait for the first deduction. Stop one proxy in the isolated test cluster and repeat with order `102`. Check for two unique orders and stock of `998`. Reconnection can delay consumption. Reconcile uncertain sends before retrying with the same order number.

## Broker promotion with the official Controller

Start with a fresh ledger, topic and group. Use the [RocketMQ Controller deployment](https://rocketmq.apache.org/docs/deploymentOperations/03autofailover/) and the distribution's `conf/controller/quick-start` files. The local 5.5.1 run used one NameServer with an embedded Controller, three Brokers named `broker-a` in `DefaultCluster`, and two cluster-mode Proxies. Keep the Controller and Proxies up during this exercise.

| Service | Local settings |
| --- | --- |
| NameServer / Controller | 9876 / 9878 |
| Broker | `listenPort` 30911, 30921, 30931. Separate HA ports, data directories and identities |
| Replication | `enableControllerMode=true`, `controllerAddr=127.0.0.1:9878`, `allAckInSyncStateSet=true` |
| Proxy | `grpcServerPort` 8081, 8082. Distinct remoting ports |

```sh
mqadmin getSyncStateSet -a 127.0.0.1:9878 -b broker-a
```

1. Wait for three live in-sync replicas and note `MasterAddr` and `MasterEpoch`. Publish order 87 and wait for stock 999.
2. Stop the consumer, keep its `stock.db` and publish order 88. Wait for `published`, then stop the current master.
3. Repeat the command. Verify a different master with a higher epoch and two live in-sync replicas. Restart the consumer from the original directory and wait for 998.
4. Submit 89 twice from the same producer.

```sh
curl -X POST http://127.0.0.1:9821/orders/89
curl -X POST http://127.0.0.1:9821/orders/89
curl http://127.0.0.1:9822/stock
```

Observed `MasterEpoch` 1 → 2, four publications, three unique orders and stock 997. `Stock event processed` recorded `applied=false` for duplicate deliveries. Delivery counts can vary. This checks Broker promotion with one persistent consumer ledger. Controller quorum loss and multiple consumer instances require separate exercises.
