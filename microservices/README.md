# GBL microservice examples

Each application starts with `gbl.Run()`. Use a CLI built from the matching source revision to generate proxies at build time. A plain web service only needs GBL core.

首次使用请先按[本地工作区步骤](#run-from-sibling-checkouts)准备同版本源码和 CLI。进入每个应用所在目录执行 `gbl run`，让它读取自己的 `application.yaml`。示例源码中的说明性注释同时提供英文和中文。

| Example | What it covers |
| --- | --- |
| [Alibaba](alibaba/README.md) | Nacos election, configuration reload and Go/Java discovery · Nacos 选主、动态配置与跨语言发现 |
| [Governance](governance/README.md) | Declarative clients, rate limiting, circuit breakers, metrics and tracing |
| [Deployment](governance/deploy/README.md) | Docker Compose, Kubernetes, health probes and rolling updates |
| [Database](database/README.md) | SQLite, MySQL GTID replication and local transactions · SQLite、MySQL 主从复制与本地事务 |
| [PostgreSQL](database/postgres/README.md) | Reporting, standby promotion and reconnection · 多数据源、一主两备读写分离与切主重连 |
| [Seata](seata/README.md) | MySQL and PostgreSQL AT/XA, [TCC](seata/tcc-service) and [Saga](seata/saga-service) · Raft 主节点切换、跨库回滚、业务预留与补偿 |
| [RocketMQ](rocketmq/README.md) | Proxy and Broker failover, delivery and deduplication · Proxy 与 Broker 切换、消息投递与去重 |
| [Redis 缓存](redis/README.md) | Standalone, fixed replicas, Sentinel and Cluster failover · 单机、固定主从、哨兵与集群切主 |
| [Zap + Lumberjack 日志](logging/README.md) | Structured logging, redaction, access logs and file rotation |
| [JWT + Casbin 认证与授权](security/README.md) | File and database policies, HTTP 401/403 · 文件与数据库策略验证 |
| [OSS + MinIO 对象存储](storage/README.md) | Uploads, downloads, metadata, temporary links and deletion |
| [Swagger UI 接口文档](swagger/README.md) | Validated OpenAPI, nested schemas and Swagger UI · 嵌套模型与文档校验 |
| [IDE 双服务调试](ide/README.md) | YAML completion and breakpoints in orders and inventory |

## Failover exercises · 故障切换演练

Use disposable deployments and fresh business data. Each guide records the checks before and after the failure. These local runs used separate processes on a single host.

请在可丢弃的独立环境中使用全新业务数据。各示例记录了故障前后的验证步骤。本轮在同一台主机上运行多个独立进程。

| Exercise / 场景 | Evidence / 核对依据 |
| --- | --- |
| [Nacos](alibaba/README.md) | Configuration leader term, new service address and stock refresh / 配置组选主、地址变化和库存刷新 |
| [RocketMQ](rocketmq/README.md) | Broker epoch, order recovery and deduplication / Broker 任期、积压订单与去重 |
| [MySQL](database/README.md) | GTID, two replica counters and reader fallback / GTID、双从查询计数和回主 |
| [Seata](seata/README.md) | Resource registration, SQL outcomes and callbacks / 资源重新登记、数据库结果与回调 |
| [PostgreSQL](database/postgres/README.md) | Primary promotion, application reconnection and WAL replay / 主库提升、应用重连和 WAL 回放 |
| [Redis Cluster](redis/README.md) | Slot takeover and former primary rejoining as a replica / 槽接管与旧主降为副本 |

## Local release candidates

Local acceptance tests used Go 1.27.5. The table lists the proposed Git tags for each module. These tags have not been published. Applications can upgrade modules independently and pin only the ones they import. Publish upstream versions first, then run `go mod tidy` in downstream modules and review and commit the dependency checksums.

| Repository | Module tags |
| --- | --- |
| gbl | `v0.1.0-rc.1`, `boot/v0.1.0-rc.1` |
| cloud | `v0.1.0-rc.1`, `client/v0.1.0-rc.1` |
| contrib | `database/v0.1.0-rc.1`, `cache/redis/v0.1.0-rc.1`, `observability/v0.1.0-rc.1`, `orm/gorm/v0.1.0-rc.1` |
| contrib | `logging/zap/v0.1.0-rc.1`, `security/jwt/v0.1.0-rc.1`, `security/casbin/v0.1.0-rc.1`, `swagger/v0.1.0-rc.1` |
| contrib | `storage/v0.1.0-rc.1`, `storage/oss/v0.1.0-rc.1`, `storage/minio/v0.1.0-rc.1` |
| cloud-alibaba | `nacos/v0.1.0-rc.1`, `sentinel/v0.1.0-rc.1`, `rocketmq/v0.1.0-rc.1`, `seata/v0.1.0-rc.1` |
| cli | `v0.1.1-rc.1` |

## Run from sibling checkouts

Place the repositories above alongside `examples`. If you already have a workspace, run `go env GOWORK` to confirm that it points to the shared `go.work` file. For a new workspace, run the following PowerShell commands from the common parent directory. The version-specific replacements let the development workspace resolve unpublished candidates.

```powershell
$modules = @(
    'gbl', 'gbl/boot', 'cloud', 'cloud/client',
    'contrib/database', 'contrib/orm/gorm', 'contrib/cache/redis', 'contrib/observability',
    'contrib/logging/zap', 'contrib/security/jwt', 'contrib/security/casbin', 'contrib/swagger',
    'contrib/storage', 'contrib/storage/oss', 'contrib/storage/minio',
    'cloud-alibaba/nacos', 'cloud-alibaba/sentinel', 'cloud-alibaba/rocketmq', 'cloud-alibaba/seata'
)
$env:GOWORK = Join-Path (Get-Location) 'go.work'
if (!(Test-Path -LiteralPath $env:GOWORK)) {
    go work init
}
go work use ./cli
foreach ($m in $modules) {
    go work use "./$m"
    go work edit "-replace=github.com/gblgo/$m@v0.1.0-rc.1=./$m"
}
foreach ($app in 'alibaba', 'governance', 'database', 'redis', 'rocketmq', 'seata', 'logging', 'security', 'storage', 'swagger', 'ide') {
    go work use "./examples/microservices/$app"
}
New-Item -ItemType Directory -Force .gbl-bin | Out-Null
go build -o ./.gbl-bin/gbl.exe ./cli/cmd/gbl
$env:Path = "$(Resolve-Path ./.gbl-bin);$env:Path"
Get-Command gbl
```

The PATH change applies to this PowerShell session. In other terminals use the full path to `.gbl-bin/gbl.exe` or prepend its directory to PATH. Start the IDE with the same workspace and CLI. Stop each app with Ctrl+C.

上述 PATH 仅在当前 PowerShell 中生效。其他终端请使用 `.gbl-bin/gbl.exe` 的完整路径，或将该目录加到 PATH 最前面。IDE 也应使用同一工作区和 CLI。按 Ctrl+C 停止各服务。

## Verify standalone builds

Once the modules are published, use a separate directory with `GOWORK=off` and a fresh module cache. Install the matching CLI. Run `go mod tidy`, `go mod verify`, `gbl test ./...` and `gbl build .` in the example directory. For examples with multiple services, build each service from its main package directory. Inspect the resulting versions and sources with `go version -m`.

The initial isolated run using a local file-based module proxy covered 12 libraries, the CLI and the first six examples. Additional checks covered SQLite and a two-service governance scenario with tracing, rate limits, timeouts, recovery and metrics. Verify remote tag resolution and published checksums at release time.
