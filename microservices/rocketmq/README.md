# RocketMQ order and stock example

The order service publishes JSON events. The stock service receives them through `@Consumer("GBL_Orders")`. Both services call only `gbl.Run()` in `main`. Redis is independent and can remain offline for this example.

## Prerequisites

Use matching versions of the CLI, GBL, Boot and the [RocketMQ adapter](https://github.com/lutme/cloud-alibaba/blob/main/rocketmq/README.md) from this workspace. Follow the [Apache RocketMQ quick start](https://rocketmq.apache.org/docs/quickStart/01quickstart/) to launch NameServer, Broker and Proxy. In an isolated environment, create the normal topic `GBL_Orders` and consumer group `GBL_Stock`. The example's `endpoint` points to the Proxy gRPC port and defaults to `127.0.0.1:8081`.

Run the following PowerShell commands from this directory. Use the SSL environment setting shown here only for a local plaintext test proxy. For other environments, match the SDK transport settings to the proxy.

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

The [acceptance test](acceptance/rocketmq_test.go) publishes real messages. Use a fresh topic and consumer group with no other producers or consumers. The test accepts only a loopback address, allocates temporary directories and ports, and stops the services when it finishes. You manage the external RocketMQ instance and topic. The test suite skips the cross-process test unless both acceptance variables are set.

## Verify manually

Use the same CLI version in two terminals. Run `gbl run .` in `stock-service` first, then in `order-service`. To simulate a lost acknowledgment after a local commit, set `GBL_BUSINESS_FAIL_AFTER_COMMIT=true` before starting the stock service. For a local plaintext proxy, set the SDK environment variable shown above in both terminals.

```sh
curl -X POST -H "Content-Type: application/json" -d "{}" http://127.0.0.1:9821/orders/87
curl http://127.0.0.1:9822/stock
```

Stock starts at 1000. After publishing once, wait for `available` to reach 999. With fault injection enabled, the first deduction succeeds and the handler returns an error. The broker redelivers the message after the invisibility period. The `redeliveries` counter increases while stock stays at 999. Restart the stock service and publish the same order again. The `publications` counter increases and `orders` stays at 1.

The stock service stores reservations in bbolt using the order identifier as a unique key. Each reservation accounts for one unit of stock. Duplicate messages update only delivery statistics. The service reuses `stock.db` in its working directory across restarts. This example tests local transactions on a single instance. Multiple replicas need shared transactional storage with a uniqueness constraint. The example does not make publication atomic with a producer-side database write.

## Test coverage

The local test used Windows amd64, Go 1.27.5, Apache RocketMQ 5.5.1, Go SDK v5.1.4, JDK 17 and bbolt v1.5.1. It ran an isolated NameServer, one Broker and a local Proxy serving gRPC over loopback. The CLI built both services with race detection. A temporary test entry point called `gbl.Shutdown`. Two publications and one redelivery produced three handler calls and one stock deduction. No further delivery arrived in the 17 seconds after acknowledgment. Multi-node failover was outside the test scope.
