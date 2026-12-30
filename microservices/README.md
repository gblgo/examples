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
| [OSS + MinIO](storage/README.md) | Separate clients and routes for uploads, downloads, metadata, temporary links and deletion |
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

The original 19 library modules and CLI `v0.2.0` have been published. The [RocketMQ example](rocketmq/README.md) now imports `github.com/gblgo/contrib/mq/rocketmq`. The existing `cloud-alibaba` tag `rocketmq/v0.2.0` remains available for legacy projects.

| Repository | Next tag | Purpose |
| --- | --- | --- |
| contrib | `mq/rocketmq/v0.2.0` | First release at the new module path |
| contrib | `storage/oss/v0.3.0` | Direct OSS API with an independent client |
| contrib | `storage/minio/v0.3.0` | Direct MinIO API with an independent client |
| cli | `v0.2.1` | Generate subscriptions for Contrib and existing Cloud Alibaba projects |
| gbl | `boot/v0.2.1` (optional) | Improve missing-import diagnostics. Boot `v0.2.0` already supports the new adapter. |

The [storage example](storage/README.md) uses both adapters directly. Keep the old `storage/v0.2.0` tag for legacy applications. Use the workspace below until the new modules and CLI are published. After publication, disable the workspace and run `go mod tidy` and `go mod verify` in the RocketMQ and storage examples to record the public checksums. The examples do not need tags.

## Run from sibling checkouts

Place `gbl`, `cli`, `cloud`, `cloud-alibaba` and `contrib` alongside `examples`. Remove obsolete `use` and `replace` entries for `cloud-alibaba/rocketmq` and the parent `contrib/storage` from an existing workspace. Also remove old `v0.2.0` replacements for the two storage adapters. If you already have a workspace, run `go env GOWORK` to confirm that it points to the shared `go.work` file. For a new workspace, run the following PowerShell commands from the common parent directory. The version-specific replacements resolve each dependency from its local directory before publication.

```powershell
$modules = @(
    'gbl', 'gbl/boot', 'cloud', 'cloud/client',
    'contrib/database', 'contrib/orm/gorm', 'contrib/cache/redis', 'contrib/observability',
    'contrib/logging/zap', 'contrib/security/jwt', 'contrib/security/casbin', 'contrib/swagger',
    'contrib/storage/oss', 'contrib/storage/minio',
    'cloud-alibaba/nacos', 'cloud-alibaba/sentinel', 'contrib/mq/rocketmq', 'cloud-alibaba/seata'
)
$env:GOWORK = Join-Path (Get-Location) 'go.work'
if (!(Test-Path -LiteralPath $env:GOWORK)) {
    go work init
}
go work use ./cli
foreach ($m in $modules) {
    go work use "./$m"
    $version = if ($m -like 'contrib/storage/*') { 'v0.3.0' } else { 'v0.2.0' }
    go work edit "-replace=github.com/gblgo/$m@$version=./$m"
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

Before the RocketMQ migration, the isolated build covered 19 library modules, the CLI and all 11 example modules. Each module used a separate source directory, `GOWORK=off` and a fresh shared cache. After fetching dependencies from the local file proxy for `v0.2.0` and third-party sources, we disabled the proxy and ran `go build -mod=readonly ./...` and `go mod verify` without local replacements. The isolated CLI also built 21 services and the key generation utility. Earlier checks covered SQLite and a two-service governance scenario with tracing, rate limits, timeouts, recovery and metrics. Verify remote tag resolution and published checksums at release time.
