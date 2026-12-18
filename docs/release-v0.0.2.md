# Release v0.0.2 文案（中英双语）

## 标题
muse.ai-account-manager v0.0.2

## 正文
[中文](#zh) · [English](#en)

<a id="zh"></a>

v0.0.2 聚焦日常使用的两个痛点：词元突然查不到，以及「Cookie 失效后要重新抓包」的麻烦。现在可以在列表里直接收验证码登录，登录成功即自动刷状态、邀请和词元。

⚠️ 仅限个人管理自有账号，请遵守 muse.ai 服务条款。

### 🎁 AFF 邀请码（注册填入可获得 10 亿词元）

```
EZNCZT
6XNGZL
MYLMEO
ZCT7ZR
IV9ST1
A4L5EO
9TPZTU
EXH6W3
```

> 每个码可重复领取、名额有限，失效了换下一个试。

### 本版新增

- 📩 **行内验证码登录**：账号列表每行新增「验证码」按钮 —— 自动带出该账号登录邮箱、走该账号自己的代理发码，输入 6 位验证码即完成服务端登录并加密写回 Cookie，全程不用开浏览器
- 🔄 **登录后自动体检**：验证码登录成功或编辑弹窗存入新 Cookie，都会自动并行执行「准入体检 + 邀请信息 + 订阅词元」三项刷新，结果一次性回写列表并弹汇总提示
- 🌗 **深浅双主题**：右上角一键切换，偏好保存在本地，默认深色

### 修复

- 💎 **词元查询恢复**：muse.ai 于 2026-12-18 更换订阅查询的 Server Action ID，旧 ID 返回 `409 Server Action unavailable`，导致额度列全部显示「—」；本版已适配新 ID，26 个账号词元恢复正常（含「60 亿词元」量级），并在文档中记录了可复现的重抓流程
- 🎨 **浅色主题配色**：统计卡竖条改为随主题取色的语义配色，与绿/红状态色同一层级，不再出现灰色竖条与状态色并排的违和感

### 界面精简

- 移除「备注 / 标签」与「Cookie」两列，Cookie 状态点（◆/◇）合并到账号邮箱前，表格更紧凑
- 行内只保留「体检 · 验证码 · 邀请 · 编辑 · 删除」，兑换、查看 Cookie 收进批量操作与编辑弹窗
- 新增账号弹窗默认只露「登录邮箱」和「Cookie / 验证码登录」两项，代理、计划、状态等折叠进「更多设置」（编辑时自动展开）
- 内容区最大宽度 1280 → 1600px，Muse 邮箱列收窄，宽屏一屏看更多账号

### 下载

| 文件 | 平台 |
|---|---|
| muse-manager.exe | Windows x64 |
| muse-manager-linux-amd64 | Linux x86_64 |
| muse-manager-linux-arm64 | Linux ARM64 |

单文件即用，数据保存在运行目录 `data/`。部署说明见 [README](https://github.com/ztkv/muse.ai-account-manager#部署指南)（[English](https://github.com/ztkv/muse.ai-account-manager/blob/main/README.en.md#deployment-guide)）。

### 验证

- 121 项单元测试全部通过（新增验证码登录 5 项用例），`go vet` 无告警
- 三平台二进制重编译并实际运行：健康检查 200、26 个账号数据完好
- 浏览器实测：中英 × 深浅四组合界面、验证码弹窗、主题持久化、控制台无报错
- 截图基于虚拟演示账号，不含任何真实数据

---

<a id="en"></a>

v0.0.2 targets the two daily annoyances: tokens suddenly reading "—", and re-capturing cookies by hand whenever a session dies. You can now log in by email code right from the account list, and a successful login refreshes status, invites and tokens automatically.

⚠️ For personal management of your own accounts only. Please comply with the muse.ai Terms of Service.

### AFF invite codes (enter at sign-up for 1B tokens)

```
EZNCZT
6XNGZL
MYLMEO
ZCT7ZR
IV9ST1
A4L5EO
9TPZTU
EXH6W3
```

> Each code has limited uses; try the next one if it is exhausted.

### New

- 📩 **Inline email-code login**: each row gets a "Code" button — it fills in the account's login email, requests a code through that account's own proxy, then verifies the 6-digit code server-side, encrypting and storing the new cookie. No browser needed
- 🔄 **Auto-refresh after login**: a successful code login (or saving a fresh cookie in the edit dialog) runs health check, invite info and subscription tokens in parallel and writes all results back in one pass, with a summary toast
- 🌗 **Light / dark theme**: one-click toggle in the header, preference stored locally, dark by default

### Fixed

- 💎 **Token lookup restored**: muse.ai changed the subscription Server Action ID on 2026-12-18; the old ID returned `409 Server Action unavailable`, blanking the quota column. This release ships the new ID — all 26 accounts report tokens again (up to "6 billion tokens") — and documents the reproducible re-capture procedure
- 🎨 **Light-theme palette**: stat-card accent bars now derive from theme variables and sit in the same tonal family as the green/red status colors, replacing the mismatched gray bar

### UI cleanup

- Dropped the notes/tags and cookie columns; the cookie status dot (◆/◇) now sits inline before the account email
- Row actions reduced to check · code · invite · edit · delete; redeem and view-cookie moved into the batch bar and edit dialog
- The new-account dialog shows only login email and cookie / code login by default; proxy, plan, status and the rest fold into "more settings" (auto-expanded when editing)
- Content width 1280 → 1600 px; narrower Muse-email column so more accounts fit on wide screens

### Downloads

| File | Platform |
|---|---|
| muse-manager.exe | Windows x64 |
| muse-manager-linux-amd64 | Linux x86_64 |
| muse-manager-linux-arm64 | Linux ARM64 |

Single-file, ready to run; data lives in the local `data/` directory. See the deployment guide in the [README](https://github.com/ztkv/muse.ai-account-manager/blob/main/README.en.md#deployment-guide) ([中文](https://github.com/ztkv/muse.ai-account-manager#部署指南)).

### Verification

- 121 unit tests pass (5 new for email-code login), `go vet` clean
- Binaries rebuilt for three platforms and actually run: health check 200, all 26 accounts intact
- Browser-tested: Chinese/English × light/dark, code dialog, theme persistence, no console errors
- Screenshots use fictional demo accounts only

> AI生成
