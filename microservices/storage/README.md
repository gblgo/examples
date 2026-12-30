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

## Exercise signed URLs on MinIO · 实际访问 MinIO 预签名地址

Run this **before** the delete command above. Keep the same object key and use PowerShell 7. The commands check content without printing either signed URL.

在上面的删除命令**之前**执行以下 PowerShell 7 命令。沿用同一个对象键，核对内容时不打印签名地址。

```powershell
$ErrorActionPreference = 'Stop'
$before = Invoke-WebRequest -Uri $links.get
if ([Text.Encoding]::UTF8.GetString($before.RawContentStream.ToArray()) -cne 'hello') { throw 'Initial download failed' }
$bytes = [Text.Encoding]::UTF8.GetBytes('GBL 海蓝')
$null = Invoke-WebRequest -Method Put -Uri $links.put -Body $bytes -ContentType 'application/octet-stream'
if ((Invoke-RestMethod "$url/metadata").size -ne $bytes.Length) { throw 'Unexpected size' }
foreach ($target in @($url, $links.get)) {
    $result = Invoke-WebRequest -Uri $target
    if (![Linq.Enumerable]::SequenceEqual[byte]($bytes, $result.RawContentStream.ToArray())) { throw 'Content mismatch' }
}
```

The local MinIO exercise uploaded `hello` (5 bytes), downloaded it through a signed GET, then overwrote the same key through a signed PUT with `GBL 海蓝` (10 UTF-8 bytes). Both the application and the signed GET returned the new content. After deletion the SDK reported `NoSuchKey`. Use a disposable private bucket and keep the signed links out of logs.

本机 MinIO 实测先上传 `hello`（5 字节），通过预签名 GET 下载，再用预签名 PUT 将同一个对象覆盖为 `GBL 海蓝`（UTF-8 编码 10 字节）。应用和预签名 GET 均能读到新内容，删除后 SDK 返回 `NoSuchKey`。请使用专用私有桶，避免把签名链接写入日志。
