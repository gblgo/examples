# Debug two services · 双服务联合调试

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · Go 1.27+

Open this module with the matching GBL plugin. In [orders/application.yaml](orders/application.yaml), try completion on an empty line under `gbl.cloud.client`. Undo the edit before running. No registry is required.

使用配套 GBL 插件打开本模块。在 [orders/application.yaml](orders/application.yaml) 的 `gbl.cloud.client` 下新起一行体验补全，运行前撤销试写内容。示例使用静态地址，无需注册中心。

1. Set breakpoints on `inventory.Get(id)` in [orders](orders/main.go) and the return in [inventory](inventory/main.go). 在订单客户端调用和库存返回语句设置断点。
2. Select both packages in **GoLand → Tools → GBL → Debug Services** or **VS Code → GBL: Debug Services**. 同时选择两个包，等待 9825 和 9826 两个端口就绪。
3. Send a request, continue at each breakpoint and inspect `id` in both sessions. 发起请求，依次继续执行，在两边检查 `id`。

```bash
curl http://127.0.0.1:9825/orders/42
```

Expect `{"id":42,"available":12}`. Resume within the two-minute client timeout. **Stop Debugging Services** ends the group.

应返回 `{"id":42,"available":12}`。客户端超时为两分钟，请及时继续执行。使用 **Stop Debugging Services** 结束本组调试。

For a terminal-only check, run `gbl run .` from `inventory/` and `orders/` in separate terminals. Stop each with Ctrl+C.

仅验证调用时，分别在 `inventory/` 和 `orders/` 目录运行 `gbl run .`，各按 Ctrl+C 停止。
