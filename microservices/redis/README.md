# Redis standalone, replicas, Sentinel and Cluster

[Prepare the workspace](../README.md#run-from-sibling-checkouts) · [Redis adapter](https://github.com/gblgo/contrib/tree/main/cache/redis)

Start with an isolated Redis deployment and edit the matching profile to use its addresses. Boot loads [application.yaml](application.yaml) first. The profiles configure clients only. They do not provision Redis servers or replication.

| Profile | Configuration | Required services |
| --- | --- | --- |
| Default | [application.yaml](application.yaml) | One Redis instance at `127.0.0.1:6379` |
| `replica` | [application-replica.yaml](application-replica.yaml) | Primary on port `6379`, replicas on ports `6380` and `6381` |
| `sentinel` | [application-sentinel.yaml](application-sentinel.yaml) | Sentinels on ports `26379–26381` monitoring `mymaster` |
| `cluster` | [application-cluster.yaml](application-cluster.yaml) | Redis Cluster seeds on ports `7000–7002`, `db: 0` |

## Run

Run **one** command from this directory. Stop with Ctrl+C before switching profiles.

```bash
gbl run .
gbl run . --gbl.profiles.active=replica
gbl run . --gbl.profiles.active=sentinel
gbl run . --gbl.profiles.active=cluster
```

Use `GBL_CACHE_REDIS_ADDR` only for the standalone primary. For data nodes use `GBL_CACHE_REDIS_USERNAME` and `GBL_CACHE_REDIS_PASSWORD`. Sentinel uses separate `GBL_CACHE_REDIS_SENTINEL_USERNAME` and `GBL_CACHE_REDIS_SENTINEL_PASSWORD`.

## Observe routing

```bash
curl -i http://127.0.0.1:9823/users/42
curl -i http://127.0.0.1:9823/users/42/primary
curl -i -X DELETE http://127.0.0.1:9823/users/42
curl -i http://127.0.0.1:9823/users/42/primary
```

1. `GET /users/42` reads according to the profile. On a miss it stores `user-42` on the primary for one minute and logs `Redis cache filled`. Only keys under `gbl:demo:users:` are used.
2. `GET /users/42/primary` reads directly from the primary without a refill. Expect `user-42`.
3. `DELETE /users/42` returns `1` for the cached value. The next primary read returns HTTP 404 and `cache miss`. A Redis error returns HTTP 503.

For a read-splitting check, refill the key, wait for replication and repeat the first request. Compare `cmdstat_get` in `redis-cli -p <port> INFO commandstats` on each node before and after. Static replicas alternate. Cluster reads use the matching slot. Replicas may return stale values or miss a recent write. Use `redis.GetPrimary` for read-after-write consistency. Set `read-from-replicas: false` to read only primaries.

In a dedicated Sentinel test deployment, perform a planned failover, wait for a new primary and repeat the four requests without restarting GBL. A brief error during promotion is possible. Fixed addresses do not track promotions.

## Cluster failover

Run the `cluster` profile against a disposable [Redis Cluster](https://redis.io/docs/latest/operate/oss_and_stack/management/scaling/) with three primaries and three replicas. Start with an empty demo key. Use a surviving seed for the commands below. Substitute your own ports. The key expires after one minute.

For a new local cluster, first start six empty Redis processes with `cluster-enabled yes`, one directory and port per process. Run the following command once. Skip it for an existing cluster.

```sh
redis-cli --cluster create 127.0.0.1:7000 127.0.0.1:7001 127.0.0.1:7002 \
  127.0.0.1:7003 127.0.0.1:7004 127.0.0.1:7005 --cluster-replicas 1
```

```sh
curl http://127.0.0.1:9823/users/42
redis-cli -p 7000 CLUSTER KEYSLOT gbl:demo:users:42
redis-cli -p 7000 CLUSTER NODES
redis-cli -p 7000 CLUSTER INFO
```

Confirm that the replica has the value before stopping the primary that owns the slot. Check `CLUSTER NODES` again until the former replica owns that slot and `CLUSTER INFO` reports `cluster_state:ok`. Leave the application running. Complete the checks before expiry.

```sh
curl http://127.0.0.1:9823/users/42/primary
curl -X DELETE http://127.0.0.1:9823/users/42
curl -i http://127.0.0.1:9823/users/42/primary
curl http://127.0.0.1:9823/users/42
```

In the local run, the community Windows MSYS2 build of Redis 8.12.2 moved slot 6145 from 7001 to 7003. The responses were `user-42`, `1`, HTTP 404 and `user-42`. Restarting 7001 with its original node configuration made it a replica of 7003. Confirm the new relationship using `INFO replication`. Slot owners and election time can vary. Asynchronous replication can lose the most recent writes.
