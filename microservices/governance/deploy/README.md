# Run the two services with Docker or Kubernetes

The order service calls the user service at `user-service:8080`. Compose or Kubernetes resolves the name through DNS. Both containers use the files in `config/` and can run without Nacos or an observability backend. Only the order service needs to be accessible from your machine.

## Build and start with Docker Compose

Run these commands from `examples/microservices/governance/deploy`. You need Go 1.27, the GBL modules in the same workspace, Docker with Linux container support and Compose. Until the GBL modules are published at `v0.2.0`, use `go env GOWORK` to verify that the CLI and both services resolve their dependencies through the workspace root's `go.work` file.

`v0.2.0` 发布前，请按[工作区说明](../../README.md#run-from-sibling-checkouts)构建本地 CLI，并通过 `go env GOWORK` 确认两个服务使用同一个 `go.work`。

```sh
go run ./build
docker compose up -d --build --wait
docker compose ps
curl -fsS -H "X-Request-Id: demo-42" http://127.0.0.1:9811/orders/42/user
```

Expect `{"id":42,"requestId":"demo-42"}`. Use `curl.exe` in Windows PowerShell. If the port is busy, set `ORDER_PORT`, restart the services and use the new port in the request. Run `docker compose down` when finished.

The build program compiles the workspace CLI, then uses it to generate proxies and build Linux executables. It targets the host architecture by default and supports amd64 and arm64. If the build host, Docker platform and nodes differ, specify the target with a command such as `go run ./build -arch arm64` and set `DOCKER_DEFAULT_PLATFORM` to the matching platform, such as `linux/arm64`. Repeat the build and startup commands after changing Go code.

## Deploy to Kubernetes

Reuse the images built above. For Kubernetes alone, run `go run ./build` and `docker compose build` first. Check that `kubectl config current-context` points to your test cluster. Load both images on every eligible node using one of the following methods.

- For an existing default kind cluster, run `kind load docker-image gbl-user-service:demo gbl-order-service:demo`.
- For K3s, run `docker save -o gbl-demo.tar gbl-user-service:demo gbl-order-service:demo`, copy the archive to each node and run `sudo k3s ctr images import gbl-demo.tar` there. You can remove the archive after import.

Use a dedicated test namespace. The cluster must support `preStop.sleep`. If Compose is using port 9811, run `docker compose down` first.

```sh
kubectl create namespace gbl-demo
kubectl -n gbl-demo apply -k k8s
kubectl -n gbl-demo rollout status deployment/user-service
kubectl -n gbl-demo rollout status deployment/order-service
kubectl -n gbl-demo get pods,svc
kubectl -n gbl-demo port-forward --address 127.0.0.1 svc/order-service 9811:8080
```

Wait for `Forwarding from 127.0.0.1:9811`, then repeat the HTTP request above in another terminal. Both Services use ClusterIP, and each Deployment has two replicas. If you reimport images with the same names and tags, run `kubectl -n gbl-demo rollout restart deployment/user-service deployment/order-service` so new Pods use them.

## Verify the deployment

Run `sh verify.sh` in the deployment directory. On Windows, use Git Bash with curl or wget. The script checks `/livez`, `/readyz`, `/orders/42/user` and `/async/42` in order. It also verifies header propagation for both application requests.

- **Graceful shutdown.** With Compose running, request `/orders/0/user`. Within two seconds, run `docker compose stop order-service` in another terminal. The request should complete with user 0. Run `docker compose up -d --wait` to restore the service.
- **Rolling updates.** From a host that can reach the cluster Service, replace the placeholder in `sh verify.sh http://<order-service-cluster-ip>:8080 60` with the order service's ClusterIP and run the command. Restart the two Deployments one at a time, waiting for each with `rollout status`. Use the Service address for continuous checks because port forwarding ends when Kubernetes replaces the selected Pod.

The probes require the `gbl_deploy` build tag. `/livez` checks that the HTTP server responds. `/readyz` calls `boot.Health` and returns 503 until the service is ready. During a rolling update, Kubernetes can add one replica at a time and must keep two available. The termination sequence includes a 3-second pre-stop delay and 10 seconds for in-flight requests after SIGTERM, within a 20-second container grace period.

Press Ctrl+C to stop port forwarding. Run `kubectl -n gbl-demo delete -k k8s` to remove the example resources. If you created the namespace for this test and it contains no other resources, remove it with `kubectl delete namespace gbl-demo`.

## Local test results

Tests ran on a temporary Linux amd64 VM with Docker 28.3.3, Compose v2.36.2 and single-node K3s v1.32.8+k3s1. Both containers reported healthy. A slow request returned 200 during SIGTERM, and the order service exited with code 0 and restarted successfully. Both Deployments had two replicas. During simultaneous rolling restarts, all 240 checks against the ClusterIP passed over 60 rounds.

On a new offline cluster, wait for base image imports and CoreDNS readiness before deploying. The first run encountered a temporary pause image pull failure that resolved after the image import. A second run in a fresh namespace produced no warning events. These results cover a single-node cluster.
