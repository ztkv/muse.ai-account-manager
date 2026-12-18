# publish-device.ps1 — 设备码授权 + 直接发布（无需安装 git / gh，Token 只在内存流转）
#
# 用法：
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\tools\publish-device.ps1
#   powershell ... -File .\tools\publish-device.ps1 -Tag v0.0.3
#
# 流程：向 GitHub 申请设备码 → 终端打印 USER_CODE + 验证网址 → 轮询取 access_token
#       → 同进程调用 publish-github.ps1 -Token <内存中的 token> → 发布完成即丢弃
# 删除仓库：-DeleteRepo owner/name（自动添加 delete_repo scope，授权账号必须对仓库有 admin 权限）
# 说明：client_id 默认用 GitHub CLI 官方 OAuth App（178c6fc778ccc68e1d6a）——原自建 App
#       178f3ba1eaffea9d1c36 已失效（/login/device/code 返回 404），授权页会显示为「GitHub CLI」。
#       换 App：-ClientId <id> 或环境变量 GH_CLIENT_ID
param(
  [string]$ClientId = '',
  [string]$Tag = 'v0.0.2',
  [string]$DraftFile = '',
  [string]$DeleteRepo = '',
  [string]$ExpectOwner = ''
)
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
[System.Net.WebRequest]::DefaultWebProxy = $null

if (-not $ClientId) { $ClientId = $env:GH_CLIENT_ID }
if (-not $ClientId) { $ClientId = '178c6fc778ccc68e1d6a' }

$scope = 'repo'
if ($DeleteRepo) { $scope = 'repo delete_repo' }
$hdr = @{ Accept = 'application/json' }
try {
  $d = Invoke-RestMethod -Uri 'https://github.com/login/device/code' -Method Post `
        -Body "client_id=$ClientId&scope=$([Uri]::EscapeDataString($scope))" -ContentType 'application/x-www-form-urlencoded' -Headers $hdr -TimeoutSec 30
} catch { "INIT_FAILED: $($_.Exception.Message)"; exit 1 }

"USER_CODE: $($d.user_code)"
"VERIFY_URL: $($d.verification_uri)"
"EXPIRES_SECONDS: $($d.expires_in)"
$interval = [int]$d.interval; if ($interval -lt 5) { $interval = 5 }
$deadline = (Get-Date).AddSeconds([int]$d.expires_in - 60)

while ((Get-Date) -lt $deadline) {
  Start-Sleep -Seconds $interval
  try {
    $r = Invoke-RestMethod -Uri 'https://github.com/login/oauth/access_token' -Method Post `
          -Body "client_id=$ClientId&device_code=$($d.device_code)&grant_type=urn:ietf:params:oauth:grant-type:device_code" `
          -ContentType 'application/x-www-form-urlencoded' -Headers $hdr -TimeoutSec 30
  } catch { "POLL_ERROR: $($_.Exception.Message)"; continue }
  if ($r.access_token) {
    "AUTH_OK: token acquired (in memory only)"
    $apiHdr = @{ Authorization = "Bearer $($r.access_token)"; Accept = 'application/vnd.github+json'; 'User-Agent' = 'publish-device'; 'X-GitHub-Api-Version' = '2022-11-28' }

    # ---- 删除仓库模式 ----
    if ($DeleteRepo) {
      try {
        $who = Invoke-RestMethod -Uri 'https://api.github.com/user' -Headers $apiHdr -TimeoutSec 20
        "AUTH_USER: $($who.login)"
      } catch { "AUTH_USER_FAIL: $($_.Exception.Message)" }
      try {
        Invoke-RestMethod -Uri "https://api.github.com/repos/$DeleteRepo" -Method Delete -Headers $apiHdr -TimeoutSec 30 | Out-Null
        "DELETE_OK: $DeleteRepo"
      } catch {
        "DELETE_FAIL: $($_.Exception.Message)"
        exit 1
      }
      Start-Sleep -Seconds 3
      try {
        Invoke-RestMethod -Uri "https://api.github.com/repos/$DeleteRepo" -Headers $apiHdr -TimeoutSec 20 | Out-Null
        "VERIFY: repo still visible (可能为缓存延迟)，稍后再确认"
        exit 2
      } catch {
        "VERIFY: gone (expected 404)"
        exit 0
      }
    }

    $publish = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'publish-github.ps1'
    # 注意：数组 splat（@('-Token', ...)）只按位置传参，不能用；这里显式命名传参
    if ($DraftFile) {
      & $publish -Token $r.access_token -Tag $Tag -DraftFile $DraftFile -ExpectOwner $ExpectOwner
    } else {
      & $publish -Token $r.access_token -Tag $Tag -ExpectOwner $ExpectOwner
    }
    $code = $LASTEXITCODE
    "PUBLISH_EXIT: $code"
    exit $code
  }
  if ($r.error -eq 'slow_down') { $interval = $interval + 5; continue }
  if ($r.error -eq 'authorization_pending') { continue }
  "FLOW_ERROR: $($r.error)"
  exit 1
}
"EXPIRED"
exit 1
