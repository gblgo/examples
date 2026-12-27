# GBL with standalone Redis

Run `gbl run .` in this directory using the CLI built from the workspace. The default Redis endpoint is `127.0.0.1:6379`. Use `GBL_CACHE_REDIS_ADDR` and `GBL_CACHE_REDIS_PASSWORD` to supply the address and password of a dedicated test instance.

Open `http://127.0.0.1:9823/users/42`. The first request generates `user-42` and caches it for one minute. Subsequent requests read the cached value until it expires. The example uses only keys prefixed with `gbl:demo:users:`. Press Ctrl+C to stop.

The [Redis adapter](https://github.com/lutme/contrib/blob/main/cache/redis/README.md) manages the connection pool, startup and readiness checks, and shutdown. Local tests with Memurai for Redis 8.2.0.0 and go-redis v9.24.1 covered reads, writes, expiration, deletion, request cancellation and shutdown. The adapter supports a single endpoint.
