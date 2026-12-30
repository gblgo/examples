# JWT + Casbin · 认证与授权

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · Go 1.27+

Use two local PowerShell 7 terminals. In the first, generate keys once and enter two different disposable passwords. Skip the first line when restarting. The generator refuses to overwrite `.local/`.

在第一个 PowerShell 7 终端中生成密钥，分别输入两个不同的临时密码。重启时跳过第一行，工具会拒绝覆盖已有的 `.local/`。

```powershell
go run ./cmd/keys
$env:DEMO_ALICE_PASSWORD = Read-Host 'alice' -MaskInput
$env:DEMO_BOB_PASSWORD = Read-Host 'bob' -MaskInput
gbl run .
```

In the second terminal enter the same passwords when prompted. The first request omits the token. Only Alice has the `reader` role in [policy.csv](policy.csv).

在第二个终端按提示输入对应密码。第一次请求不带令牌。[policy.csv](policy.csv) 仅给 Alice 分配了 `reader` 角色。

```powershell
$base = 'http://127.0.0.1:9822'
(Invoke-WebRequest "$base/orders/42" -SkipHttpErrorCheck).StatusCode
foreach ($user in 'alice', 'bob') {
    $password = Read-Host $user -MaskInput
    $body = @{user=$user; password=$password} | ConvertTo-Json
    $login = Invoke-RestMethod "$base/login" -Method Post -ContentType 'application/json' -Body $body -ErrorAction Stop
    $headers = @{Authorization="Bearer $($login.token)"}
    $reply = Invoke-WebRequest "$base/orders/42" -Headers $headers -SkipHttpErrorCheck
    "$user $($reply.StatusCode) $($reply.Content)"
}
```

Expect `401`, `alice 200` with order 42 and `bob 403`. The token expires in 15 minutes. The model compares the exact route `/orders/:id` and method `GET`. See [model.conf](model.conf).

预期依次为 `401`、`alice 200`（订单 42）和 `bob 403`。令牌有效期为 15 分钟。[权限模型](model.conf) 精确匹配路由模板 `/orders/:id` 和大写方法 `GET`。

Keep this demo on loopback without a reverse proxy. Stop with Ctrl+C and close both shells to clear the demo secrets. Keep the private key out of version control.

仅在本机回环地址直连，勿通过反向代理暴露服务。按 Ctrl+C 停止，关闭两个终端以清除会话中的凭据。不要提交私钥。

## Read-only database policies · 只读数据库策略

After creating the keys above, run these commands in the example directory with the SQLite CLI. Use a new `.local/policy.db`. [policy.sql](policy.sql) creates the two rules from [policy.csv](policy.csv). The [database profile](application-database.yaml) opens this file read-only. The Casbin GORM adapter has automatic migration disabled.

按上文生成密钥后，在示例目录中使用 SQLite 命令行执行以下命令。请使用全新的 `.local/policy.db`。[policy.sql](policy.sql) 写入与 [policy.csv](policy.csv) 相同的两条规则。[数据库配置](application-database.yaml) 以只读模式打开策略库，Casbin GORM 适配器已关闭自动迁移。

```powershell
sqlite3 .local/policy.db ".read policy.sql"
gbl run . --gbl.profiles.active=database
```

Keep both demo password variables set. Repeat the requests above. Expect HTTP 401 without a token, 200 for Alice and 403 for Bob.

保留两个演示密码环境变量，重复上面的请求。未携带令牌应返回 401，Alice 返回 200，Bob 返回 403。
