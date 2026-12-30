# Logging and rotation with Zap and Lumberjack

[Prepare the workspace](../README.md#run-from-sibling-checkouts) · Go 1.27+

Run `gbl run .` here. From another terminal send a request and inspect `logs/app.log` in this directory.

```bash
curl http://127.0.0.1:9821/orders/42
```

Expect `ok`, a JSON banner record, an `Order requested` event with `orderId=42` and `email=[REDACTED]`, and an HTTP event with route `/orders/{id}`. The console banner stays plain. The file rotates at 10 MiB and keeps up to three compressed backups for seven days.

Stop with Ctrl+C. The generated `logs/` directory is ignored by Git.
