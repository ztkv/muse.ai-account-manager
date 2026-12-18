# publish-github.ps1 — 用 GitHub REST API 同步仓库内容与 Release（无需安装 git）
#
# 用法：
#   powershell -NoProfile -ExecutionPolicy Bypass -File .\tools\publish-github.ps1 -Token <PAT>
#   （Token 只走内存参数，不落盘；权限勾选 repo 即可，用完请在 GitHub 设置里吊销）
#
# 行为：
#   1. 仓库不存在则创建（已存在则复用）
#   2. 把下面 $relFiles 清单逐文件上传为一棵树，落在 main 分支的新提交上
#   3. 创建/复用 Release（默认 v0.0.2），正文取 docs\release-<tag>.md 里「## 正文」之后的部分；
#      已存在的 Release 会被 PATCH 更新标题与正文，不会新建重复 tag
#   4. 上传 3 个平台二进制为 Release 资产（同名资产先删除再传）
param(
  [Parameter(Mandatory=$true)][string]$Token,
  [string]$Tag = 'v0.0.2',
  [string]$DraftFile = '',
  [string]$ExpectOwner = ''
)

$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

# ---- 路径（脚本位于 tools\ 下，自动定位项目根）----
$srcRoot   = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$repoName  = 'muse.ai-account-manager'
$tagName   = $Tag
if (-not $DraftFile) { $DraftFile = "docs\release-$tagName.md" }
$draftPath = if ([IO.Path]::IsPathRooted($DraftFile)) { $DraftFile } else { Join-Path $srcRoot ($DraftFile -replace '/', '\') }
$api       = 'https://api.github.com'

$headers = @{
  Authorization          = "Bearer $Token"
  Accept                 = 'application/vnd.github+json'
  'X-GitHub-Api-Version' = '2022-11-28'
  'User-Agent'           = 'muse-publish-script'
}

function ApiFail($step, $e) {
  $code = ''
  try { $code = [int]$e.Exception.Response.StatusCode } catch {}
  $msg = $e.Message
  if ($e.ErrorDetails -and $e.ErrorDetails.Message) { $msg = $e.ErrorDetails.Message }
  Write-Output "FAIL at $step (http $code): $msg"
  exit 1
}

function Post-Json($uri, $obj) {
  $json = $obj | ConvertTo-Json -Depth 6
  Invoke-RestMethod -Uri $uri -Method Post -Headers $headers -Body ([Text.Encoding]::UTF8.GetBytes($json)) -ContentType 'application/json'
}

# ---------- STEP 0: 校验授权账号（防止发到错误账号）----------
if ($ExpectOwner) {
  $me0 = Invoke-RestMethod -Uri "$api/user" -Headers $headers -TimeoutSec 20
  Write-Output "AUTH_USER: $($me0.login)"
  if ($me0.login -ne $ExpectOwner) {
    Write-Output "FAIL: authorized as $($me0.login), expected $ExpectOwner —— 未做任何改动"
    exit 3
  }
}

# ---------- STEP 1: 创建或复用仓库 ----------
$repoBody = @{
  name        = $repoName
  description = 'muse.ai 账号管理器 —— 本地运行的 Web 工具（Go 单二进制、零第三方依赖）'
  private     = $false
  auto_init   = $false
}
try {
  $repo = Post-Json "$api/user/repos" $repoBody
} catch {
  $code = 0
  try { $code = [int]$_.Exception.Response.StatusCode } catch {}
  if ($code -ne 422) { ApiFail 'create-repo' $_ }
  $me = Invoke-RestMethod -Uri "$api/user" -Headers $headers
  $repo = Invoke-RestMethod -Uri "$api/repos/$($me.login)/$repoName" -Headers $headers
  Write-Output "STEP1 reuse existing repo"
}
$full = $repo.full_name
Write-Output "STEP1 ok: repo=$full"

# ---------- STEP 2: 上传源码树 ----------
$batName = (Get-ChildItem -LiteralPath $srcRoot -Filter '*.bat' | Select-Object -First 1).Name
$relFiles = @(
  'README.md', 'README.en.md', 'PROJECT.md', '.gitignore', 'go.mod',
  'main.go', 'handlers.go', 'store.go', 'status.go', 'login.go', 'redeem.go',
  'invite.go', 'subscription.go', 'fingerprint.go', 'proxy.go', 'crypto.go',
  'checkall_test.go', 'crypto_test.go', 'fingerprint_test.go', 'invite_test.go',
  'inviterefresh_test.go',   'login_test.go', 'otp_login_test.go', 'proxy_test.go', 'redeem_test.go',
  'redeembatch_test.go', 'selectaccount_test.go', 'status_test.go', 'store_test.go',
  'subscription_test.go',
  'static/index.html',
  'tools/probe/main.go', 'tools/probe/go.mod', 'tools/publish-github.ps1', 'tools/gh-auth-device.ps1', 'tools/publish-device.ps1',
  'docs/release-v0.0.1.md',
  'docs/release-v0.0.2.md',
  'release-assets/screenshot-01-dashboard.png',
  'release-assets/screenshot-02-batch-bar.png',
  'release-assets/screenshot-03-batch-redeem.png',
  'release-assets/screenshot-04-invite.png',
  'release-assets/screenshot-05-new-account.png'
)
$relFiles += $batName
$relFiles += 'LICENSE'

$licenseText = @'
MIT License

Copyright (c) 2026 muse.ai-account-manager contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
'@

# 空仓库直接写 blob/tree 会被 409 拒绝，先确保 main 分支存在
$headRef = $null
try { $headRef = Invoke-RestMethod -Uri "$api/repos/$full/git/refs/heads/main" -Headers $headers } catch {}
if (-not $headRef) {
  $rb64 = [Convert]::ToBase64String([IO.File]::ReadAllBytes((Join-Path $srcRoot 'README.md')))
  $initJson = @{ message = 'Initial commit: README'; content = $rb64; branch = 'main' } | ConvertTo-Json
  try {
    Invoke-RestMethod -Uri "$api/repos/$full/contents/README.md" -Method Put -Headers $headers -Body ([Text.Encoding]::UTF8.GetBytes($initJson)) -ContentType 'application/json' | Out-Null
  } catch { ApiFail 'init-branch' $_ }
  $headRef = Invoke-RestMethod -Uri "$api/repos/$full/git/refs/heads/main" -Headers $headers
  Write-Output "  branch main initialized via README"
}
$baseSha    = $headRef.object.sha
$baseCommit = Invoke-RestMethod -Uri "$api/repos/$full/git/commits/$baseSha" -Headers $headers
$uploadFiles = @($relFiles | Where-Object { $_ -ne 'README.md' })

$tree = @()
foreach ($f in $uploadFiles) {
  if ($f -eq 'LICENSE') {
    $bytes = [Text.Encoding]::UTF8.GetBytes($licenseText)
  } else {
    $local = Join-Path $srcRoot ($f -replace '/', '\')
    if (-not (Test-Path -LiteralPath $local)) { Write-Output "  SKIP missing: $f"; continue }
    $bytes = [IO.File]::ReadAllBytes($local)
  }
  $b64  = [Convert]::ToBase64String($bytes)
  $blob = Post-Json "$api/repos/$full/git/blobs" @{ content = $b64; encoding = 'base64' }
  $tree += @{ path = $f; mode = '100644'; type = 'blob'; sha = $blob.sha }
  Write-Output "  blob ok ($($bytes.Length) bytes): $f"
}
$treeRes    = Post-Json "$api/repos/$full/git/trees" @{ tree = $tree; base_tree = $baseCommit.tree.sha }
$newCommit  = Post-Json "$api/repos/$full/git/commits" @{ message = 'Sync sources, docs, tools'; tree = $treeRes.sha; parents = @($baseSha) }
$patchJson  = @{ sha = $newCommit.sha; force = $false } | ConvertTo-Json
Invoke-RestMethod -Uri "$api/repos/$full/git/refs/heads/main" -Method Patch -Headers $headers -Body ([Text.Encoding]::UTF8.GetBytes($patchJson)) -ContentType 'application/json' | Out-Null
Write-Output "STEP2 ok: $($tree.Count) files on top of README, main at $($newCommit.sha.Substring(0,7))"

# ---------- STEP 3: 创建或复用 Release ----------
$rel = $null
try { $rel = Invoke-RestMethod -Uri "$api/repos/$full/releases/tags/$tagName" -Headers $headers } catch {}
if (-not (Test-Path -LiteralPath $draftPath)) { Write-Output "FAIL: release draft missing: $draftPath"; exit 1 }
$draft = [IO.File]::ReadAllText($draftPath, [Text.Encoding]::UTF8)
$idx = $draft.IndexOf('## 正文')
if ($idx -lt 0) { Write-Output 'FAIL: draft body marker (## 正文) not found'; exit 1 }
$relBodyText = $draft.Substring($idx + ('## 正文').Length).Trim()
$relName = "muse.ai-account-manager $tagName"
if ($rel) {
  $patchBody = @{ name = $relName; body = $relBodyText } | ConvertTo-Json
  $rel = Invoke-RestMethod -Uri "$api/repos/$full/releases/$($rel.id)" -Method Patch -Headers $headers -Body ([Text.Encoding]::UTF8.GetBytes($patchBody)) -ContentType 'application/json'
  Write-Output "STEP3 ok: updated existing release id=$($rel.id) (tag $tagName)"
} else {
  $rel = Post-Json "$api/repos/$full/releases" @{
    tag_name         = $tagName
    target_commitish = 'main'
    name             = $relName
    body             = $relBodyText
  }
  Write-Output "STEP3 ok: created release id=$($rel.id)"
}

# ---------- STEP 4: 上传 3 个平台二进制（同名资产先删后传）----------
$assets = @(
  @{ name = 'muse-manager.exe';         path = Join-Path $srcRoot 'muse-manager.exe' },
  @{ name = 'muse-manager-linux-amd64'; path = Join-Path $srcRoot 'muse-manager-linux-amd64' },
  @{ name = 'muse-manager-linux-arm64'; path = Join-Path $srcRoot 'muse-manager-linux-arm64' }
)
$existing = @()
try { $existing = (Invoke-RestMethod -Uri "$api/repos/$full/releases/$($rel.id)/assets" -Headers $headers).assets } catch {}
$tmpDir = Join-Path $srcRoot '.temp\upload'
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null
foreach ($a in $assets) {
  if (-not (Test-Path -LiteralPath $a.path)) { Write-Output "  SKIP missing asset: $($a.name)"; continue }
  $old = $existing | Where-Object { $_.name -eq $a.name }
  if ($old) {
    Invoke-RestMethod -Uri "$api/repos/$full/releases/assets/$($old.id)" -Method Delete -Headers $headers | Out-Null
    Write-Output "  removed old asset: $($a.name)"
  }
  # 正在运行的服务会锁住 muse-manager.exe，改为读副本上传（.temp 不入仓、不在上传白名单）
  $tmp = Join-Path $tmpDir $a.name
  Copy-Item -LiteralPath $a.path -Destination $tmp -Force
  $up = "https://uploads.github.com/repos/$full/releases/$($rel.id)/assets?name=$($a.name)"
  try {
    Invoke-RestMethod -Uri $up -Method Post -Headers $headers -ContentType 'application/octet-stream' -InFile $tmp | Out-Null
    Write-Output "  asset ok: $($a.name) ($((Get-Item -LiteralPath $tmp).Length) bytes)"
  } catch {
    Write-Output "  ASSET FAILED: $($a.name) -> $($_.Exception.Message)"
  } finally {
    Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
  }
}
Write-Output "ALL DONE: https://github.com/$full/releases/tag/$tagName"