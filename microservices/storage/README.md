# MinIO + Alibaba Cloud OSS · 对象存储

[Prepare the workspace / 准备本地工作区](../README.md#run-from-sibling-checkouts) · Go 1.27+

Use a dedicated, existing test bucket. The walkthrough writes, overwrites and deletes `gbl-demo/hello.txt`. Grant only the access needed for this prefix. Use PowerShell 7 and choose one profile. Connect directly over loopback without a reverse proxy.

请使用已创建的专用测试桶，只授予示例前缀所需权限。以下操作会写入、覆盖并删除 `gbl-demo/hello.txt`。使用 PowerShell 7，二选一启动。仅限本机回环直连，请勿使用反向代理。

## MinIO

Use a local HTTP server at `127.0.0.1:9000` with bucket `gbl-demo`. Adjust [the profile](application-minio.yaml) for other endpoints. Use `secure: true` with HTTPS.

默认连接本机 `127.0.0.1:9000` 的 `gbl-demo` 桶。其他地址请调整[配置文件](application-minio.yaml)。使用 HTTPS 时设置 `secure: true`。

```powershell
$env:GBL_PROFILES_ACTIVE = 'minio'
$env:MINIO_ACCESS_KEY = Read-Host 'MINIO_ACCESS_KEY' -MaskInput
$env:MINIO_SECRET_KEY = Read-Host 'MINIO_SECRET_KEY' -MaskInput
gbl run .
```

## OSS

Match the region to the bucket. For temporary credentials also set `OSS_SESSION_TOKEN` or `MINIO_SESSION_TOKEN` for your chosen provider before starting.

修改地域以匹配桶所在位置。临时凭据还需在启动前设置对应的 `OSS_SESSION_TOKEN` 或 `MINIO_SESSION_TOKEN`。

```powershell
$env:GBL_PROFILES_ACTIVE = 'oss'
$env:GBL_STORAGE_OSS_REGION = 'cn-hangzhou'
$env:GBL_STORAGE_OSS_BUCKET = Read-Host 'Bucket'
$env:OSS_ACCESS_KEY_ID = Read-Host 'OSS_ACCESS_KEY_ID' -MaskInput
$env:OSS_ACCESS_KEY_SECRET = Read-Host 'OSS_ACCESS_KEY_SECRET' -MaskInput
gbl run .
```

## Requests · 验证

From a second terminal, upload text, inspect metadata and the link names, download the text and delete the object. The URLs grant five minutes of access. Never log them.

在第二个终端上传文本、检查元数据和链接字段名、下载并删除对象。预签名地址有效期为五分钟，请勿写入日志。

```powershell
$url = 'http://127.0.0.1:9823/objects/hello.txt'
Invoke-RestMethod $url -Method Put -ContentType 'application/json' -Body '{"text":"hello"}'
Invoke-RestMethod "$url/metadata"
$links = Invoke-RestMethod "$url/links"
$links.PSObject.Properties.Name
curl.exe -fsS $url
Invoke-RestMethod $url -Method Delete
```

Expect `uploaded`, `Size` 5, `get` and `put`, `hello` and `deleted`. Stop with Ctrl+C and close the terminals. If interrupted, remove only the demo object from the test bucket.

预期依次得到 `uploaded`、大小 5 字节、`get` 和 `put` 两个字段名、`hello` 以及 `deleted`。按 Ctrl+C 停止并关闭终端。若中途退出，请在测试桶中清理本次创建的示例对象。
