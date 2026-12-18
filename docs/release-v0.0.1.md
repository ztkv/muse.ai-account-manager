# Release v0.0.1 文案（中英双语）

## 标题
muse.ai-account-manager v0.0.1

## 正文
[中文](#zh) · [English](#en)

<a id="zh"></a>

muse.ai 账号管理器首个发布版 —— 本地 Web 工具（Go 单二进制、零第三方依赖），多账号验证码登录、Cookie 加密管理、准入体检、邀请码刮取/批量兑换、订阅词元跟踪。

⚠️ 仅限个人管理自有账号，请遵守 muse.ai 服务条款。

### 核心能力

- 🩺 **账号体检**：`auth/check` + 落地页 `vmState` 双信号，五种状态精确判定（正常 / 已禁用解除关联 / 区域受限 / 真人验证 / 登录失效）
- 📧 **验证码登录**：服务端代请求完整登录链（含账号选择步），自动写入加密 Cookie，无需浏览器
- 🎁 **邀请码**：首次刮开自动化、实时兑换次数、批量兑换（并发 3、每账号独立浏览器指纹防关联）
- 📋 **邀请码导出**：复制纯邀请码（每行一个）或下载 CSV（含对应邮箱账号、剩余次数、同步时间）
- 💎 **订阅/词元**：Server Action 协议查询，`topupTotal>0` 可靠判定「已兑换他人邀请码」，额度列直接显示当前词元
- 🌐 **中英双语界面**：右上角一键切换，界面/提示/弹窗全量双语
- 🔒 **安全**：AES-256-GCM 加密落盘、仅绑定 127.0.0.1、原子写入、每账号稳定独立指纹
- 🖥️ **一键操作**：一键体检 / 一键刷新邀请 / 检测选定 / 更新选定，全部带统计汇总

### 下载

| 文件 | 平台 |
|---|---|
| muse-manager.exe | Windows x64 |
| muse-manager-linux-amd64 | Linux x86_64 |
| muse-manager-linux-arm64 | Linux ARM64 |

单文件即用，数据保存在运行目录 `data/`。部署说明见 [README](https://github.com/ztkv/muse.ai-account-manager#部署指南)（[English](https://github.com/ztkv/muse.ai-account-manager/blob/main/README.en.md#deployment-guide)）。

### 验证

- 106 项单元测试全部通过
- 真实账号端到端验证：登录链 / 体检五态 / 刮码 / 实时计数 / 订阅信号 / 批量操作 / 双语切换
- 截图基于虚拟演示账号，不含任何真实数据

---

<a id="en"></a>

muse.ai Account Manager, first release — a local web tool (single Go binary, zero third-party dependencies) for multi-account email-code login, encrypted cookie management, admission health checks, invite-code scratching / batch redemption, and subscription token tracking.

⚠️ For personal management of your own accounts only. Please comply with the muse.ai Terms of Service.

### Key capabilities

- 🩺 **Health checks**: dual signals from `auth/check` + landing-page `vmState`, five precise states (normal / disabled-detached / region-limited / human verification / login expired)
- 📧 **Email-code login**: the server runs the full login chain (including the account-selection step) and stores the encrypted cookie — no browser needed
- 🎁 **Invite codes**: automatic first-time scratch, live redemption counts, batch redemption (3 in parallel, unique browser fingerprint per account)
- 📋 **Invite-code export**: copy pure codes (one per line) or download a CSV with the corresponding email accounts, remaining counts and sync times
- 💎 **Subscription/tokens**: Server Action protocol query; `topupTotal > 0` reliably determines "redeemed someone else's code"; the quota column shows current tokens
- 🌐 **Bilingual UI**: one-click Chinese/English switch, fully translated interface, toasts and dialogs
- 🔒 **Security**: AES-256-GCM encryption at rest, 127.0.0.1-only binding, atomic writes, stable unique fingerprint per account
- 🖥️ **One-click operations**: check all / refresh all invites / check selected / refresh selected — each with summary statistics

### Downloads

| File | Platform |
|---|---|
| muse-manager.exe | Windows x64 |
| muse-manager-linux-amd64 | Linux x86_64 |
| muse-manager-linux-arm64 | Linux ARM64 |

Single-file, ready to run; data lives in the local `data/` directory. See the deployment guide in the [README](https://github.com/ztkv/muse.ai-account-manager#deployment-guide) ([中文](https://github.com/ztkv/muse.ai-account-manager#部署指南)).

> AI生成
