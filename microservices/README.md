# GBL microservice examples

Each application starts with `gbl.Run()`. Use a CLI built from the matching source revision to generate proxies at build time. A plain web service only needs GBL core.

Follow the [workspace instructions](#run-from-sibling-checkouts) to build the matching CLI. Run `gbl run` in each application directory so the service loads its own `application.yaml`.

| Example | What it covers |
| --- | --- |
| [Alibaba](alibaba/README.md) | Nacos election, configuration reload and Go/Java discovery |
| [Governance](governance/README.md) | Declarative clients, rate limiting, circuit breakers, metrics and tracing |
| [Deployment](governance/deploy/README.md) | Docker Compose, Kubernetes, health probes and rolling updates |
| [Database](database/README.md) | SQLite, MySQL GTID replication and local transactions |
| [PostgreSQL](database/postgres/README.md) | Independent reporting, reads across two standbys, promotion and reconnection |
| [Seata](seata/README.md) | Raft failover, MySQL and PostgreSQL AT/XA rollback, [TCC](seata/tcc-service) reservations and [Saga](seata/saga-service) compensation |
| [RocketMQ](rocketmq/README.md) | Proxy and Broker failover, delivery and deduplication |
| [Redis](redis/README.md) | Standalone, fixed replicas, Sentinel and Cluster failover |
| [Zap + Lumberjack](logging/README.md) | Structured logging, redaction, access logs and file rotation |
| [JWT + Casbin](security/README.md) | File and database policies, HTTP 401/403 |
| [OSS + MinIO](storage/README.md) | Uploads, downloads, metadata, temporary links and deletion |
| [Swagger UI](swagger/README.md) | Validated OpenAPI, nested schemas and Swagger UI |
| [Multi-service debugging](ide/README.md) | YAML completion and breakpoints in orders and inventory |

## Failover exercises

Use disposable deployments and fresh business data. Each guide records the checks before and after the failure. These local runs used separate processes on a single host.

| Exercise | Evidence |
| --- | --- |
| [Nacos](alibaba/README.md) | Configuration leader term, new service address and stock refresh |
| [RocketMQ](rocketmq/README.md) | Broker epoch, order recovery and deduplication |
| [MySQL](database/README.md) | GTID, two replica counters and reader fallback |
| [Seata](seata/README.md) | Resource registration, SQL outcomes and callbacks |
| [PostgreSQL](database/postgres/README.md) | Primary promotion, application reconnection and WAL replay |
| [Redis Cluster](redis/README.md) | Slot takeover and former primary rejoining as a replica |

## Planned module tags

The 19 libraries and the CLI target `v0.2.0`. These 20 tags are planned and have not been published. All 11 examples pin the GBL modules they use to this version. The existing [core v0.1.1](https://github.com/gblgo/gbl/releases/tag/v0.1.1) and [CLI v0.1.0](https://github.com/gblgo/cli/releases/tag/v0.1.0) releases remain unchanged. Local builds used Go 1.27.5.

Publish the tags in the order below in the official `gblgo` repositories. The CLI can be published independently. Before tagging a downstream module, run `go mod tidy` with `GOWORK=off` against the published dependencies, review the checksums and commit the changes. Check the dependencies and checksums in the 11 examples last. The examples do not need separate tags.

| Repository | Planned tags |
| --- | --- |
| gbl | `v0.2.0`, `boot/v0.2.0` |
| cloud | `v0.2.0`, `client/v0.2.0` |
| contrib | `database/v0.2.0`, `cache/redis/v0.2.0`, `observability/v0.2.0`, `orm/gorm/v0.2.0` |
| contrib | `logging/zap/v0.2.0`, `security/jwt/v0.2.0`, `security/casbin/v0.2.0`, `swagger/v0.2.0` |
| contrib | `storage/v0.2.0`, `storage/oss/v0.2.0`, `storage/minio/v0.2.0` |
| cloud-alibaba | `nacos/v0.2.0`, `sentinel/v0.2.0`, `rocketmq/v0.2.0`, `seata/v0.2.0` |
| cli | `v0.2.0` |

## Run from sibling checkouts

Place the repositories above alongside `examples`. If you already have a workspace, run `go env GOWORK` to confirm that it points to the shared `go.work` file. For a new workspace, run the following PowerShell commands from the common parent directory. The version-specific replacements resolve `v0.2.0` from the local source directories before publication.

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
    go work edit "-replace=github.com/gblgo/$m@v0.2.0=./$m"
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

## Verify standalone builds

Once the modules are published, use a separate directory with `GOWORK=off` and a fresh module cache. Install the matching CLI. Run `go mod tidy`, `go mod verify`, `gbl test ./...` and `gbl build .` in the example directory. For examples with multiple services, build each service from its main package directory. Inspect the resulting versions and sources with `go version -m`.

The isolated build covered 19 library modules, the CLI and all 11 example modules. Each module used a separate source directory, `GOWORK=off` and a fresh shared cache. After fetching dependencies from the local file proxy for `v0.2.0` and third-party sources, we disabled the proxy and ran `go build -mod=readonly ./...` and `go mod verify` without local replacements. The isolated CLI also built 21 services and the key generation utility. Earlier checks covered SQLite and a two-service governance scenario with tracing, rate limits, timeouts, recovery and metrics. Verify remote tag resolution and published checksums at release time.
