# GBL Redis 单体示例

在本目录使用工作区构建的 CLI 执行 `gbl run .`。默认连接 `127.0.0.1:6379`。可以用 `GBL_CACHE_REDIS_ADDR` 和 `GBL_CACHE_REDIS_PASSWORD` 传入独立测试实例的地址和密码。

访问 `http://127.0.0.1:9823/users/42`。首次请求生成 `user-42` 并缓存一分钟，后续请求直接读取。示例只使用 `gbl:demo:users:` 前缀。按 Ctrl+C 退出。

[Redis 适配器](../../../contrib/cache/redis/README.md) 提供连接池、启动检查、就绪探测和自动关闭。工作区已用 Memurai for Redis 8.2.0.0 与 go-redis v9.24.1 验证读写、过期、删除、请求取消与关闭。当前支持单地址连接。
