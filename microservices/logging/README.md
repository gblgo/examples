# Zap + Lumberjack · 日志与轮转

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · Go 1.27+

Run `gbl run .` here. From another terminal send a request and inspect `logs/app.log` in this directory.

在当前目录执行 `gbl run .`，从另一个终端发起请求，再查看当前目录的 `logs/app.log`。

```bash
curl http://127.0.0.1:9821/orders/42
```

Expect `ok`, a JSON banner record, an `Order requested` event with `orderId=42` and `email=[REDACTED]`, and an HTTP event with route `/orders/{id}`. The console banner stays plain. The file rotates at 10 MiB and keeps up to three compressed backups for seven days.

接口返回 `ok`。文件中包含启动横幅、脱敏的订单事件以及使用路由模板的访问记录。控制台保留纯文本横幅。单个文件上限为 10 MiB，压缩备份最多保留 3 份、最长保留 7 天。

Stop with Ctrl+C. The generated `logs/` directory is ignored by Git.

按 Ctrl+C 停止服务。Git 会忽略生成的 `logs/` 目录。
