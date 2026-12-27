# 第 4 阶段 · 服务治理与观测

订单服务用全局变量 `users.GetUser(id)` 调用用户服务。两个入口都由 `gbl.Run()` 启动。示例使用本机静态地址，配置中心可独立开启。

要在容器中运行这两个服务，见 [Docker Compose 与 Kubernetes 部署示例](deploy/README.md)。

## 运行双服务验收

使用同一工作区的 GBL、Boot、CLI、Cloud、Cloud Alibaba 和 Contrib。从本目录执行以下 PowerShell 命令。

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

[自动验收](acceptance/stage4_test.go) 使用临时目录与端口启动两端进程，接收并解码 OTLP/HTTP protobuf，抓取两个 Prometheus 端点，结束时关闭服务。未提供 `GBL_STAGE4_BIN` 时自动跳过。Linux 或 macOS 使用相同的服务名构建可执行文件，去掉 `.exe` 后缀。

手动体验时，先在本机启动支持 OTLP/HTTP 的接收器，再在两个服务目录分别使用本次编译的 CLI 执行 `gbl run .`。默认接收地址为 `http://127.0.0.1:4318/v1/traces`。没有接收端时可关闭两份 YAML 中的 `gbl.observability.otel.enabled`。业务端口仅供本地测试，结束后在各终端按 Ctrl+C。

| 请求 | 预期结果 |
| --- | --- |
| `GET http://127.0.0.1:9811/orders/42/user` | 返回用户 42。传入 `X-Request-Id` 可验证 `@BeforeRequest` 转发 |
| `GET /async/42` | `wg.Go` 中调用相同的代理，保留请求头快照和追踪父节点 |
| 同一秒内依次访问 `/limited/1` 和 `/limited/2` | 共用一条规则，第二次返回 429 |
| 连续两次访问 `/orders/0/user` | 下游延迟 2 秒，客户端预算 300 毫秒，均返回 504 |
| 随即访问 `/orders/42/user` | 熔断中，返回带 `degraded: true` 的业务兜底结果 |
| 1 秒后再次访问 `/orders/42/user` | 探测成功，恢复正常 |
| `/orders/-1/user` | 下游持续返回 503。最多尝试两次，订单服务返回 502 |
| `http://127.0.0.1:9911/metrics`、`http://127.0.0.1:9912/metrics` | 独立指标入口，业务端口不提供此路径 |

## Nacos 动态规则

自动验收可额外设置 `$env:GBL_E2E_NACOS = '127.0.0.1:8848'` 再执行测试。只使用独立的本机测试实例，测试会在唯一分组发布临时文档，验证合法变更、拒绝非法值、恢复原限额并删除测试文档。

手动验证时，在测试实例的 `GBL_DEMO` 分组发布 `order-governance.yaml`，再开启订单服务的 `gbl.cloud.nacos.config.enabled`。以下文档将共享限额改为每秒 10 个请求。

```yaml
gbl:
  cloud:
    sentinel:
      inbound:
        - {method: GET, route: "/limited/{id}", qps: 10}
```

修改已启用的 Sentinel 规则无需重启。列表整项替换，写入空列表可清空对应规则。非法值保留上一次有效配置。业务端口、组件开关、客户端超时、导出目标和指标监听地址在启动时确定。

## 验收环境

Windows amd64、Go 1.27.5、Sentinel Go v1.0.4、OpenTelemetry Go v1.48.0、Prometheus client_golang v1.25.0、Nacos Server 3.2.4、nacos-sdk-go v2.3.6。验证范围为本地跨进程 HTTP、OTLP 协议和 Prometheus 抓取格式。生产监控平台的存储、看板和告警需要另行部署。
