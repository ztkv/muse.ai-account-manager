# PROJECT.md — muse.ai 账号管理器 项目说明书（供 AI / 新接手者）

> 本文档是给「其他 AI 或新开发者」的一次性上下文包：读完即可继续开发，不必再翻历史会话。
> 最后更新：2026-12-18 · 对应版本：Release v0.0.2 已发布（词元修复、行内验证码登录、界面精简、深浅双主题）

---

## 0. 一分钟速览

| 项 | 值 |
|---|---|
| 项目名 | muse.ai 账号管理器（muse.ai-account-manager） |
| 本机路径 | `D:\muse-account-manager` |
| 语言/技术栈 | Go（标准库，**零第三方依赖**）+ 单文件原生 JS 前端 |
| 形态 | 编译成单个二进制的本地 Web 工具，`http://127.0.0.1:8787` |
| 代码规模 | Go 13 个源文件 + 10 个测试文件（约 100+ 用例）+ 1 个 HTML 前端（~1600 行） |
| 数据 | `data/accounts.json`（AES-256-GCM 加密敏感字段）+ `data/key.bin` + `data/settings.json`；当前 **26 个真实账号** |
| 仓库 | https://github.com/ztkv/muse.ai-account-manager（Public，MIT） |
| 发布方式 | **无 git 环境**，用 `tools/publish-github.ps1 -Token <PAT>` 走 GitHub REST API 推送 |
| 网络前提 | muse.ai 需要代理，本机 `socks5://127.0.0.1:10808`（启动脚本内置） |

---

## 1. 项目定位

muse.ai（Meta 的 AI 智能体产品）账号批量管理工具。解决的实际问题：

- 多账号的**邀请码刮取**与**兑换推广**（每个账号有 30 次邀请额度，兑换他人邀请码可获得加购词元额度）
- 多账号**登录态维护**（邮箱验证码登录 → 自动写入 Cookie）
- 多账号**准入体检**（区域限制 / 封禁 / 真人验证 / 登录失效 分类识别）
- **订阅与词元额度跟踪**（含「是否已兑换他人邀请码」的可靠判定）
- 所有数据**只存本机**，不经过任何第三方服务器

设计红线（改动时务必保持）：

1. **零第三方依赖**：`go.mod` 只有 module 声明，不引入任何 require；HTTP、加密、JSON、嵌入资源全部用标准库。
2. **敏感数据不外泄**：Cookie / 密码 / API Key 只以 `enc:` 密文落盘；日志、错误信息、导出默认打码；真实凭据不得进入仓库。
3. **失败不阻断主流程**：订阅查询、公钥获取等附属请求失败时只记录 `*_error` 字段，邀请码同步照常完成。

---

## 2. 目录与文件职责

