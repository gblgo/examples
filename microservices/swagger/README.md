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

Use these public documentation routes only in development. Stop with Ctrl+C.

公开文档路由仅用于开发环境。按 Ctrl+C 停止服务。
