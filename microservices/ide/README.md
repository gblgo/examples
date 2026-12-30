# Debug two services

[Prepare the workspace](../README.md#run-from-sibling-checkouts) · Go 1.27+

Open this module with the matching GBL plugin. In [orders/application.yaml](orders/application.yaml), try completion on an empty line under `gbl.cloud.client`. Undo the edit before running. No registry is required.

1. Set breakpoints on `inventory.Get(id)` in [orders](orders/main.go) and the return in [inventory](inventory/main.go).
2. Select both packages in **GoLand → Tools → GBL → Debug Services** or **VS Code → GBL: Debug Services**. Wait for both services to listen on ports 9825 and 9826.
3. Send a request, continue at each breakpoint and inspect `id` in both sessions.

```bash
curl http://127.0.0.1:9825/orders/42
```

Expect `{"id":42,"available":12}`. Resume within the two-minute client timeout. **Stop Debugging Services** ends the group.

For a terminal-only check, run `gbl run .` from `inventory/` and `orders/` in separate terminals. Stop each with Ctrl+C.