```
D:\muse-account-manager\
├── main.go               # 入口：CLI 子命令（serve/add/list/show/invite/check/redeem/login/set-proxy/delete/export/import）+ 参数重排（reorderForFlagParse）
├── handlers.go           # 全部 HTTP 路由、请求/响应结构、AccountView（掩码视图）、中间件
├── store.go              # 数据层：Account/DBFile/Settings 结构、原子写、唯一性校验、排序、导入导出
├── crypto.go             # AES-256-GCM 加解密；主密钥来源 MUSE_MASTER_KEY 或 data/key.bin
├── login.go              # 邮箱验证码登录流程（发码 → 校验 → 提取 Cookie）
├── invite.go             # 邀请信息：GET/POST /api/hatch/invite、Stripe 公钥、快照合并、错误分类
├── subscription.go       # 订阅/词元：复刻 Next.js Server Action 请求 + Flight 流解析
├── redeem.go             # 邀请码兑换（含 VM 唤醒、批量并发）
├── status.go             # 准入体检（auth/check 结果分类）
├── fingerprint.go        # 每账号独立请求头指纹（由登录邮箱 SHA-256 派生）
├── proxy.go              # 代理优先级解析、连通性测试、网络错误提示
├── static/index.html     # 唯一前端文件：表格/批量操作/编辑弹窗/邀请详情/双语 i18n（go:embed 内嵌）
├── tools/probe/main.go   # 【逆向工具】muse.ai 协议探测探针（见第 7 节，部署变更时用它重新抓协议）
├── tools/publish-github.ps1  # GitHub API 发布脚本（推源码树 + Release + 3 个二进制资产）
├── tools/gh-auth-device.ps1  # gh CLI 设备码授权（可选，配合 gh 手动发布）
├── docs/release-v0.0.1.md    # Release 正文草稿 v0.0.1（中英双语）
├── docs/release-v0.0.2.md    # Release 正文草稿 v0.0.2（当前版本，`## 正文` 之后会被脚本取用）
├── release-assets/       # README 里引用的 5 张界面截图
├── demo-data/            # 演示数据（假的账号+key，供他人试用）
├── Dockerfile            # Docker 镜像（多阶段构建：golang 构建 → alpine 运行，非 root，含 HEALTHCHECK）
├── docker-compose.yml    # Compose 编排（读 .env，MUSE_ACCESS_TOKEN 必填）
├── .env.example          # 环境变量模板（.env 已被 .gitignore 忽略）
├── .github/workflows/docker.yml  # GHCR 自动构建（main 推送 / v* tag 触发，amd64+arm64 多架构）
├── data/                 # ★真实数据，已 .gitignore，禁止提交
└── 启动账号管理.bat       # 一键启动（设置 MUSE_PROXY 并 serve -open）
```

---

## 3. 数据模型

### 3.1 Account（`store.go`）

| 字段(JSON) | 说明 |
|---|---|
| `id` / `seq` | `acc_` 前缀随机 ID；单调序号用于稳定排序 |
| `email` / `login_type` / `code_email` | 登录邮箱；登录方式（本项目固定 `email_code`）；接收验证码的别名邮箱 |
| `muse_email` / `muse_mail` | **Muse 邮箱地址**（如 `teu@muse.ai`）与**邮箱权限标记**：`yes`/`no`/空=未知（见第 6 节限制） |
| `password` / `api_key` / `cookie` | 密文（`enc:` 前缀），`SecretFields` 清单内的字段统一加密 |
| `proxy` | 账号级代理，留空则用全局 |
| `invite_code` / `invite_info` / `invite_synced_at` | 邀请码；最近一次邀请接口合并快照（含 `subscription`）；同步时间 |
| `check_info` / `checked_at` | 体检快照（`state`: admitted/region_limited/auth_expired/forbidden/disabled/challenge） |
| `redeem_info` / `redeemed_at` | 最近一次兑换结果（`state`: redeemed/already_redeemed/used_up/invalid/…） |
| `plan` / `status` / `balance` / `expires_at` / `tags` / `notes` | 人工维护字段 |
| `last_used_at` / `created_at` / `updated_at` | 时间戳 |

### 3.2 视图与安全

- 对外只输出 `AccountView`（`handlers.go`）：敏感字段变为 `has_password` / `has_api_key` / `has_cookie` 布尔掩码。
- 明文查看需单独调 `GET /api/accounts/{id}/secret`（前端「🔑 查看」按钮）。
- 写入为「临时文件 + rename」原子操作；随机源失败时拒绝降级明文。

---

## 4. 外部协议（最关键、最容易随部署失效）

### 4.1 邀请信息 `invite.go`

```
GET  /api/checkout/stripe/publishable-key   （取 Stripe 公钥，失败不阻断）
GET  /api/hatch/invite                      （展示信息：invite_state/code/max_uses/use_count/uses_remaining/reward/…）
POST /api/hatch/invite  body: 空            （首次「刮开」才生成 code；已刮开则返回实时计数）
```

- 返回字段还包含 `has_redeemed_invite_code`：**2026-11-25 部署后已修复为可信**（此前恒 false），现作为订阅查询失败时的兑换判定后备信号。
- 错误分类（`classifyInviteHTTPError`）：401/403 sessionExpired → Cookie 失效；403 hatchAdmissionInvalidated → 准入失效；429 → 频控；502 + “invite information is unavailable” → 邀请信息暂不可用。

### 4.2 订阅/词元 `subscription.go`（★ 2026-11-25 已更新）

```
POST https://muse.ai/
  Accept: text/x-component
  Content-Type: text/plain;charset=UTF-8
  Next-Action: 40b8543b16fd341fb0eabb78dda06647b09e0e8472   ← fetchSubscriptionAction（2026-12-18 部署），部署绑定，会变
  Next-Router-State-Tree: [["",{"children":[["(authenticated)",{"children":[["(shell)",{"children":[["path","","oc",null],{"children":["__PAGE__",{},null,null,0]}],null,null,0]}],null,null,0]}],null,null,0]}],null,null,16]（URL 编码）
  Cookie: <账号 Cookie>
  Body: [{"includeAgreement":true}]        ← 26 字节；旧版是 {"a":"$@1","q":"","i":false}
