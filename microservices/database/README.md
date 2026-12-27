# 数据库示例

默认使用 SQLite 内存库，重启后数据清空。示例依赖同一工作区的 GBL、Boot、CLI 和 Contrib，需 Go 1.27、CGO 及 C 编译器。安装工作区 CLI 后，在本目录执行 `gbl run .`。

另开终端运行以下命令。Windows PowerShell 可使用 `curl.exe`。

```sh
curl -X PUT http://127.0.0.1:9841/users/42/Ada
curl http://127.0.0.1:9841/users/42
curl -X PATCH http://127.0.0.1:9841/users/42/Grace
curl http://127.0.0.1:9841/count
```

前两个请求均返回 `{"id":42,"name":"Ada"}`。PATCH 通过 `@Transactional` 调用自定义 `@Update`，然后用 `GetByID` 在同一事务里读回 Grace。空库开始时，最后的 `Count()` 返回 `1`。按 Ctrl+C 退出。

在本目录执行 `gbl test -tags=gbl_acceptance -race -count=1 -v .`。测试使用 SQLite 内存库，覆盖 BaseMapper、四种 SQL 注解、错误被处理后提交、返回错误回滚、手动和自动 panic 回滚、嵌套保存点。直接运行 `go test` 不会生成代理。

## 切换数据库

示例导入了三种方言。切换时设置下列环境变量并重新启动。请使用独立测试库，示例首次访问会创建 `gbl_demo_users` 表，并写入指定的用户记录。外部数据库中的记录会保留。

| 数据库 | GBL_DATASOURCE_DRIVER | GBL_DATASOURCE_DSN 示例 |
| --- | --- | --- |
| MySQL | `mysql` | `user:password@tcp(127.0.0.1:3306)/gbl_test?parseTime=true&timeout=3s` |
| PostgreSQL | `pgx` | `host=127.0.0.1 user=user password=password dbname=gbl_test connect_timeout=3` |
| SQLite | `sqlite3` | `:memory:` |

实际应用只需引入使用的方言。参阅 [原生 SQL](../../../contrib/database/README.md) 和 [GORM](../../../contrib/orm/gorm/README.md)。
