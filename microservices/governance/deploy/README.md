# 用 Docker 或 Kubernetes 运行双服务示例

订单服务通过 `user-service:8080` 调用用户服务，地址由 Compose 或 Kubernetes 的 DNS 解析。两个容器都使用 `config/` 下的配置，不需要运行 Nacos 或观测后端。本机只需访问订单服务。

## 构建并用 Docker Compose 启动

在本工作区的 `examples/microservices/governance/deploy` 目录执行。需要 Go 1.27、同级工作区里的 GBL 各模块、支持 Linux 容器的 Docker 和 Compose。在候选版本发布前，请用 `go env GOWORK` 确认启用工作区根目录的 `go.work`，以便 CLI 和两个示例都能找到配套源码。

```sh
go run ./build
docker compose up -d --build --wait
docker compose ps
curl -fsS -H "X-Request-Id: demo-42" http://127.0.0.1:9811/orders/42/user
```

预期返回 `{"id":42,"requestId":"demo-42"}`。在 Windows PowerShell 中请用 `curl.exe`。端口冲突时，设置环境变量 `ORDER_PORT` 后重新启动，并相应修改请求端口。结束后执行 `docker compose down`。

构建程序先编译工作区的 GBL CLI，再用它生成代理并构建 Linux 可执行文件。默认目标为本机架构，支持 amd64 和 arm64。构建机、Docker 平台和节点架构不同时，用 `go run ./build -arch arm64` 等命令指定目标，并把 Docker 的 `DOCKER_DEFAULT_PLATFORM` 设为对应平台，例如 `linux/arm64`。修改 Go 代码后需要重新执行构建和启动命令。

## 部署到 Kubernetes

沿用刚才的镜像。只运行 Kubernetes 时，先执行 `go run ./build` 和 `docker compose build`。确认 `kubectl config current-context` 指向测试集群，并将两个镜像导入所有可能调度到的节点。以下任选一种方式。

- 本机已有默认的 kind 集群时，运行 `kind load docker-image gbl-user-service:demo gbl-order-service:demo`。
- 使用 K3s 时，运行 `docker save -o gbl-demo.tar gbl-user-service:demo gbl-order-service:demo`，把文件复制到每个节点并执行 `sudo k3s ctr images import gbl-demo.tar`。导入后可清理归档。

使用独立的测试命名空间。集群需支持 `preStop.sleep`。如果 Compose 正在占用 9811，先执行 `docker compose down`。

```sh
kubectl create namespace gbl-demo
kubectl -n gbl-demo apply -k k8s
kubectl -n gbl-demo rollout status deployment/user-service
kubectl -n gbl-demo rollout status deployment/order-service
kubectl -n gbl-demo get pods,svc
kubectl -n gbl-demo port-forward --address 127.0.0.1 svc/order-service 9811:8080
```

等到显示 `Forwarding from 127.0.0.1:9811`，另开终端执行上面的请求。两个 Service 均为 ClusterIP，每个 Deployment 各有两个副本。若重新导入了同名同标签的镜像，需执行 `kubectl -n gbl-demo rollout restart deployment/user-service deployment/order-service` 让新 Pod 使用它们。

## 验收

部署目录下运行 `sh verify.sh`（Windows 可用 Git Bash，需 curl 或 wget）。脚本依次校验 `/livez`、`/readyz`、`/orders/42/user` 和 `/async/42`，并检查两条业务请求各自的请求头是否透传。

- **优雅停机**　在 Compose 下请求 `/orders/0/user`，在两秒内从另一个终端执行 `docker compose stop order-service`。请求应正常返回用户 0。执行 `docker compose up -d --wait` 恢复服务。
- **滚动更新**　在可访问集群 Service 的环境中执行 `sh verify.sh http://<订单服务的ClusterIP>:8080 60`，同时依次重启两个 Deployment，每次用 `rollout status` 等待完成。端口转发会绑定到单个 Pod，该 Pod 被替换时转发会断开，因此连续验收要走 Service 地址。

探针仅在构建标签 `gbl_deploy` 下启用。`/livez` 验证 HTTP 服务响应，`/readyz` 调用 `boot.Health`，未就绪时返回 503。Kubernetes 滚动更新时一次最多增加一个副本，要求保留两个可用副本。终止前等待 3 秒，服务收到 SIGTERM 后有 10 秒完成在途请求，容器的总宽限期为 20 秒。

按 Ctrl+C 结束端口转发。执行 `kubectl -n gbl-demo delete -k k8s` 清理示例资源。如果命名空间是本次新建且没有其他资源，可用 `kubectl delete namespace gbl-demo` 清理它。

## 本地验收记录

在临时 Linux amd64 虚拟机上实测 Docker 28.3.3、Compose v2.36.2 和单节点 K3s v1.32.8+k3s1。两个容器均健康，SIGTERM 期间的慢请求返回 200，订单服务以 0 退出并成功重启。两组 Deployment 各有两个副本，同时滚动重启期间对 ClusterIP 运行 60 轮共 240 次检查，全部通过。

离线集群首次启动时，等待基础镜像导入和 CoreDNS 就绪后再部署。首次测试出现过临时的 pause 镜像拉取失败，镜像导入后自动恢复。新命名空间复测未出现警告事件。此项覆盖单节点部署。
