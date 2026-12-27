# RocketMQ 订单与库存示例

订单服务发布 JSON 事件，库存服务通过 `@Consumer("GBL_Orders")` 接收。两个服务都只在 `main` 中调用 `gbl.Run()`。Redis 可独立使用，本例无需启动 Redis。

## 准备环境

使用本工作区配套的 CLI、GBL、Boot 与 [RocketMQ 适配器](../../../cloud-alibaba/rocketmq/README.md)。按 [Apache RocketMQ 本地启动指南](https://rocketmq.apache.org/docs/quickStart/01quickstart/) 启动 NameServer、Broker 和 Proxy，在隔离环境创建普通主题 `GBL_Orders` 和消费组 `GBL_Stock`。示例的 `endpoint` 指向 Proxy gRPC 端口，默认 `127.0.0.1:8081`。

从当前目录执行下列 PowerShell 命令。仅在本机明文测试代理上设置示例中的 SSL 环境变量。其他环境使用与代理匹配的 SDK 传输配置。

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

[验收测试](acceptance/rocketmq_test.go) 会发布真实消息。请使用全新的测试主题与消费组，确保没有其他生产者或消费者。测试只接受本机回环地址。测试目录和端口临时分配，测试结束后停止服务，外部提供的 RocketMQ 实例与主题仍由使用者管理。未设置两个验收变量时，普通单元测试会跳过跨进程联调。

## 手动验证

在两个终端使用同一版本的 CLI，分别进入 `stock-service` 和 `order-service` 执行 `gbl run .`。先启动库存服务。如果要模拟本地提交后丢失确认，在库存服务启动前设置 `GBL_BUSINESS_FAIL_AFTER_COMMIT=true`。使用本机明文代理时，两个终端都需设置前述 SDK 环境变量。

```sh
curl -X POST -H "Content-Type: application/json" -d "{}" http://127.0.0.1:9821/orders/87
curl http://127.0.0.1:9822/stock
```

初始库存为 1000。发送一次后，等待 `available` 变为 999。开启故障开关后，首次扣库存成功，处理函数返回错误。Broker 在不可见时间结束后重投，`redeliveries` 增加，库存保持 999。重启库存服务，再发同一个订单，`publications` 增加，`orders` 仍为 1。

库存服务使用 bbolt，把订单号作为预留记录的唯一键。一条记录占用一件库存。重复消息只更新投递统计。数据保存在运行目录的 `stock.db`，重启后继续使用。这个示例验证单实例本地事务，多副本部署需共享支持唯一约束和事务的数据存储。发布消息和生产端数据库写入之间的原子性留给分布式事务阶段处理。

## 实测范围

Windows amd64、Go 1.27.5、Apache RocketMQ 5.5.1、Go SDK v5.1.4、JDK 17、bbolt v1.5.1。工作区验收使用本机隔离的 NameServer、单 Broker 和通过回环地址提供 gRPC 的本地 Proxy。CLI 构建的服务开启竞态检测，通过临时测试入口调用 `gbl.Shutdown`。两次独立发布和一次失败重投共消费三次，库存只扣一次。成功确认后额外观察 17 秒，未再收到投递。未覆盖多节点故障切换。