```

响应是 Flight 流（每行 `序号:JSON`）。取含 `"subscription"` 的行解析：

```json
{"success":true,"subscription":{
  "subscriptionType":"FREE",
  "tier":{"tierId":"hatch_free","name":"Muse 免费版","tierCode":"HATCH_FREE","isPaid":false,"rank":0},
  "usage":{"state":"METERED","percentUsed":0,"resetsAt":1796096531,"quotaStatus":"SUFFICIENT"},
  "statusSubtitle":"周限额重置时间：12月1日",
  "topupBalance":1240000000,"topupTotal":1240000000,
  "topupRowValueLabel":"已使用 0%（剩余 310 亿个口令）",
  "topupEligible":true, ...}}
```

**换算**：服务端 1 单位 = 25 词元。`topupBalance=1240000000` → 310 亿词元（与官方文案一致，可作校验基准）。
**判定**：`topupTotal > 0` ⇒ 该账号已通过兑换他人邀请码或付费获得加购额度 ⇒「已兑换他人邀请码」。

> 部署变更导致 409「Server Action unavailable」时：用 `tools/probe` 重新抓（第 7 节），改 `subActionID` / `subActionBody` 两个常量即可。

### 4.3 无法用明文 HTTP 获取的能力（重要限制）

muse.ai 2026-11 改版后，**邮箱与连接器**相关接口在路由表中被标记 `noiseOnly:true`：

- `/api/email/mailbox`、`/api/email/settings`、`/api/email/owners`、`email.mailbox.setup` 等 → 只能经加密 Noise WebSocket 网关（`wss://*.metaaivm.com/v1/noise`）访问；
- `connectors.list`（设置 → 连接器 列表）同样只走网关；明文路径（`/api/hatch/connectors`、`/api/connectors`、网关 HTTP 主机）实测全部 401/404 或返回 SPA 外壳；
- `/connectors` 页面的 RSC 数据流只有 9.7KB 分包引用，不含连接器数据。

已尝试且确认无效的路径（不要重复踩）：`/api/email/*`、`/api/hatch/connectors`、`https://hatch.metaaivm.com/{,v1/}connectors`（含 Bearer edge token、`?auth_token=`、`?vm_id=`）、`/api/hatch/trpc/<猜测过程名>`（11 个全部 NOT_FOUND）。

**结论**：Muse 邮箱权限目前只能人工判定（muse.ai 设置 → 连接器 搜「MUSE邮箱」，有结果=已开通），再回到本工具编辑弹窗标记 `muse_mail`。列表新增了「Muse 邮箱」列（✉ 已开通 + 地址 / ✗ 未开通 / — 未知）。

---

