# Verify the official Seata metadata before starting the demo clients.
# 启动示例客户端前，核对 Seata 官方接口返回的节点及任期。
#Requires -Version 7.0
[CmdletBinding()]
param(
    [Parameter(Mandatory)][PSCredential]$Credential,
    [string]$NamingServer = 'http://127.0.0.1:8081',
    [string[]]$Coordinators = @('127.0.0.1:8091', '127.0.0.1:8092', '127.0.0.1:8093'),
    [string]$Group = 'default',
    [ValidateRange(1, 300)][int]$TimeoutSeconds = 60,
    [string]$OfflineCoordinator
)

$ErrorActionPreference = 'Stop'
# Plain HTTP is restricted to an isolated loopback deployment.
# 明文 HTTP 仅供本机回环地址的隔离演示使用。
$login = [uri]($NamingServer.TrimEnd('/') + '/api/v1/auth/login')
if (!$login.IsLoopback -or $login.Scheme -ne 'http' -or $login.UserInfo) {
    throw 'Use the local NamingServer HTTP endpoint for this demo.'
}
$expected = @($Coordinators | Sort-Object -Unique)
if ($Coordinators.Count -ne 3 -or $expected.Count -ne 3) { throw 'Specify three distinct TC metadata endpoints.' }
if ($OfflineCoordinator -and $OfflineCoordinator -notin $expected) {
    throw 'The offline TC must be one of the three configured endpoints.'
}
# Omit a known outage only for a controlled restart. Never infer an outage from a timeout.
# 仅在受控重启时排除明确停机的节点。不能根据单次请求超时推断节点已停机。
$seeds = @($expected | Where-Object { $_ -ne $OfflineCoordinator })
foreach ($address in $expected) {
    $uri = [uri]"http://$address"
    if (!$uri.IsLoopback -or $uri.Authority -ne $address) {
        throw 'Use local host:port pairs for the three TC endpoints.'
    }
}

$body = @{
    username = $Credential.UserName
    password = $Credential.GetNetworkCredential().Password
} | ConvertTo-Json -Compress
try {
    $auth = Invoke-RestMethod -Uri $login -Method Post -ContentType 'application/json' -Body $body -TimeoutSec 5 -MaximumRedirection 0
    if (!$auth.data) { throw 'No token returned.' }
} catch {
    throw 'NamingServer login failed. Check the local address and credentials.'
} finally {
    $body = $null
}

# A newly elected leader can be visible before the followers are advertised.
# 新主节点可能先于其余成员出现在元数据中，不能仅以主节点可见作为启动条件。
$deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
$groupName = [uri]::EscapeDataString($Group)
do {
    $views = foreach ($address in $seeds) {
        try {
            $url = "http://$address/metadata/v1/cluster?group=$groupName"
            $view = Invoke-RestMethod -Uri $url -Headers @{Authorization = $auth.data} -TimeoutSec 3 -MaximumRedirection 0
            $members = @($view.nodes | Where-Object { $_.group -eq $Group -and $_.role -in 'LEADER', 'FOLLOWER' })
            $controls = @($members | ForEach-Object { "$($_.control.host):$($_.control.port)" } | Sort-Object -Unique)
            $leader = @($members | Where-Object role -eq 'LEADER')
            if ($view.storeMode -ne 'raft' -or $view.term -le 0 -or $leader.Count -ne 1) { continue }
            $primary = "$($leader[0].control.host):$($leader[0].control.port)"
            if ($primary -notin $seeds -or $members.Count -ne $controls.Count) { continue }
            # A stopped follower can remain in the membership returned by the TC.
            # TC 返回的成员列表中可能仍有已停机的跟随节点。
            $active = @($controls | Where-Object { $_ -ne $OfflineCoordinator })
            if ($active.Count -eq $seeds.Count -and !(Compare-Object $seeds $active)) {
                "$($view.term) $primary"
            }
        } catch {
            Write-Verbose "Metadata unavailable at $address"
        }
    }
    if (@($views).Count -eq $seeds.Count -and @($views | Sort-Object -Unique).Count -eq 1) {
        Write-Output "Raft metadata ready (term and leader) $($views[0])"
        if ($OfflineCoordinator) { Write-Output "Temporary client server-addr: $($seeds -join ',')" }
        return
    }
    Start-Sleep -Seconds 1
} while ([DateTime]::UtcNow -lt $deadline)

throw 'The selected TCs do not agree on active members, term and leader. Check the group and metadata ports.'
