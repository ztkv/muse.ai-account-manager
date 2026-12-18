# gh-auth-device.ps1 - gh CLI device-code flow (GitHub CLI public OAuth client, token stored only in gh local store)
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
[System.Net.WebRequest]::DefaultWebProxy = $null
$gh = "$env:GH_EXE"; if (-not $gh) { $gh = (Get-Command gh.exe -ErrorAction SilentlyContinue).Source }; if (-not $gh) { Write-Output 'FAIL: gh.exe not found; set $env:GH_EXE'; exit 1 }
$clientId = '178f3ba1eaffea9d1c36'
$hdr = @{ Accept = 'application/json' }

try {
  $d = Invoke-RestMethod -Uri 'https://github.com/login/device/code' -Method Post -Body "client_id=$clientId&scope=repo" -ContentType 'application/x-www-form-urlencoded' -Headers $hdr -TimeoutSec 30
} catch { "INIT_FAILED: $($_.Exception.Message)"; exit 1 }
"USER_CODE: $($d.user_code)"
"VERIFY_URL: $($d.verification_uri)"
"EXPIRES_SECONDS: $($d.expires_in)"
$interval = [int]$d.interval; if ($interval -lt 5) { $interval = 5 }
$deadline = (Get-Date).AddSeconds([int]$d.expires_in - 60)
while ((Get-Date) -lt $deadline) {
  Start-Sleep -Seconds $interval
  try {
    $r = Invoke-RestMethod -Uri 'https://github.com/login/oauth/access_token' -Method Post -Body "client_id=$clientId&device_code=$($d.device_code)&grant_type=urn:ietf:params:oauth:grant-type:device_code" -ContentType 'application/x-www-form-urlencoded' -Headers $hdr -TimeoutSec 30
  } catch { "POLL_ERROR: $($_.Exception.Message)"; continue }
  if ($r.access_token) {
    "TOKEN_RECEIVED"
    $stored = $false
    try {
      $r.access_token | & $gh auth login --hostname github.com --git-protocol https --with-token 2>$null
      if ($LASTEXITCODE -eq 0) { $stored = $true; "GH_STORED=keyring" }
    } catch {}
    if (-not $stored) {
      try {
        $me = Invoke-RestMethod -Uri 'https://api.github.com/user' -Headers @{ Authorization = "Bearer $($r.access_token)"; 'User-Agent' = 'gh-device-flow' } -TimeoutSec 30
        $cfgDir = Join-Path $env:APPDATA 'GitHub CLI'
        New-Item -ItemType Directory -Path $cfgDir -Force | Out-Null
        $yml = "github.com:`n    oauth_token: __TOKEN__`n    user: $($me.login)`n    git_protocol: https"
        $yml = $yml.Replace('__TOKEN__', $r.access_token)
        [IO.File]::WriteAllText((Join-Path $cfgDir 'hosts.yml'), $yml)
        "GH_STORED=hosts.yml user=$($me.login)"
        $stored = $true
      } catch { "GH_STORE_FAILED: $($_.Exception.Message)" }
    }
    & $gh auth status *> $null
    "GH_STATUS_EXIT=$LASTEXITCODE"
    "AUTH_DONE"
    exit 0
  }
  if ($r.error -eq 'slow_down') { $interval = $interval + 5; continue }
  if ($r.error -eq 'authorization_pending') { continue }
  "FLOW_ERROR: $($r.error)"
  exit 1
}
"EXPIRED"
exit 1
