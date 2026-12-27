# GBL 微服务示例

应用入口统一使用 `func main() { gbl.Run() }`。使用同一批源码编译的 CLI 启动示例，CLI 会在构建时生成代理。仅运行普通 Web 服务时只需要 GBL 核心。

| 示例 | 验证内容 |
| --- | --- |
| [alibaba](alibaba/README.md) | 配置刷新、注册发现、Java 双向调用 |
| [governance](governance/README.md) | 声明式调用、限流、熔断、指标、追踪 |
| [governance/deploy](governance/deploy/README.md) | Compose、Kubernetes、探针和滚动更新 |
| [database](database/README.md) | 连接池、Mapper、自定义 SQL、本地事务 |
| [seata](seata/README.md) | MySQL 双库 AT、XID 传递、异常回滚 |
| [rocketmq](rocketmq/README.md) | 消息发送、消费、重投和幂等示例 |
| [redis](redis/README.md) | 单地址连接池和缓存读写 |

## 本地候选版本

本地验收使用 Go 1.27.5。以下是候选版本与仓库标签的对应关系，未创建远程标签。各模块可以独立升级，消费者只需固定实际导入的版本。发布时先提供上游版本，再在下游模块执行 `go mod tidy`，检查并提交依赖校验和。

| 仓库 | 模块标签 |
| --- | --- |
| gbl | `v0.1.0-rc.1`、`boot/v0.1.0-rc.1` |
| cloud | `v0.1.0-rc.1`、`client/v0.1.0-rc.1` |
| contrib | `database/v0.1.0-rc.1`、`cache/redis/v0.1.0-rc.1`、`observability/v0.1.0-rc.1`、`orm/gorm/v0.1.0-rc.1` |
| cloud-alibaba | `nacos/v0.1.0-rc.1`、`sentinel/v0.1.0-rc.1`、`rocketmq/v0.1.0-rc.1`、`seata/v0.1.0-rc.1` |
| cli | `v0.1.1-rc.1` |

## 从同级源码启动

把上表的目录与 `examples` 放在同一目录。已有工作区时，运行 `go env GOWORK` 确认使用该目录的 `go.work`。首次建立工作区时可在这些目录的上一级使用以下 PowerShell 命令。候选版尚未公开时，只有开发工作区需要精确版本映射。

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

## 独立消费验收

待正式模块源可用后，在独立目录设置 `GOWORK=off`，使用新的模块缓存，安装匹配版本的 CLI。在示例目录执行 `go mod tidy`、`go mod verify`、`gbl test ./...` 和 `gbl build .`。多服务示例从各自的主包目录构建。用 `go version -m` 检查产物的版本与来源。

本次隔离验收使用本机文件模块源。19 个模块独立构建通过，含 12 个库、CLI 和 6 个示例。数据库示例另跑了 SQLite 验收，治理示例启动两个服务验证链路、限流、超时、恢复和指标。真实仓库的标签解析和发布校验和仍需发版时复核。
