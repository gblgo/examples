# Apache Seata AT 双服务示例

需要在 Nacos 控制台查看注册实例、动态配置和全局事务示例时，使用 [Nacos 与 Seata 联调示例](nacos/README.md)。下面的双库示例使用静态服务地址。

订单和库存服务使用两个独立的 MySQL 库，由 Apache Seata Server 协调。[订单服务](order-service/main.go) 在 `@GlobalTransactional` 中用 BaseMapper 写入订单，再通过 `@Client` 调用库存服务。[库存服务](stock-service/main.go) 验证身份和 `TX_XID` 后，在 `@Transactional` 中调用自定义 `@Update` 扣库存。两个服务的 `main` 都只调用 `gbl.Run()`。

## 运行

1. 启动 [Apache Seata Server](https://seata.apache.org/download/seata-server/) 和 MySQL 8。在两份 `seata.yaml` 中核对事务组、集群和 TC 地址。示例默认使用 `127.0.0.1:8091`。
2. 为两个服务各准备一个独立空库。在各自库中执行 [undo_log.sql](undo_log.sql)，再分别执行 [订单建表脚本](order-service/schema.sql)和[库存建表脚本](stock-service/schema.sql)。库存初值为 10。
3. 在两个终端设置相同的 `GBL_BUSINESS_BRANCH_TOKEN`，使用至少 24 个字符的随机字符串。各自设置 `GBL_DATASOURCE_DSN`，例如 `user:password@tcp(127.0.0.1:3306)/orders?parseTime=true&timeout=3s`。为库存服务换成它自己的账号和库名。SDK 的资源标识可能含有明文密码，请用隔离测试账号，保护客户端和 TC 日志。
4. 使用工作区配套 CLI，先在 `stock-service` 运行 `gbl run .`，再在 `order-service` 运行同一命令。只在隔离开发环境中使用此明文 HTTP 示例。

```sh
curl -i -X POST http://127.0.0.1:9831/orders/1/2
curl -i -X POST http://127.0.0.1:9831/orders/2/9
curl -i -X POST http://127.0.0.1:9831/orders/1/2
```

首次下单返回 200。第二笔库存不足，第三笔订单号重复，均返回 409。等二阶段结束后，订单库中只有订单 1，库存库中剩余 8 件。重复下单由订单表主键阻止，接口会返回冲突。结果未确认时先核对原订单。

## 重现真实联调

[验收测试](acceptance/seata_test.go)要求专用的本机 MySQL 实例和 Seata Server。测试账号需有创建和删除以 `gblseata` 开头的临时数据库及操作库内表的权限。测试只删除本次成功创建的两个随机库。测试通过代理模拟回执丢失，并强制终止自己启动的订单进程。请勿连接业务环境。

从本目录执行以下 PowerShell 命令，使用专用测试账号替换占位值。两个服务在独立临时目录运行，测试自动注入端口、服务凭据和库名。

```powershell
$bin = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $bin | Out-Null
foreach ($service in 'stock-service','order-service') {
    Push-Location $service
    try { gbl build -tags=gbl_acceptance -o "$bin/$service.exe" . } finally { Pop-Location }
}
$env:GBL_SEATA_BIN = $bin
$env:GBL_SEATA_TEST_PANIC = '1'
$env:GBL_SEATA_TC = '127.0.0.1:8091'
$env:GBL_SEATA_TEST_DSN = 'user:password@tcp(127.0.0.1:3306)/?parseTime=true&timeout=3s'
go test -v -count=1 -timeout 100s ./acceptance
```

在 Windows amd64、Go 1.27.5、Seata Go v2.2.0、Seata Server 2.6.0（file 存储）、JDK 17 和 MySQL 8.0.46 上已验证以下场景。

| 场景 | 检查结果 |
| --- | --- |
| 正常提交 | 两库的 `undo_log` 记录了同一个 TC 签发的 XID。提交完成后订单 1 笔，库存 8 件。 |
| 库存不足 | 已写入的订单被回滚。 |
| 两个本地事务已提交，代理返回 503 | 两库均恢复到故障前的数据。 |
| 订单号重复 | 未再次调用库存服务。 |
| 写入两库后，无 error 的 Mapper 触发重复主键 | 两库回滚，外层捕获原始 MySQL 1062 错误。此故障路由只编入带 `gbl_acceptance` 标签的测试程序。 |
| 两个本地事务提交后，订单服务在全局决策前崩溃 | 重启订单服务，TC 超时后回滚两库。订单数从 2 恢复到 1，库存从 4 恢复到 8。 |

这次验证使用单个 TC 和同一 MySQL 实例中的两个独立库。TC 高可用、跨主机故障和消息投递一致性未纳入本次验收。详见[适配器说明](../../../cloud-alibaba/seata/README.md)。
