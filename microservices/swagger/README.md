# Swagger UI + OpenAPI

[Prepare the workspace](../README.md#run-from-sibling-checkouts) · Go 1.27+

Run `gbl run .` and visit [Swagger UI](http://127.0.0.1:9824/swagger). Try the following requests in a second Bash terminal or use **Try it out** in the UI.

```bash
curl -fsS http://127.0.0.1:9824/openapi.json
curl -fsS "http://127.0.0.1:9824/products/42?locale=zh"
curl -fsS -H "Content-Type: application/json" -d '{"sku":"tea","quantity":2}' http://127.0.0.1:9824/quotes
curl -fsS -H "Content-Type: application/json" -d '{"id":1001,"username":"Alice","active":true}' http://127.0.0.1:9824/users/preview
curl -fsS http://127.0.0.1:9824/health
```

- `GET /products/{id}` shows the title, description, product group, parameter names, examples and success status.
- `POST /quotes` overrides the quantity description using `@Param` while keeping the numeric field example `2`. The response echoes the supplied quote.
- `POST /users/preview` uses only `doc` and `example` tags. It requires no `json` tags. Send `id`, `username` and `active`. The JSON response uses `Id`, `Username` and `Active`.
- `GET /health` returns `ok` even though `@Hidden` omits it from the document. Configure access control separately.

## Shared models

Open `/openapi.json` in the [Swagger example](https://github.com/gblgo/examples/tree/main/microservices/swagger). The response for `GET /users` references `UserPage`, whose `Items.items` points to `#/components/schemas/User`. Compare it with `POST /users/preview`, which uses the same response model.

```bash
curl -fsS http://127.0.0.1:9824/users
```

## Reserved routes

Try changing `@Get("/health")` in [main.go](main.go) to `@Post("/swagger/health")` and restart with `gbl run .`. Startup fails even with `@Hidden`. Restore the original annotation before continuing.

```text
gbl: route [POST /swagger/health] conflicts with a reserved Swagger endpoint (gbl.swagger.path=/swagger)
```

Every HTTP method must avoid the UI path and its descendants, plus the exact document path. Parameterized routes also count. Change `gbl.swagger.path` and `gbl.swagger.document-path` to move the reservations, or set `gbl.swagger.enabled: false` to release them.

Use these public documentation routes only in development. Stop with Ctrl+C.
