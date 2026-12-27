# GBL 微服务与 Spring Cloud Alibaba 联调

订单服务通过 `users.GetUser(id)` 查询用户服务。订单服务只知道下游的服务名。

Nacos SDK 负责缓存实例，每次 HTTP 尝试都调用 `SelectOneHealthyInstance`。当前 SDK 使用加权随机，连续请求可以命中同一实例。建议配置正整数权重。
示例使用 Go 1.27.5、Nacos Server 3.2.4、nacos-sdk-go v2.3.6 和同一工作区的 GBL 模块。
`go.mod` 使用相对路径，需将 `gbl`、`cli`、`cloud`、`cloud-alibaba`、`examples` 放在同一父目录。

## 第三阶段自动验收

准备 JDK 17、Maven 和独立的本机 Nacos，同时启用配置与命名服务。端口默认为 8848 和 9848。使用现有测试服务器时可跳过下面的 Docker 步骤。所有命令都从五个仓库的共同父目录开始。

可选的容器启动方式只发布本机回环端口。请在 PowerShell 7 中运行。该容器配置仅用于本地测试。

```powershell
$env:NACOS_AUTH_TOKEN = [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(48))
$env:NACOS_AUTH_IDENTITY_VALUE = [Guid]::NewGuid().ToString("N")
docker compose -f examples/microservices/alibaba/docker-compose.yaml up -d
```

等待 Nacos 启动完成。下列命令构建 CLI 和 Java 示例，再启动独立的 Go 和 Java 进程。测试在唯一分组中发布和删除临时配置，使用本机空闲端口，并在退出时终止测试进程。请勿使用生产 Nacos。

```powershell
$env:GBL_E2E_CLI = "$env:TEMP/gbl-demo.exe"
$env:GBL_E2E_NACOS = "127.0.0.1:8848"
go -C cli build -o $env:GBL_E2E_CLI ./cmd/gbl
mvn -f examples/microservices/alibaba/spring-cloud-service/pom.xml package
go -C examples/microservices/alibaba test -count=1 -timeout=4m -v ./acceptance
```

如果 `java` 未加入 PATH，设置 `GBL_E2E_JAVA` 为 JDK 的 java 可执行文件路径。若启用鉴权，设置 `GBL_CLOUD_NACOS_USERNAME` 与 `GBL_CLOUD_NACOS_PASSWORD`。未设置 `GBL_E2E_NACOS` 时，普通单元测试会跳过该联调用例。

| 检查 | 预期及本地实测结果 |
| --- | --- |
| 组件开关 | 两者关闭、仅配置、仅发现、同时开启均能按配置启动。仅配置模式不注册实例 |
| 库存配置 | 首次读取 42，更新至 73。两个远程读取方都拒绝 -5，继续返回 73，再更新至 88。环境变量固定的仓库字段保持不变 |
| Go 与 Java 双向调用 | ID 42 返回 200 并保留追踪头。ID 0 返回 422 与 `INVALID_USER`。ID -1 的下游等待 2 秒，调用方约 800 ms 返回 504 与 `UPSTREAM_TIMEOUT` |
| 兼容组合 | JDK 17、Spring Boot 4.0.0、Spring Cloud 2025.1.0、Spring Cloud Alibaba 2025.1.0.0、Nacos Java Client 3.1.1 |

本地使用 Nacos Server 3.2.4 的独立 Java 进程。测试时额外用临时 Go Overlay 将示例监听地址限制到回环地址，业务代码与代理保持一致。普通 CLI 构建默认按 GBL 的服务器设置监听。Docker Compose 为可选启动方式，本轮未运行容器。

使用容器时，在同一个终端执行 `docker compose -f examples/microservices/alibaba/docker-compose.yaml down`。结束后移除测试环境变量或关闭终端。下面是逐项手动联调的方法。

## 启动订单服务和用户服务

