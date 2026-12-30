# Stage 4: Service governance and observability

The order service calls the user service through the global client variable `users.GetUser(id)`. Both services start with `gbl.Run()`. The example uses static local addresses. You can enable the configuration center independently.

For a containerized setup, follow the [Docker Compose and Kubernetes deployment guide](deploy/README.md).

## Custom queue · 自定义异步队列

Start `gbl run .` separately in `user-service` and `order-service`.
For header checks alone, set `GBL_OBSERVABILITY_OTEL_ENABLED=false` in both
shells before launch. The [queue](order-service/queue.go) uses `@Async` to
bind each callback and `@Worker` to detach the loop from its first caller.

分别在 `user-service` 和 `order-service` 执行 `gbl run .`。仅验证请求头时，可在两个终端启动前设置 `GBL_OBSERVABILITY_OTEL_ENABLED=false`。`@Async` 在提交时为每个回调保存快照。`@Worker` 避免常驻循环继承启动者的请求头。

```bash
curl -H "X-Request-Id: order-a" http://127.0.0.1:9811/queued/42
curl -H "X-Request-Id: order-b" http://127.0.0.1:9811/queued/43
curl http://127.0.0.1:9811/queued/44
curl -H "X-Request-Id: auto" http://127.0.0.1:9811/async/45
```

Expect `order-a`, `order-b`, no `requestId`, then `auto` from the built-in
`WaitGroup.Go` example. Stop both services with Ctrl+C.

前两次响应的 `requestId` 分别为 `order-a`、`order-b`，第三次没有该字段。最后一次使用 `WaitGroup.Go` 自动传播并得到 `auto`。按 Ctrl+C 停止两个进程。

## Run the two-service acceptance test

This section requires local test files. The manual checks above work from a fresh checkout.

Use GBL, Boot, CLI, Cloud, Cloud Alibaba and Contrib from the same workspace. Run the following PowerShell commands from this directory.

```powershell
$env:GOWORK = (Resolve-Path ../../../go.work).Path
$bin = Join-Path ([IO.Path]::GetTempPath()) ("gbl-stage4-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $bin | Out-Null
go -C ../../../cli build -o "$bin/gbl.exe" ./cmd/gbl
foreach ($service in 'user-service','order-service') {
    Push-Location $service
    try { & "$bin/gbl.exe" build -o "$bin/$service.exe" . }
    finally { Pop-Location }
}
$env:GBL_STAGE4_BIN = $bin
go test -count=1 -v ./acceptance
```

The acceptance test starts both processes with temporary directories and ports, receives and decodes OTLP/HTTP protobuf messages, scrapes both Prometheus endpoints and stops the services on exit. It skips the test if `GBL_STAGE4_BIN` is unset. On Linux or macOS, build the same service names without the `.exe` suffix.

For manual testing, start a local OTLP/HTTP receiver and run `gbl run .` in each service directory with the CLI you just built. The default receiver URL is `http://127.0.0.1:4318/v1/traces`. If you have no receiver, turn off `gbl.observability.otel.enabled` in both YAML files. Use the application ports for local testing only. Press Ctrl+C in each terminal when finished.

| Request | Expected result |
| --- | --- |
| `GET http://127.0.0.1:9811/orders/42/user` | Returns user 42. Send `X-Request-Id` to verify forwarding by `@BeforeRequest`. |
| `GET /async/42` | The same proxy runs inside `wg.Go` with the captured headers and trace parent. |
| Request `/limited/1` and then `/limited/2` within the same second | Both routes share a limit. The second request returns 429. |
| Request `/orders/0/user` twice in succession | The downstream service waits 2 seconds. The client has a 300 ms budget, so both calls return 504. |
| Immediately request `/orders/42/user` | The open circuit breaker triggers the application fallback with `degraded: true`. |
| Request `/orders/42/user` again after 1 second | A successful probe restores normal operation. |
| `/orders/-1/user` | The downstream service keeps returning 503. The order service returns 502 after at most two attempts. |
| `http://127.0.0.1:9911/metrics` and `http://127.0.0.1:9912/metrics` | Metrics are available only on the dedicated listeners. |

## Update rules through Nacos

To include Nacos in the acceptance test, set `$env:GBL_E2E_NACOS = '127.0.0.1:8848'` and rerun the test. Use a dedicated local instance. The test publishes a temporary document in a unique group, checks that valid changes take effect and invalid values are rejected, restores the original limit and deletes the document.

For a manual check, publish `order-governance.yaml` in the `GBL_DEMO` group on the test server. Then enable `gbl.cloud.nacos.config.enabled` in the order service. The following document sets the shared limit to 10 requests per second.

```yaml
gbl:
  cloud:
    sentinel:
      inbound:
        - {method: GET, route: "/limited/{id}", qps: 10}
```

Changes to enabled Sentinel rules take effect without a restart. Each list replaces the previous list in full. Use an empty list to clear the corresponding rules. Invalid updates leave the last valid settings in place. Application ports, component switches, client timeouts, exporter targets and metrics listeners are fixed at startup.

## Test environment

Local tests used Windows amd64, Go 1.27.5, Sentinel Go v1.0.4, OpenTelemetry Go v1.48.0, Prometheus client_golang v1.25.0, Nacos Server 3.2.4 and nacos-sdk-go v2.3.6. They covered HTTP across processes, OTLP and the Prometheus exposition format. Deploy storage, dashboards and alerts separately for production monitoring.
