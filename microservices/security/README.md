# JWT authentication and Casbin authorization

[Prepare the workspace](../README.md#run-from-sibling-checkouts) · Go 1.27+

Use two local PowerShell 7 terminals. In the first, generate keys once and enter two different disposable passwords. Skip the first line when restarting. The generator refuses to overwrite `.local/`.

```powershell
go run ./cmd/keys
$env:DEMO_ALICE_PASSWORD = Read-Host 'alice' -MaskInput
$env:DEMO_BOB_PASSWORD = Read-Host 'bob' -MaskInput
gbl run .
```

In the second terminal enter the same passwords when prompted. The first request omits the token. Only Alice has the `reader` role in [policy.csv](policy.csv).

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

Keep this demo on loopback without a reverse proxy. Stop with Ctrl+C and close both shells to clear the demo secrets. Keep the private key out of version control.

## Read-only database policies

After creating the keys above, run these commands in the example directory with the SQLite CLI. Use a new `.local/policy.db`. [policy.sql](policy.sql) creates the two rules from [policy.csv](policy.csv). The [database profile](application-database.yaml) opens this file read-only. The Casbin GORM adapter has automatic migration disabled.

```powershell
sqlite3 .local/policy.db ".read policy.sql"
gbl run . --gbl.profiles.active=database
```

Keep both demo password variables set. Repeat the requests above. Expect HTTP 401 without a token, 200 for Alice and 403 for Bob.