## 5. HTTP 接口（`handlers.go`）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/` | 前端页面（go:embed） |
| GET | `/api/health` | 健康检查（含账号数） |
| GET | `/api/config` | 前端配置（是否需要访问令牌等） |
| POST | `/api/login` | 验证码登录一步式（可选流程） |
| POST | `/api/logout` | 退出登录（清服务端登录态；需 JSON 请求体，否则 415） |
| GET/POST | `/api/accounts` | 列表 / 新增（`accountInput`） |
| GET/PUT/DELETE | `/api/accounts/{id}` | 详情 / 更新 / 删除 |
| GET | `/api/accounts/{id}/secret` | 取明文敏感字段（前端「查看」用） |
| POST | `/api/accounts/{id}/fetch-invite` | 拉取邀请+订阅 |
| POST | `/api/accounts/fetch-invite-all` | 批量（并发 3） |
| POST | `/api/accounts/{id}/check-status` | 准入体检 |
| POST | `/api/accounts/check-all` | 批量体检 |
| POST | `/api/accounts/{id}/redeem` / `redeem-batch` | 单个 / 批量兑换 |
| POST | `/api/login/send-otp` / `verify` | 验证码两步登录（通用流程，返回 Cookie 由调用方保存） |
| POST | `/api/accounts/{id}/send-otp` | 行内验证码：用该账号邮箱+代理发码 |
| POST | `/api/accounts/{id}/verify-otp` | 行内验证码：校验 → 写回新 Cookie → **自动体检 + 拉取邀请/词元** |
| GET/PUT | `/api/settings`；POST `/api/settings/test-proxy` | 全局设置（含全局代理）与代理测试 |
| POST | `/api/accounts/{id}/touch` | 更新 `last_used_at` |
| GET/POST | `/api/export` / `/api/import` | 明文/密文导出导入（导入自动重加密） |

鉴权：`MUSE_ACCESS_TOKEN` 环境变量存在时校验 `X-Auth-Token` 头或 `?token=`；默认空=仅本机可访问。

---

## 6. 前端约定（`static/index.html`）

- 单文件、无构建步骤；改动后必须**重新编译**（`go:embed` 内嵌）。
- 双语：`LANG` 取自 `localStorage['muse_lang']`（`en`/`zh`），`t('中文原文')` 查 `I18N` 字典；**新文案必须同时加英文条目**，否则英文界面显示中文。
- 主题：`muse_theme`（`dark` 默认 / `light`），CSS 变量在 `:root`（深）与 `html[data-theme="light"]`（浅）两套定义，`toggleTheme()` 切换；新颜色一律走 `var(--*)`，禁止硬编码色值。
- 表格：`# / 账号 / 计划 / 状态 / 额度·词元 / Muse 邮箱 / 操作`；账号列首格内联 Cookie 状态点（◆/◇）；行按钮只有 体检 / 验证码 / 邀请 / 编辑 / 删除（备注·标签与 Cookie 列、单行兑换与查看 Cookie 按钮已于 2026-12-18 应用户要求移除，编辑弹窗内仍可维护备注/标签与查看 Cookie）。
- 布局：`main`/`footer` 最大宽度 1600px；账号列的副行聚合邀请码·体检·兑换状态。
- 统计卡竖条用语义 class（`.stat-total/--accent:var(--primary)`、`.stat-ok/var(--green)`、`.stat-bad/var(--red)`），随主题自动变浅色版配色；勿再写死内联 `--accent` 色值。
- 交互约定：
  - 「📋 复制」= **纯邀请码**，每行一个；
  - 「⬇️ 下载」= CSV（表头 `Email,Invite code,Remaining,Synced at`，UTF-8 BOM）；
  - 额度列显示 `topupBalance × 25` 词元，并附本周使用率；
  - 新增账号后自动触发「体检 + 拉取邀请」并在 toast 汇总。

---

## 7. 逆向工具 `tools/probe`（部署一变就靠它）

独立 Go 程序（独立 go.mod），编译：`cd tools\probe && go build -o probe.exe .`

