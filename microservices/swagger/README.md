# Swagger UI + OpenAPI · 接口文档

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · Go 1.27+

Run `gbl run .` and visit [Swagger UI](http://127.0.0.1:9824/swagger). Try the following requests in a second Bash terminal or use **Try it out** in the UI.

执行 `gbl run .`，打开 [Swagger UI](http://127.0.0.1:9824/swagger)。在另一个 Bash 终端执行以下请求，也可以在页面中选择 **Try it out**。

```bash
curl -fsS http://127.0.0.1:9824/openapi.json
curl -fsS "http://127.0.0.1:9824/products/42?locale=zh"
curl -fsS -H "Content-Type: application/json" -d '{"sku":"tea","quantity":2}' http://127.0.0.1:9824/quotes
curl -fsS -H "Content-Type: application/json" -d '{"id":1001,"username":"张三","active":true}' http://127.0.0.1:9824/users/preview
curl -fsS http://127.0.0.1:9824/health
```

- `GET /products/{id}` shows the title, description, product group, parameter names, examples and success status. 商品查询展示接口标题、说明、分组、参数示例和成功响应。
- `POST /quotes` overrides the quantity description using `@Param` while keeping the numeric field example. The response echoes the supplied quote. 报价接口用注解覆盖数量说明，保留字段示例 2，返回输入的报价信息。
- `POST /users/preview` uses only `doc` and `example` tags. Send `id`, `username` and `active`. The JSON response uses `Id`, `Username` and `Active`. 用户预览无需 `json` 标签，输入按首字母小写绑定，输出保留 Go 字段名。
- `GET /health` returns `ok` even though `@Hidden` omits it from the document. 隐藏文档条目不会关闭路由，访问控制需另外配置。

## Shared models · 模型复用

Open `/openapi.json` in the [Swagger example](https://github.com/gblgo/examples/tree/main/microservices/swagger). The response for `GET /users` references `UserPage`, whose `Items.items` points to `#/components/schemas/User`. Compare it with `POST /users/preview`, which uses the same response model.

打开 [Swagger 示例](https://github.com/gblgo/examples/tree/main/microservices/swagger) 的 `/openapi.json`。`GET /users` 的响应引用 `UserPage`，其中 `Items.items` 指向 `#/components/schemas/User`。对比 `POST /users/preview`，两个接口复用同一响应模型。

```bash
curl -fsS http://127.0.0.1:9824/users
```

## Reserved routes · 保留路由

Try changing `@Get("/health")` in [main.go](main.go) to `@Post("/swagger/health")` and restart with `gbl run .`. Startup fails even with `@Hidden`. Restore the original annotation before continuing.

将 [main.go](main.go) 中的 `@Get("/health")` 临时改为 `@Post("/swagger/health")`，重新执行 `gbl run .`。即使保留 `@Hidden`，启动仍会失败。验证后改回原注解。

```text
gbl: route [POST /swagger/health] conflicts with a reserved Swagger endpoint (gbl.swagger.path=/swagger)
```

Every HTTP method must avoid the UI path and its descendants, plus the exact document path. Parameterized routes also count. Change `gbl.swagger.path` and `gbl.swagger.document-path` to move the reservations, or set `gbl.swagger.enabled: false` to release them.

所有 HTTP 方法都需避开 UI 路径、其全部子路径和文档文件的精确路径，动态路由也会检查。调整 `gbl.swagger.path` 和 `gbl.swagger.document-path` 可移动保留范围，设置 `gbl.swagger.enabled: false` 可解除保留。

Use these public documentation routes only in development. Stop with Ctrl+C.

公开文档路由仅用于开发环境。按 Ctrl+C 停止服务。
