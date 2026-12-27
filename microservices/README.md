# GBL microservice examples

Each application starts with `func main() { gbl.Run() }`. Use a CLI built from the matching source revision to generate proxies at build time. A plain web service only needs GBL core.

| Example | What it covers |
| --- | --- |
| [Alibaba](alibaba/README.md) | Configuration reload, service registration and discovery, and calls between Go and Java |
| [Governance](governance/README.md) | Declarative clients, rate limiting, circuit breakers, metrics and tracing |
| [Deployment](governance/deploy/README.md) | Docker Compose, Kubernetes, health probes and rolling updates |
| [Database](database/README.md) | Connection pooling, mappers, custom SQL and local transactions |
| [Seata](seata/README.md) | MySQL AT across two databases, XID propagation and rollback on failure |
| [RocketMQ](rocketmq/README.md) | Publishing, consumption, redelivery and idempotency |
| [Redis](redis/README.md) | Connection pooling and cache operations with one endpoint |

## Local release candidates

Local acceptance tests used Go 1.27.5. The table lists the proposed Git tags for each module. These tags have not been published. Applications can upgrade modules independently and pin only the ones they import. Publish upstream versions first, then run `go mod tidy` in downstream modules and review and commit the dependency checksums.

| Repository | Module tags |
| --- | --- |
| gbl | `v0.1.0-rc.1`, `boot/v0.1.0-rc.1` |
| cloud | `v0.1.0-rc.1`, `client/v0.1.0-rc.1` |
| contrib | `database/v0.1.0-rc.1`, `cache/redis/v0.1.0-rc.1`, `observability/v0.1.0-rc.1`, `orm/gorm/v0.1.0-rc.1` |
| cloud-alibaba | `nacos/v0.1.0-rc.1`, `sentinel/v0.1.0-rc.1`, `rocketmq/v0.1.0-rc.1`, `seata/v0.1.0-rc.1` |
| cli | `v0.1.1-rc.1` |

## Run from sibling checkouts

Place the repositories above alongside `examples`. If you already have a workspace, run `go env GOWORK` to confirm that it points to the shared `go.work` file. For a new workspace, run the following PowerShell commands from the common parent directory. The version-specific replacements let the development workspace resolve unpublished candidates.

```powershell
$modules = @(
    'gbl', 'gbl/boot', 'cloud', 'cloud/client',
    'contrib/database', 'contrib/orm/gorm', 'contrib/cache/redis', 'contrib/observability',
    'cloud-alibaba/nacos', 'cloud-alibaba/sentinel', 'cloud-alibaba/rocketmq', 'cloud-alibaba/seata'
)
$env:GOWORK = Join-Path (Get-Location) 'go.work'
if (!(Test-Path -LiteralPath $env:GOWORK)) {
    go work init
    go work use ./cli ./examples/microservices/alibaba ./examples/microservices/governance ./examples/microservices/database ./examples/microservices/redis ./examples/microservices/rocketmq ./examples/microservices/seata
    foreach ($m in $modules) {
        go work use "./$m"
        go work edit "-replace=github.com/gblgo/$m@v0.1.0-rc.1=./$m"
    }
}
go build -o ./gbl-dev.exe ./cli/cmd/gbl
```

## Verify standalone builds

Once the modules are published, use a separate directory with `GOWORK=off` and a fresh module cache. Install the matching CLI. Run `go mod tidy`, `go mod verify`, `gbl test ./...` and `gbl build .` in the example directory. For examples with multiple services, build each service from its main package directory. Inspect the resulting versions and sources with `go version -m`.

An isolated run using a local file-based module proxy built all 19 modules independently, including 12 libraries, the CLI and six examples. Additional checks covered SQLite and a two-service governance scenario with tracing, rate limits, timeouts, recovery and metrics. Verify remote tag resolution and published checksums at release time.