使用独立的本地测试 Nacos，默认地址 `127.0.0.1:8848`，同时开放本机 gRPC 端口 9848。
如需更改地址，在各服务终端设置 `GBL_CLOUD_NACOS_SERVER_ADDR`。
启用鉴权时在终端设置 `GBL_CLOUD_NACOS_USERNAME` 和 `GBL_CLOUD_NACOS_PASSWORD`。
两个服务共用 `GBL_DEMO` 分组，默认注册地址是本机回环地址。

在工作区根目录执行一次构建，使用本地 CLI 完成代理与路由生成。

```powershell
Set-Location cli
go build -o "$env:TEMP/gbl-demo.exe" ./cmd/gbl
```

再从工作区根目录分别打开三个 PowerShell 终端，各执行一组命令。

```powershell
# 终端一
Set-Location examples/microservices/alibaba/user-service
& "$env:TEMP/gbl-demo.exe" run .

# 终端二
Set-Location examples/microservices/alibaba/user-service
$env:GBL_SERVER_PORT = '9803'
& "$env:TEMP/gbl-demo.exe" run .

# 终端三
Set-Location examples/microservices/alibaba/order-service
& "$env:TEMP/gbl-demo.exe" run .
```

## 验证

```powershell
1..6 | ForEach-Object {
    curl.exe -s -H "X-Trace-Id: trace-42" http://127.0.0.1:9801/orders/42/user
}
```

确认响应中的 `id` 为 42，`trace` 为 `trace-42`，`instance` 在 9802 和 9803 之间轮换。
`@BeforeRequest` 只转发指定请求头。订单路由使用 `*gbl.Context` 设置失败时的 HTTP 503，
业务函数和 Client 方法只接收 ID。

1. 停止一个用户服务，等待注册变更送达，后续请求应全部命中另一个实例。
2. 停止最后一个用户服务，确认空列表送达后立即返回 503。重新启动一个实例，调用应恢复。
3. 仅在专用测试环境中停止 Nacos，保留两个 Go 服务。订单服务检测到断线后最多使用旧列表 5 秒，过期后返回 503。重启 Nacos，等待重新注册和订阅，调用应自动恢复。

结束时在各服务终端按 Ctrl+C，关闭本次启动的测试 Nacos，关闭终端以清除临时环境变量。
本地实测使用隔离端口和回环监听，借助临时测试入口触发 `gbl.Shutdown` 检查注销。停机时一个正在处理的请求仍在原实例完成，随后发出的四次新请求均由另一实例接收。

## 库存服务与动态配置

在 Nacos 公共命名空间、`GBL_DEMO` 分组中创建 `inventory-service.yaml`，内容取自 [remote.yaml](./inventory-service/remote.yaml)。使用独立终端从仓库共同父目录运行以下命令。

```powershell
Set-Location examples/microservices/alibaba/inventory-service
$env:GBL_PROFILES_ACTIVE = 'remote'
& "$env:TEMP/gbl-demo.exe" run .
```

请求 `http://127.0.0.1:9804/stock`，修改并重新发布 `gbl.business.stock.available`。错误更新保留上一份有效值。首次配置缺失或错误会中止启动。关闭远程配置时，删除环境变量 `GBL_PROFILES_ACTIVE` 后重新启动即可重新使用本地库存 10。手动联调结束后删除本次创建的测试配置。

## 双向 HTTP

启动用户和订单服务，构建上方 Maven 项目，再执行以下命令。

```powershell
java -jar examples/microservices/alibaba/spring-cloud-service/target/spring-cloud-service.jar
```

访问 `http://127.0.0.1:9801/interop/42` 由订单服务查询 Java 服务。访问 `http://127.0.0.1:9805/interop/42` 由 Java 服务查询 Go 用户服务。路径中的 ID 可替换为 0 或 -1。停止时在各终端按 Ctrl+C。

Spring 版本组合参照[官方版本说明](https://sca.aliyun.com/docs/2025.x/overview/version-explain/)。
