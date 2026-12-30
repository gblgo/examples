# Redis · 单机、主从、哨兵与集群

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · [Redis adapter / 适配器配置](https://github.com/gblgo/contrib/tree/main/cache/redis)

Start with an isolated Redis deployment and edit the matching profile to use its addresses. Boot loads [application.yaml](application.yaml) first. The profiles configure clients only. They do not provision Redis servers or replication.

先准备独立的 Redis 环境，再按实际地址修改对应的配置文件。Boot 先读取 [application.yaml](application.yaml)，再合并选中的环境配置。示例仅负责连接，Redis 服务、复制关系和哨兵监控组需预先建好。

| Profile | Configuration | Required services / 所需环境 |
| --- | --- | --- |
| Default / 默认 | [application.yaml](application.yaml) | One Redis instance / 单机 `127.0.0.1:6379` |
| `replica` | [application-replica.yaml](application-replica.yaml) | Primary / 主库 `6379`, replicas / 从库 `6380`, `6381` |
| `sentinel` | [application-sentinel.yaml](application-sentinel.yaml) | Sentinels / 哨兵 `26379–26381` monitoring / 监控 `mymaster` |
| `cluster` | [application-cluster.yaml](application-cluster.yaml) | Redis Cluster seeds / 集群种子 `7000–7002`, `db: 0` |

## Run · 启动

Run **one** command from this directory. Stop with Ctrl+C before switching profiles.

在当前目录任选一条命令。切换模式前按 Ctrl+C 停止应用。

```bash
gbl run .
gbl run . --gbl.profiles.active=replica
gbl run . --gbl.profiles.active=sentinel
gbl run . --gbl.profiles.active=cluster
```

Use `GBL_CACHE_REDIS_ADDR` only for the standalone primary. For data nodes use `GBL_CACHE_REDIS_USERNAME` and `GBL_CACHE_REDIS_PASSWORD`. Sentinel uses separate `GBL_CACHE_REDIS_SENTINEL_USERNAME` and `GBL_CACHE_REDIS_SENTINEL_PASSWORD`.

`GBL_CACHE_REDIS_ADDR` 只用于单机或固定主从的主库，切到哨兵或集群前请清除该覆盖项。数据节点与哨兵使用各自的凭据，避免将密码写入示例文件。

## Observe routing · 观察读写路径

```bash
curl -i http://127.0.0.1:9823/users/42
curl -i http://127.0.0.1:9823/users/42/primary
curl -i -X DELETE http://127.0.0.1:9823/users/42
curl -i http://127.0.0.1:9823/users/42/primary
```

1. `GET /users/42` reads according to the profile. On a miss it stores `user-42` on the primary for one minute and logs `Redis cache filled`. Only keys under `gbl:demo:users:` are used.
2. `GET /users/42/primary` reads directly from the primary without a refill. Expect `user-42`.
3. `DELETE /users/42` returns `1` for the cached value. The next primary read returns HTTP 404 and `cache miss`. A Redis error returns HTTP 503.

普通查询按配置选读节点。未命中时向主节点写入 `user-42`，有效期一分钟，同时由 GBL 记录回填日志。第二次请求强制读主。删除后返回实际删除数量，最后一次读主返回 404，且不会回填。访问 Redis 失败时返回 503。

For a read-splitting check, refill the key, wait for replication and repeat the first request. Compare `cmdstat_get` in `redis-cli -p <port> INFO commandstats` on each node before and after. Static replicas alternate. Cluster reads use the matching slot. Set `read-from-replicas: false` to read only primaries.

验证读写分离时，先回填并等待同步，再连续请求普通查询接口。比较各节点 `INFO commandstats` 中的 `cmdstat_get` 增量。固定主从会轮询副本，集群只会读对应槽位的节点。副本可能短暂返回旧值或未命中，要求写后立即可见时用 `redis.GetPrimary`。

In a dedicated Sentinel test deployment, perform a planned failover, wait for a new primary and repeat the four requests without restarting GBL. A brief error during promotion is possible. Fixed addresses do not track promotions.

在隔离的哨兵测试环境执行计划切主，确认新主节点就绪后，不重启应用再次执行上述四次请求。切换期间可能短暂失败。固定主从模式需手动更新地址。

## Cluster failover · 集群主节点故障转移

Run the `cluster` profile against a disposable [Redis Cluster](https://redis.io/docs/latest/operate/oss_and_stack/management/scaling/) with three primaries and three replicas. Start with an empty demo key. Use a surviving seed for the commands below. Substitute your own ports. The key expires after one minute.

在隔离的 [Redis Cluster](https://redis.io/docs/latest/operate/oss_and_stack/management/scaling/) 三主三从环境使用 `cluster` 配置，先确保示例键不存在。下列命令使用仍在线的入口节点，端口按实际部署调整。示例键在一分钟后过期。

For a new local cluster, first start six empty Redis processes with `cluster-enabled yes`, one directory and port per process. Run the following command once. Skip it for an existing cluster.

本机新建集群时，先启动六个空 Redis 实例，启用 `cluster-enabled yes`，每个进程使用独立目录和端口。下面的建群命令只需执行一次，已有集群跳过此步。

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

确认副本已同步该键，再停掉持有对应槽的主进程。重新查看 `CLUSTER NODES`，等原副本接管该槽且 `CLUSTER INFO` 返回 `cluster_state:ok`。保持应用运行，在键过期前执行下列验证。

```sh
curl http://127.0.0.1:9823/users/42/primary
curl -X DELETE http://127.0.0.1:9823/users/42
curl -i http://127.0.0.1:9823/users/42/primary
curl http://127.0.0.1:9823/users/42
```

In the local run, the community Windows MSYS2 build of Redis 8.12.2 moved slot 6145 from 7001 to 7003. The responses were `user-42`, `1`, HTTP 404 and `user-42`. Restarting 7001 with its original node configuration made it a replica of 7003. Confirm the new relationship using `INFO replication`. Slot owners and election time can vary. Asynchronous replication can lose the most recent writes.

本次使用 Redis 8.12.2 的 Windows MSYS2 社区构建版，实测槽 6145 从 7001 切换至 7003。响应依次为 `user-42`、`1`、HTTP 404 和 `user-42`。使用原节点配置重启 7001 后，通过 `INFO replication` 确认它已成为 7003 的副本。实际槽分配和选举耗时可能不同，异步复制可能丢失尚未同步的写入。
