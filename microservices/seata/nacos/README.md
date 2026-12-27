# Nacos 配置、服务发现与 Seata AT 示例

在 [Nacos 控制台](http://127.0.0.1:8080/next/) 选择 `public` 命名空间，在服务列表或配置列表按分组 `GBL_TX_DEMO` 筛选。

| 服务 | Data ID | 生效配置 |
| --- | --- | --- |
| [gbl-order-service](order-service/main.go) | [gbl-order-service.yaml](config/gbl-order-service.yaml) | [查看门店和最低库存](http://127.0.0.1:9851/config) |
| [gbl-stock-service](stock-service/main.go) | [gbl-stock-service.yaml](config/gbl-stock-service.yaml) | [查看仓库](http://127.0.0.1:9852/config) |

打开 [通过订单服务查询库存](http://127.0.0.1:9851/stock)。订单服务的 `@Client("gbl-stock-service")` 按服务名从 Nacos 选取健康实例，配置中没有静态库存地址。把 Nacos 库存配置中的 `warehouse` 改为另一个非空值并发布，刷新页面即可验证两个接口都读到新值。配置文件放在 `config/` 供首次发布使用，应用通过 `config.Bind` 读取和监听远程配置。

## 本地启动

本示例仅允许来自本机的 HTTP 请求。准备 Nacos（8848 和 9848）、Apache Seata Server（8091）及 MySQL 8。Seata 使用官方 Go SDK 连接 TC，Nacos 负责业务服务和配置。两个服务分别连接同一台 MySQL 实例上的两个数据库，各自使用独立的连接池和 AT 回滚日志。

| 服务 | 数据库 | 业务表 | AT 回滚日志 |
| --- | --- | --- | --- |
| gbl-order-service | `mall_order` | `gbl_nacos_orders` | `mall_order.gbl_nacos_undo_log` |
| gbl-stock-service | `mall_product` | `gbl_nacos_stock` | `mall_product.gbl_nacos_undo_log` |

首次运行时先确认两个数据库已存在，且没有同名演示表。用具有两个库建表权限的账号执行一次 [schema.sql](schema.sql)。脚本通过 `USE` 切换数据库，为库存设置初始值 10。旧版单库示例的数据不会迁移或删除。

在两个应用的进程环境中设置以下变量，使用同一个随机分支令牌。只运行配置发布和检查命令时仅需要 Nacos 凭据。

| 变量 | 含义 |
| --- | --- |
| `GBL_CLOUD_NACOS_USERNAME`、`GBL_CLOUD_NACOS_PASSWORD` | 本机 Nacos 账号与密码 |
| `MALL_ORDER_DSN` | 订单进程使用 `user:password@tcp(127.0.0.1:3306)/mall_order?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&timeout=4s` |
| `MALL_PRODUCT_DSN` | 库存进程使用 `user:password@tcp(127.0.0.1:3306)/mall_product?parseTime=true&loc=Asia%2FShanghai&charset=utf8mb4&timeout=4s` |
| `GBL_BUSINESS_BRANCH_TOKEN` | 两个服务共用的随机字符串，至少 24 个字符，用于库存写接口校验 |

启动前清除旧的 `GBL_DATASOURCE_DSN` 环境变量，避免它覆盖分库配置。不要把数据库密码或服务令牌发布到 Nacos。Seata Go v2.2.0 的 AT 资源标识可能包含 DSN 凭据，请在隔离环境使用低权限账号并保护进程和 TC 日志。

1. 在本目录运行 `go run ./cmd/demo publish`，通过 Nacos 官方 SDK 发布并回读示例文档。遇到已有的非空配置会保留原内容。
2. 在 `stock-service` 目录执行 `gbl run .`，再在 `order-service` 目录执行 `gbl run .`。使用本工作区生成的 GBL CLI。
3. 在本目录运行 `go run ./cmd/demo status`，核对配置和两个本地实例的健康状态。

## 提交与回滚

下单时，订单服务使用 `@GlobalTransactional` 新建全局事务，先向 `mall_order` 写入订单，再调用库存服务。库存服务校验内部令牌和 XID 后，在 `@Transactional` 中扣减 `mall_product` 的库存。两个分支均已本地提交后，订单服务检查最低库存。若低于保留量，订单服务主动触发 `panic`，Seata 回滚两个分支，外层 HTTP 接口捕获该业务异常并返回 409。

为了验证分库，示例在全局决策前通过 [ReadBranch](internal/shop/shop.go) 分别在两个库中按同一个 XID 查询已提交的 AT 日志，核对实际库名及两个不同的分支号。成功响应中包含 `xid`、`orderBranch` 和 `stockBranch`。触发最低库存限制时，响应中的 `beforeRollback` 是回滚前的快照。额外的查日志操作仅用于演示。

在初始库存 10、最低库存 2 的新环境中，可以用以下请求手动验证。单号必须未被占用。

```sh
curl -i -X POST http://127.0.0.1:9851/orders/1001/2
curl -i -X POST http://127.0.0.1:9851/orders/1002/9
curl -i -X POST http://127.0.0.1:9851/orders/1003/7
curl http://127.0.0.1:9851/stock
curl http://127.0.0.1:9851/orders/1001
```

第一笔成功，第二笔库存不足，第三笔在扣减后触发最低库存限制。后两次返回 409。最终只保留第一笔，库存为 8。

等 Seata 二阶段完成后，可直接查询两个库。第三笔的回滚前快照显示库存为 1，实际库存应已恢复到 8，订单 1003 不存在。没有其他进行中的交易时，两张日志表的记录数都应为 0。

```sql
SELECT id, quantity FROM mall_order.gbl_nacos_orders WHERE id IN (1001, 1002, 1003);
SELECT available FROM mall_product.gbl_nacos_stock WHERE id = 1;
SELECT COUNT(*) FROM mall_order.gbl_nacos_undo_log;
SELECT COUNT(*) FROM mall_product.gbl_nacos_undo_log;
```

### 自动验收

用默认示例配置并确认库存至少为 4。在本目录执行下列 PowerShell 命令。测试会临时修改仓库名并用 Nacos CAS 恢复原值，验证重复订单、库存不足和两分支回滚。每次成功执行会保留一笔新订单并消耗两件演示库存。测试不启动或关闭服务。

```powershell
$env:GBL_NACOS_DEMO_E2E = '1'
go test -v -count=1 -timeout 135s ./cmd/demo
```

仅验收跨库事务时，保留上述环境变量，将测试命令换为 `go test -v -count=1 -timeout 135s -run '^TestTransactions$' ./cmd/demo`。该用例不修改 Nacos 配置，会打印每次全局决策前的 XID、两个库的分支号及库存。
