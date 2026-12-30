# Object storage with MinIO and Alibaba Cloud OSS

[Prepare the workspace](../README.md#run-from-sibling-checkouts) · Go 1.27+

Use a dedicated, existing test bucket. The walkthrough writes, overwrites and deletes `gbl-demo/hello.txt`. Grant only the access needed for this prefix. Use PowerShell 7. The example imports `github.com/gblgo/contrib/storage/oss` and `github.com/gblgo/contrib/storage/minio` directly. Use the workspace until both `v0.3.0` tags are available. Each package manages its own SDK, credentials and bucket. A single-provider application only imports the package it uses. Connect directly over loopback without a reverse proxy.

| Profile | Enabled routes | Go calls |
| --- | --- | --- |
| `minio` (example default) | `/minio/objects/{name}` | [minio.Put, minio.Get and more](minio.go) |
| `oss` | `/oss/objects/{name}` | [oss.Put, oss.Get and more](oss.go) |
| `both` | Both route groups | [Two independent configurations](application-both.yaml) |

The example returns HTTP 503 for a disabled adapter. A request never switches to a different bucket.

## MinIO

Use a local HTTP server at `127.0.0.1:9000` with bucket `gbl-demo`. Adjust [the profile](application-minio.yaml) for other endpoints. Use `secure: true` with HTTPS.

```powershell
$env:GBL_PROFILES_ACTIVE = 'minio'
$env:MINIO_ACCESS_KEY = Read-Host 'MINIO_ACCESS_KEY' -MaskInput
$env:MINIO_SECRET_KEY = Read-Host 'MINIO_SECRET_KEY' -MaskInput
gbl run .
```

## OSS

Match the region to the bucket. For temporary credentials also set `OSS_SESSION_TOKEN` or `MINIO_SESSION_TOKEN` for your chosen provider before starting.

```powershell
$env:GBL_PROFILES_ACTIVE = 'oss'
$env:GBL_STORAGE_OSS_REGION = 'cn-hangzhou'
$env:GBL_STORAGE_OSS_BUCKET = Read-Host 'Bucket'
$env:OSS_ACCESS_KEY_ID = Read-Host 'OSS_ACCESS_KEY_ID' -MaskInput
$env:OSS_ACCESS_KEY_SECRET = Read-Host 'OSS_ACCESS_KEY_SECRET' -MaskInput
gbl run .
```

## Enable both clients

Set both sets of credentials and the OSS bucket as shown above in the same terminal. Start the application once with the following commands. The [combined profile](application-both.yaml) uses a local MinIO endpoint. Adjust it for your environment.

```powershell
$env:GBL_PROFILES_ACTIVE = 'both'
gbl run .
```

In another terminal send different content to the same key and verify both values before cleaning up. Use disposable buckets only.

```powershell
$base = 'http://127.0.0.1:9823'
foreach ($name in 'minio', 'oss') {
    $body = @{ text = "hello-$name" } | ConvertTo-Json
    Invoke-RestMethod "$base/$name/objects/hello.txt" -Method Put -ContentType 'application/json' -Body $body
}
foreach ($name in 'minio', 'oss') {
    $url = "$base/$name/objects/hello.txt"
    if ((curl.exe -fsS $url) -cne "hello-$name") { throw "Unexpected content in $name" }
    Invoke-RestMethod $url -Method Delete
}
```

## Requests

Use `/oss/objects/hello.txt` for OSS. From a second terminal, upload text, inspect metadata and the link names, download the text and delete the object. The URLs grant five minutes of access. Never log them.

```powershell
$url = 'http://127.0.0.1:9823/minio/objects/hello.txt'
Invoke-RestMethod $url -Method Put -ContentType 'application/json' -Body '{"text":"hello"}'
Invoke-RestMethod "$url/metadata"
$links = Invoke-RestMethod "$url/links"
$links.PSObject.Properties.Name
curl.exe -fsS $url
Invoke-RestMethod $url -Method Delete
```

Expect `uploaded`, `Size` 5, `get` and `put`, `hello` and `deleted`. Stop with Ctrl+C and close the terminals. If interrupted, remove only the demo object from the test bucket.

## Exercise signed URLs on MinIO

Run this **before** the delete command above. Keep the same object key and use PowerShell 7. The commands check content without printing either signed URL.

```powershell
$ErrorActionPreference = 'Stop'
$before = Invoke-WebRequest -Uri $links.get
if ([Text.Encoding]::UTF8.GetString($before.RawContentStream.ToArray()) -cne 'hello') { throw 'Initial download failed' }
$bytes = [Text.Encoding]::UTF8.GetBytes('GBL sample')
$null = Invoke-WebRequest -Method Put -Uri $links.put -Body $bytes -ContentType 'application/octet-stream'
if ((Invoke-RestMethod "$url/metadata").size -ne $bytes.Length) { throw 'Unexpected size' }
foreach ($target in @($url, $links.get)) {
    $result = Invoke-WebRequest -Uri $target
    if (![Linq.Enumerable]::SequenceEqual[byte]($bytes, $result.RawContentStream.ToArray())) { throw 'Content mismatch' }
}
```

The local MinIO exercise uploaded `hello` (5 bytes), downloaded it through a signed GET, then overwrote the same key through a signed PUT with a 10-byte UTF-8 payload. Both the application and the signed GET returned the new content. After deletion the SDK reported `NoSuchKey`. Use a disposable private bucket and keep the signed links out of logs.