| 模式 | 用途 |
|---|---|
| `fetch <url...>` | 带代理抓页面（打印状态与长度） |
| `save <dir> <url...>` | 抓取并落盘（文件名由 URL 生成），只打印状态 |
| `harvest <url> <dir>` | 抓页面并下载其全部 `/_next/static` 分包（支持断点续跑） |
| `grepactions <dir> [关键词]` | 在分包中提取 `createServerReference("40-48位hex", …)` 的 action ID |
| `ctx <dir> <关键词> [半径]` | 打印关键词上下文片段（逆向字段名、请求路径） |
| `paths <dir>` | 汇总 js 里的 `/api/...` 路径字面量 |
| `peek <cookie文件> <url...>` | 探测接口，只打印 JSON 键名与数值（不输出字符串值，避免泄露标识） |
| `trpc <cookie文件> <path...>` | 探测 tRPC 过程是否存在 |
| `rsc <url> [cookie文件] [dir]` | 以 RSC 头抓 Flight 流，提取分包与 hex ID |
| `gwa <html文件> <url...>` | 从页面里提取边缘 authToken 后请求网关（注意会回显 URL，勿在日志贴出） |
| `subtest <cookie文件> <actionID>` | 直接复现订阅 Server Action（验证新 action 是否可用） |
| `serve <cookie文件> [端口]` | 本地回环投递 Cookie（供浏览器上下文注入，避免明文进命令行） |

**抓新订阅 action 的标准流程**：用账号 Cookie 打开 muse.ai → 点左下角设置 → 观察 DevTools/Playwright 网络面板里 `POST https://muse.ai/` 的 `Next-Action` 与请求体 → `probe subtest <cookie> <id>` 独立验证 → 更新 `subscription.go` 两个常量 → 跑测试。

---

## 8. 构建、测试、运行

```powershell
# 环境：Go 工具链（本机 .tools\go\bin\go.exe 或系统 go），GOCACHE 可指向 .temp\gocache
cd D:\muse-account-manager

# 测试（当前全绿）
go test ./...
go vet ./...

# Windows 二进制
go build -trimpath -ldflags "-s -w" -o muse-manager.exe .

# Linux 静态二进制
$env:CGO_ENABLED=0; $env:GOOS='linux'; $env:GOARCH='amd64'
go build -trimpath -ldflags "-s -w" -o muse-manager-linux-amd64 .
$env:GOARCH='arm64'
go build -trimpath -ldflags "-s -w" -o muse-manager-linux-arm64 .

# 运行（开发）
$env:MUSE_PROXY='socks5://127.0.0.1:10808'; .\muse-manager.exe serve
# 运行（给用户）
.\启动账号管理.bat
```

发布（无 git 环境，或需要更新 Release 资产时）：

```powershell
.\tools\publish-device.ps1 -Tag v0.0.2 -ExpectOwner ztkv   # 设备码授权 + 一键发布（token 只在内存流转）
# 仅删除仓库：.\tools\publish-device.ps1 -DeleteRepo owner/name（scope 含 delete_repo）
# 已有 token：.\tools\publish-github.ps1 -Token <PAT> -Tag v0.0.2
# 或用 gh：先 .\tools\gh-auth-device.ps1 完成设备码授权，再 gh release upload …
```

有 git 时（本机已装 MinGit，含 GCM，`C:\Program Files\MinGit\cmd\git.exe`）：

```powershell
git add -A; git commit -m "..."; git push origin main   # 首次 push 会弹 GitHub 登录（GCM）
```

Docker 镜像（本机未装 Docker；镜像由 Actions 实测构建成功并已公开，匿名 pull token 验证可拉取）：`docker build -t ztkv/muse-manager:latest .`（ARM64 用 `docker buildx build --platform linux/arm64`）；容器绑定 0.0.0.0 故 `MUSE_ACCESS_TOKEN` 必填，数据卷 `./data:/app/data` 必须持久化（accounts.json 与 key.bin 成对）。GHCR 镜像由 `.github/workflows/docker.yml` 自动构建（`ghcr.io/ztkv/muse.ai-account-manager`，main 推送自动 latest、v* tag 自动版本号，用 GITHUB_TOKEN 登录，无需 PAT）。

**坑**：PowerShell 5.1 读无 BOM 的 UTF-8 脚本会按 ANSI 解析导致报错，.ps1 必须存为 UTF-8 **带 BOM**；发布脚本用 `$args` 数组 splat 会变成位置传参报错，必须显式命名传参。

