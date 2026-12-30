# Test GBL with Spring Cloud Alibaba

The order service calls `users.GetUser(id)` using only the name of the downstream user service.

The Nacos SDK caches instances. Each HTTP attempt calls `SelectOneHealthyInstance`. The SDK uses weighted random selection, so consecutive requests may reach the same instance. Use positive integer weights.
This example uses Go 1.27.5, Nacos Server 3.2.4, nacos-sdk-go v2.3.6 and GBL modules from the same workspace.
The `go.mod` file pins the GBL modules to `v0.2.0`. Until publication, place `gbl`, `cli`, `cloud`, `cloud-alibaba`, `contrib` and `examples` under a common parent and follow the [workspace setup](../README.md#run-from-sibling-checkouts).

示例依赖的 GBL 模块统一为 `v0.2.0`。发布前请按[工作区说明](../README.md#run-from-sibling-checkouts)配置同级仓库并构建配套 CLI。

## Stage 3 acceptance test

The automated check requires local test files. For a fresh checkout, follow [the manual setup](#start-the-order-and-user-services) after starting Nacos.

Install JDK 17 and Maven. Use a dedicated local Nacos server with configuration and naming services enabled. The default ports are 8848 and 9848. Skip the Docker step if you already have a test server. Start each command sequence from the common parent directory.

To run Nacos in a container, use PowerShell 7. This configuration publishes ports only on the loopback interface and is intended for local tests.

```powershell
$env:NACOS_AUTH_TOKEN = [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(48))
$env:NACOS_AUTH_IDENTITY_VALUE = [Guid]::NewGuid().ToString("N")
docker compose -f examples/microservices/alibaba/docker-compose.yaml up -d
```

Wait for Nacos to finish starting. The following commands build the CLI and Java example and launch separate Go and Java processes. The test publishes and deletes temporary configuration in a unique group, selects free local ports and stops its processes on exit. Never run it against a production Nacos server.

```powershell
$env:GBL_E2E_CLI = "$env:TEMP/gbl-demo.exe"
$env:GBL_E2E_NACOS = "127.0.0.1:8848"
go -C cli build -o $env:GBL_E2E_CLI ./cmd/gbl
mvn -f examples/microservices/alibaba/spring-cloud-service/pom.xml package
go -C examples/microservices/alibaba test -count=1 -timeout=4m -v ./acceptance
```

If `java` is missing from PATH, set `GBL_E2E_JAVA` to the JDK's Java executable. If authentication is enabled, set `GBL_CLOUD_NACOS_USERNAME` and `GBL_CLOUD_NACOS_PASSWORD`. The test suite skips this case when `GBL_E2E_NACOS` is unset.

| Check | Expected result verified locally |
| --- | --- |
| Component switches | Startup succeeds with both components disabled, configuration only, discovery only or both enabled. Configuration-only mode registers no instance. |
| Inventory configuration | Both remote readers start at 42, accept 73, reject -5 while retaining 73, and then accept 88. The warehouse field set by the environment stays unchanged. |
| Go and Java calls in both directions | User 42 returns 200 and preserves the trace header. User 0 returns 422 with `INVALID_USER`. For user -1, the downstream service waits 2 seconds and the caller returns 504 with `UPSTREAM_TIMEOUT` after about 800 ms. |
| Tested versions | JDK 17, Spring Boot 4.0.0, Spring Cloud 2025.1.0, Spring Cloud Alibaba 2025.1.0.0 and Nacos Java Client 3.1.1 |

The local run used Nacos Server 3.2.4 in a standalone Java process. A temporary Go overlay restricted listeners to loopback and preserved the business logic and generated proxies. Regular CLI builds use GBL's server settings. The local run did not use the optional Docker Compose setup.

If you started the container, run `docker compose -f examples/microservices/alibaba/docker-compose.yaml down` in the same terminal. Clear the test environment variables or close the terminal. The remaining sections describe manual checks.

## Start the order and user services

Use a dedicated local Nacos server at `127.0.0.1:8848` with gRPC port 9848 available locally.
To change the address, set `GBL_CLOUD_NACOS_SERVER_ADDR` in each service terminal.
When authentication is enabled, set `GBL_CLOUD_NACOS_USERNAME` and `GBL_CLOUD_NACOS_PASSWORD`.
Both services use the `GBL_DEMO` group and register their loopback addresses by default.

Build the local CLI once from the workspace root. It generates the proxies and routes.

```powershell
Set-Location cli
go build -o "$env:TEMP/gbl-demo.exe" ./cmd/gbl
```

Open three PowerShell terminals at the workspace root and run one command group in each.

```powershell
# Terminal 1 / 终端 1
Set-Location examples/microservices/alibaba/user-service
& "$env:TEMP/gbl-demo.exe" run .

# Terminal 2 / 终端 2
Set-Location examples/microservices/alibaba/user-service
$env:GBL_SERVER_PORT = '9803'
& "$env:TEMP/gbl-demo.exe" run .

# Terminal 3 / 终端 3
Set-Location examples/microservices/alibaba/order-service
& "$env:TEMP/gbl-demo.exe" run .
```

## Verify service discovery

```powershell
1..6 | ForEach-Object {
    curl.exe -s -H "X-Trace-Id: trace-42" http://127.0.0.1:9801/orders/42/user
}
```

Check that `id` is 42 and `trace` is `trace-42`. The `instance` field identifies port 9802 or 9803. Weighted random selection can return the same port more than once.
`@BeforeRequest` forwards only the selected header. The order route uses `*gbl.Context` to return HTTP 503 on failure.
The business function and client method each take only the user identifier.

1. Stop one user service. Once the registry update arrives, all new requests should reach the remaining instance.
2. Stop the last user service. Once the empty instance list arrives, requests should immediately return 503. Restart an instance and check that calls recover.
3. In a dedicated test environment, stop Nacos while keeping both Go services running. After detecting the disconnect, the order service uses the cached list for up to 5 seconds, then returns 503. Restart Nacos and wait for registration and subscription to resume. Calls should recover automatically.

Press Ctrl+C in each service terminal. Stop the Nacos server you started for this test and close the terminals to clear temporary environment variables.
The local test used isolated ports and loopback listeners. A temporary entry point called `gbl.Shutdown` to check deregistration. One in-flight request finished on the draining instance, and the other instance received all four subsequent requests.

## Inventory service and live configuration

In the public Nacos namespace, create `inventory-service.yaml` in the `GBL_DEMO` group using [remote.yaml](./inventory-service/remote.yaml). Open a new terminal at the common parent directory and run the following commands.

```powershell
Set-Location examples/microservices/alibaba/inventory-service
$env:GBL_PROFILES_ACTIVE = 'remote'
& "$env:TEMP/gbl-demo.exe" run .
```

Request `http://127.0.0.1:9804/stock`, change `gbl.business.stock.available` and republish the configuration. An invalid update leaves the last valid value in place. Missing or invalid initial configuration prevents startup. To return to the local stock value of 10, unset `GBL_PROFILES_ACTIVE` and restart. Delete the test configuration you created when you finish.

## HTTP calls in both directions

Start the user and order services, build the Maven project as shown above, then run the following command.

```powershell
java -jar examples/microservices/alibaba/spring-cloud-service/target/spring-cloud-service.jar
```

Open `http://127.0.0.1:9801/interop/42` to call the Java service from the Go order service. Open `http://127.0.0.1:9805/interop/42` to call the Go user service from Java. Try replacing the identifier with 0 or -1. Press Ctrl+C in each terminal to stop.

See the [Spring Cloud Alibaba version guide](https://sca.aliyun.com/docs/2025.x/overview/version-explain/) for compatible Spring versions.

## Nacos cluster profile · Nacos 多节点

In the [user](user-service/application-cluster.yaml), [order](order-service/application-cluster.yaml) and [inventory](inventory-service/application-cluster.yaml) profiles, replace `server-addrs` with distinct HTTP addresses from your Nacos cluster. Make each HTTP port and its gRPC port (+1000) reachable. Clear `GBL_CLOUD_NACOS_SERVER_ADDR` if set. Publish [remote.yaml](inventory-service/remote.yaml) as `inventory-service.yaml` in `GBL_DEMO`. Run the command below in each Go service directory.

在用户、订单和库存服务的环境配置里填入同一集群的 HTTP 地址，确保各节点加 1000 的 gRPC 端口可达。配置文件中的 `server-addr: ""` 用于清除基础配置继承的单地址。先发布库存配置，再分别启动三个 Go 服务。上面的单机 Compose 配置不会自动创建 Nacos 集群。

```bash
gbl run . --gbl.profiles.active=cluster
```

```bash
curl http://127.0.0.1:9801/orders/42/user
curl http://127.0.0.1:9804/stock
```

### Three independent servers · 三个独立服务端节点

The local Nacos 3.2.4 run used three JVMs with separate home, data and log directories, the same cluster membership and shared authentication settings. Use the [official cluster guide](https://nacos.io/en/docs/latest/manual/admin/deployment/deployment-cluster/). The embedded storage run used `-DembeddedStorage=true` and `-Dnacos.namespace.migrate.retry.times=45` to allow the first election to finish during startup. The latter was a lab setting. Supply secrets outside the repository.

本机 Nacos 3.2.4 使用三个独立 JVM，分别配置运行、数据和日志目录，共享成员列表和认证设置。按[官方部署说明](https://nacos.io/docs/v3.2/manual/admin/deployment/deployment-best-practices/)组建集群。此次内嵌存储联调用 `-DembeddedStorage=true`，并设置 `-Dnacos.namespace.migrate.retry.times=45` 让首次启动时的迁移检查等到选举完成。该重试次数仅为本次环境使用，凭据在仓库外配置。

| HTTP (`cluster.conf`) | Client gRPC / 客户端 | Peer gRPC / 节点间 | JRaft |
| --- | --- | --- | --- |
| 127.0.0.1:8848 | 9848 | 9849 | 7848 |
| 127.0.0.1:8858 | 9858 | 9859 | 7858 |
| 127.0.0.1:8868 | 9868 | 9869 | 7868 |

Adjacent HTTP ports would collide on the gRPC ports. Assign distinct console and AI registry ports when enabled on one host. Use the [admin API](https://nacos.io/en/docs/v3.2/manual/admin/admin-api/) with authorized credentials to inspect `GET /nacos/v3/admin/core/cluster/node/list`. Record the `nacos_config` leader and term in `extendInfo.raftMetaData.metaDataMap`. Match the leader's Raft port to its HTTP port in the table.

同机使用连续 HTTP 端口会导致两个 gRPC 端口互相占用。如启用控制台和 AI 注册服务，也需错开端口。使用授权账号访问[管理 API](https://nacos.io/en/docs/v3.2/manual/admin/admin-api/) 的 `GET /nacos/v3/admin/core/cluster/node/list`，记录 `extendInfo.raftMetaData.metaDataMap` 中 `nacos_config` 的主节点和任期。用上表将 Raft 端口映射到 HTTP 端口。

1. Verify three UP members, stock 42 and a user lookup at port 9802. / 核对三个成员均为 UP，库存为 42，用户服务地址为 9802。
2. Stop the configuration leader. Check that both survivors agree on the new leader and a higher term. Publish 73 through a survivor. / 停掉配置组主节点，确认剩余两个节点认同同一个新主节点且任期递增，通过存活节点发布 73。
3. Restart only the user service with `GBL_SERVER_PORT=9803`. Wait for `/orders/42/user` to show 9803, then restore the stopped Nacos node and publish 88 through it. / 仅将用户服务换到 9803 重启。等订单调用返回新端口，恢复停掉的 Nacos 节点，通过它发布 88。

The election progressed from term 1 to 2, stock changed 42 → 73 → 88 and the order service discovered 9803. The order and inventory processes stayed up throughout.

本次任期从 1 变为 2，库存依次为 42、73、88，订单服务发现了新端口 9803。订单和库存进程始终未重启。
