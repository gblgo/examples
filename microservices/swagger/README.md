# Swagger UI + OpenAPI · 接口文档

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · Go 1.27+

Run `gbl run .` and visit [Swagger UI](http://127.0.0.1:9824/swagger). Try the following requests in a second Bash terminal or use **Try it out** in the UI.

执行 `gbl run .`，打开 [Swagger UI](http://127.0.0.1:9824/swagger)。在另一个 Bash 终端执行以下请求，也可以在页面中选择 **Try it out**。

```bash
curl -fsS http://127.0.0.1:9824/openapi.json
curl -fsS "http://127.0.0.1:9824/products/42?locale=zh"
curl -fsS -H "Content-Type: application/json" -d '{"sku":"tea","quantity":2}' http://127.0.0.1:9824/quotes
```

The OpenAPI 3.0.3 document describes `/products/{id}` and `/quotes`. The GET returns `{"id":42,"locale":"zh"}`. The POST echoes the decoded quote without storing it. The UI assets are embedded in the binary.

OpenAPI 3.0.3 文档列出 `/products/{id}` 与 `/quotes`。GET 返回 `{"id":42,"locale":"zh"}`，POST 返回解析后的报价请求，数据不落库。前端资源已嵌入可执行文件。

Use these public documentation routes only in development. Stop with Ctrl+C.

公开文档路由仅用于开发环境。按 Ctrl+C 停止服务。