**注意**：`data/`、`*.exe`、`muse-manager-linux-*`、`release-assets/demo-data/` 已在 `.gitignore`；发布脚本只按白名单上传，不会带出真实数据。

---

## 8.1 CLI 子命令

```
serve [-addr 127.0.0.1:8787] [-data data] [-open]
add -email … [-plan free] [-status active] [-login-type email_code|password|both] [-tags a,b] [-notes …]
list / show <ID或邮箱关键词> [-reveal]
invite <ID或邮箱关键词>        # 拉取邀请+订阅
check  <ID或邮箱关键词>        # 准入体检
redeem <ID或邮箱关键词> <邀请码>
login  <ID或邮箱关键词>        # 走验证码登录刷新 Cookie
set-proxy [代理地址]           # 设置/清除全局代理
delete <ID或邮箱关键词>
export <文件> / import <文件> [-mode merge|replace]
```

> 数据层已做加固（2026-11-27）：临时文件 + rename 原子写、Settings 独立原子保存、读接口返回克隆副本（防并发别名写穿）、`Snapshot()`/`Path()` 辅助方法、账号 ID 与状态合法性校验。
> 启动脚本 `启动账号管理.bat` 仅在 `MUSE_PROXY` 未定义时设默认值，并向程序透传额外参数（`%*`）。

## 9. 当前状态与待办

已完成（2026-11-26）：

- ✅ 订阅协议适配 2026-11-25 与 2026-12-18 两次部署（当前 `fetchSubscriptionAction=40b8543b…8472`，请求体不变），实测 `topupBalance=240000000`（60 亿词元）
- ✅ 列表行新增「📩 验证码」：按账号发码 → 输入验证码 → 服务端写回新 Cookie 并**自动刷新状态、词元、邀请人数**（`/api/accounts/{id}/send-otp`、`/verify-otp`）
- ✅ 「Muse 邮箱」列 + 手动标记（`muse_email` / `muse_mail`）+ 双语 i18n + README 双语说明
- ✅ 修复 Windows 下「连接被拒绝」文案为 `actively refused` 导致代理提示丢失的缺陷
- ✅ 三平台二进制重编译（7.48 / 7.30 / 6.82 MB）、`go test ./...` 全绿、`go vet` 干净、服务在 `http://127.0.0.1:8787` 运行（26 个账号）
- ✅ 2026-11-27 加固版已就位（`/api/logout`、CLI 扩展、原子写重构、克隆隔离）；工具链已迁入 `tools/`、发布草稿归入 `docs/`、`PROJECT.md` 入库

待办 / 可选方向：

1. **未推送 GitHub**（用户明确本轮暂不推送）：推送前需 PAT 或 gh 重新授权，脚本已就绪。
2. 本机**没有安装 git**，项目无 `.git`；如需版本控制，可安装 Git 后 `git init` 并把 `.gitignore` 之外的文件纳入。
3. Muse 邮箱权限目前靠人工标记；若将来要做自动探测，只剩两条路：实现 Noise 网关客户端（工作量大、易碎），或引入浏览器自动化（破坏零依赖约束，可作为外部可选脚本）。
4. 订阅 action ID 与部署绑定：muse.ai 每次改版都可能失效，失效时按第 7 节流程重抓。

---

## 10. 给 AI 的协作提示

- 改前端 = 改 `static/index.html` 后**必须重编译**，否则页面不变。
- 改协议常量前先用 `tools/probe subtest` 验证，再动 `subscription.go`，并同步更新 `subscription_test.go` 里的真实响应用例。
- 新增账号字段需同时改四处：`store.go Account`、`handlers.go accountInput/AccountView/toView`、`static/index.html` 编辑弹窗与行渲染、`store_test.go` 持久化用例。
- 任何真实邮箱、Cookie、邀请码、令牌都不得写入仓库、日志或回复正文；截图前先遮挡。
- 用户偏好：中文交流、直接推进（少反复确认）、交付可用的单文件工具、关注可用性与数据安全。

> AI生成
