---
name: huawei-cloud-devbridge-tunnel
description: |
  Create and manage DevBridge development tunnels on Huawei Cloud to securely expose local development services to remote devices.
  Based on DevBridge CLI v0.2.x+ (including v1.0.x) and API Key authentication.
  Use this skill when the user wants to: (1) install and configure the DevBridge CLI, (2) create/list/update/delete tunnels, (3) manage tunnel ports and protocols, (4) host local services through tunnels, (5) connect to remote tunnels from another device, (6) manage authentication and API Keys.
  Triggers include: user mentions "DevBridge", "开发隧道", "开发者隧道", "dev tunnel", "tunnel", "host local service", "expose local port", "connect tunnel", "托管本地服务", "隧道端口", "devbridge", "DevSpace", "开发空间隧道"
tags: [huawei-cloud, devbridge, tunnel, devtools, cloud]
---

# Huawei Cloud DevBridge Development Tunnel

Create and manage DevBridge development tunnels to securely expose local development services to remote devices via Huawei Cloud relay infrastructure.

## Overview

DevBridge is a development tunnel service that allows developers to expose local services (web servers, APIs, debug endpoints) to remote devices without opening public inbound ports. The CLI tool (`devbridge`) manages tunnels, ports, host connections, and connect sessions. Host and Connect both initiate outbound connections to the relay service, so the hosting device does not need a public inbound port.

### Architecture

- **Host device**: a local service (for example `localhost:8080`) plus `devbridge host` for the tunnel.
- **Relay service (Huawei Cloud)**: holds the tunnel (id), port, credentials and access policy; the public address is `https://<tunnelId>.<clusterId>.myhuaweicloud.com`.
- **Connect device**: `devbridge connect` maps the tunnel to a local address such as `localhost:8080`.
- Host and Connect both open **outbound** connections to the relay, so no inbound port is opened on the hosting device.

> **2026-09-20 域名升级通知**：DevBridge 隧道域名已切换，原 `*.cn-north-4-bridge.myhuaweicloud.com` 变更为新集群域名（如 `*.devbridge-s2.hwtunnel.com`）。**旧版端侧（v0.1.x）已无法连接**，必须使用 v0.2.x+ 并重新创建隧道。以 `devbridge host` 实际输出的 Tunnel URL 为准。

### Use Cases

- Remote debugging and integration testing with team members
- Sharing in-development web pages with stakeholders
- Receiving webhook callbacks during local development
- Accessing local services from mobile devices or other machines
- Temporarily exposing local APIs for demonstrations

### Typical User Expressions

- "Help me expose my local port 8080 to a remote device"
- "Create a development tunnel for my frontend dev server"
- "I need to share my local API with the team for testing"
- "Connect to a tunnel from another machine"
- "帮我把本地 8080 端口暴露给远程设备"

## Version Support

| Item | Requirement |
|------|-------------|
| CLI version | **v0.2.x+** (installed from official channel, e.g. 1.0.0-release / 0.3.0-release / 0.2.2-release) |
| Authentication | **API Key** (env `HW_API_KEY` or stdin to `devbridge auth login`) or interactive login |
| Tunnel domain | New cluster domain (`devbridge-s2.hwtunnel.com` etc.), shown in `devbridge host` output |
| Old versions | v0.1.x is NOT supported — AK/SK auth flags removed, old domain no longer connects |

## Dynamic Command Adaptation Layer

> **CRITICAL — All tunnel/port/host operations MUST go through `db_*` wrapper functions** (defined in `scripts/devbridge_cmd.sh`), NOT direct `devbridge` commands. Only `devbridge auth` and `devbridge version` are exempt.
>
> The DevBridge CLI may change flags between releases. The adaptation layer dynamically discovers supported flags via `devbridge <command> --help` before executing, making the skill **version-agnostic** within v0.2.x+. It also performs post-execution error recovery: parsing cobra errors to auto-recover from renamed flags, new required params, or renamed commands. If auto-recovery fails, the error is surfaced with a suggestion to run `devbridge <command> --help`.

### Adaptation Layer Functions

| Function | Replaces | Purpose |
|----------|----------|---------|
| `db_init` | — | Ensure CLI installed (v0.2.x+), authenticated (auto-login via `DEVBRIDGE_API_KEY`/`HW_API_KEY`) |
| `db_create` | `devbridge create` | Create tunnel, **returns just the tunnel ID** (stdout) |
| `db_port_create` | `devbridge port create` | Create port (adapts port, protocol, anonymous flags) |
| `db_host` | `devbridge host` | Start hosting **in background**, returns PID (stdout), tunnel URL (stderr) |
| `db_host_bg` | `devbridge host` in a background shell job | Background host (legacy alias, use `db_host` instead) |
| `db_connect` | `devbridge connect` | Start connect **in background**, returns PID (stdout) |
| `db_list` | `devbridge list` | List tunnels |
| `db_show` | `devbridge show` | Show tunnel details |
| `db_update` | `devbridge update` | Update tunnel |
| `db_delete` | `devbridge delete` | Delete tunnel |
| `db_delete_all` | `devbridge delete-all` | Delete all tunnels |
| `db_port_list` | `devbridge port list` | List ports |
| `db_port_delete` | `devbridge port delete` | Delete port (adapts port flag) |
| `db_limits` | `devbridge limits` | Show quota / usage / balance |
| `db_echo` | `devbridge echo` | Start diagnostic echo service |
| `db_ping` | `devbridge ping` | Ping a URI to test connectivity |
| `db_version` | `devbridge version` | Show CLI version |
| `db_auth_status` | `devbridge auth status` | Check auth status |
| `db_auth_login` | `devbridge auth login` | Login (interactive, or API key from env/stdin) |
| `db_tunnel_url` | — | Get tunnel public URL from host log (authoritative, do not construct manually) |
| `db_processes` | — | List running host/connect processes |
| `db_process_stop` | — | Stop a host/connect process by PID |
| `db_process_logs` | — | Get process logs by PID |

## Prerequisites

> **Prerequisite checks need consent before changing the machine or the account.** Read-only checks (`devbridge version`, `devbridge auth status`, `db_list`) run silently. Before `db_init` (1) installs the CLI, (2) upgrades a v0.1.x client, or (3) performs a login, tell the user what will change and get an explicit "yes". Credentials supplied out-of-band via `DEVBRIDGE_API_KEY` / `HW_API_KEY` count as consent for the login step. For approved automation only, set `DEVBRIDGE_AUTO_SETUP=1` (or `DEVBRIDGE_YES=1`) to skip the interactive prompt; never enable it by default.

```bash
source <skill_directory>/scripts/devbridge_cmd.sh
db_init
```

> **v0.2.x+ 只支持 API Key**：`--access-key / --secret-key / --security-token`（AK/SK）参数已移除，不要用 AK/SK 尝试登录（旧版 skill 的用法在 v0.2.x 无效）。API Key 在 DevBridge 管理页创建：`https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey`。

For automation environments, use an **API Key** (see [references/iam-policies.md](references/iam-policies.md)). API Keys are created at the DevBridge management page: `https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey`.

> **无浏览器环境（容器、SSH、CI Runner）：** 使用 API Key 登录。`devbridge auth login` 在检测到没有图形会话时会跳过浏览器等待，并提示改用 `HW_API_KEY` 或 stdin 传入密钥；登录回调超时也会给出同样的引导。

> **Install script note**: in non-interactive / headless environments, always pass `-s` (silent) to the install script: `... | bash -s -- -s`. Without it, the script may prompt "overwrite?" reading `/dev/tty` and fail where no terminal exists.

> **GitCode 私有仓库安装**：`npx skills add` 不支持 GitCode 私有仓库认证。不要把访问令牌拼接进 clone URL（会留在 shell 历史、进程参数与日志中）。先配置系统凭证助手（如 git-credential-manager / osxkeychain / libsecret）并交互式输入凭据，再正常 clone 并复制：
> ```bash
> git config --global credential.helper manager   # 或 osxkeychain / libsecret
> git clone https://gitcode.com/<org>/<repo>.git /tmp/repo   # 由凭证助手弹出认证，URL 不含密钥
> cp -r /tmp/repo/skills/devtools/devbridge/huawei-cloud-devbridge-tunnel/ "${SKILL_INSTALL_DIR:-$HOME/.agents}/skills/huawei-cloud-devbridge-tunnel/"
> ```

### Permission / Auth Failure Handling

When any DevBridge command fails due to invalid or missing credentials:

1. Check `devbridge auth status` — if not logged in, log in interactively or provide the API key via `HW_API_KEY` / stdin.
2. If using an API Key, verify it exists and is not expired/deleted: re-create at the API Key management page and inject via `HW_API_KEY`.
3. Read [references/iam-policies.md](references/iam-policies.md) for guidance.
4. Pause execution and wait for the user to confirm credentials have been updated before retrying.

### System Requirements

- Bash and `curl`, or PowerShell 5.1+
- x86-64 or ARM64 architecture
- Access to the DevBridge installation source
- Write permission to the `~/.huawei` directory

## Workflow

> **Creation exposes a service to the public network, so confirm before creating.** Read-only steps (check CLI → load adaptation layer → check auth) may run silently. Before `db_create` / `db_port_create` / `db_host`, summarize the resolved parameters (tunnel name, port, protocol, expiration, anonymous access) and get an explicit "yes". Anonymous access (`-a`) stays denied by default and requires a **separate explicit confirmation**. If `db_create` reports that the name exists, present a yes/no choice (是否复用现有隧道？) before reusing it.

### Default Parameters

| Parameter | Default Value |
|-----------|---------------|
| Tunnel name | `dev-tunnel-<random>` (e.g., `dev-tunnel-3847`) |
| Description | `开发隧道` |
| Expiration | `72` (hours) — CLI default; range 1–720 |
| Port | `8080` |
| Protocol | `auto` (options: http / https / auto) |
| Anonymous access | **Denied** (`--deny-anonymous` is the CLI default; use `-a` only when the user explicitly asks to allow anonymous access) |

> **Tunnel IDs** are 8-character strings of lowercase letters and digits 2–7, e.g. `abcd2345`. Always use the ID returned by `db_create` / `db_list`.

> **Security change**: anonymous access defaults to **deny**. Unlike older skill versions, do NOT pass `--anon allow` by default. Only allow anonymous when the user explicitly requests it or the content is explicitly public.

### Parameter Resolution

For each parameter, if the user explicitly specified a value, use it; otherwise use the default. Merge read-only values silently, but summarize the final set (tunnel name, port, protocol, expiration, anonymous access) and obtain confirmation before the first creating command.

- Tunnel name: user mentions a name (e.g., "创建一个叫 my-api 的隧道" → `my-api`)
- Port: user mentions a port number (e.g., "暴露 3000 端口" → `3000`)
- Description: user mentions a description (e.g., "描述是后端API" → `后端API`)
- Expiration: user mentions a time (e.g., "过期时间24小时" → `24`); otherwise 72
- Protocol: user mentions a protocol (e.g., "用https" → `https`); otherwise auto
- Anonymous access: user says "允许匿名访问" or "公网直接访问" → `-a`; otherwise **deny** (default)

### Quick Create Flow (when user says "创建隧道" without specifics)

```bash
source <skill_directory>/scripts/devbridge_cmd.sh
db_init
TUNNEL_NAME="dev-tunnel-$((RANDOM % 9000 + 1000))"
TUNNEL_ID=$(db_create "$TUNNEL_NAME" -d "开发隧道" -e 72)
db_port_create "$TUNNEL_ID" -p 8080 --protocol auto
db_host "$TUNNEL_ID"                  # 输出 PID 和 Tunnel URL 到 stdout
TUNNEL_URL=$(db_tunnel_url "$TUNNEL_ID")
echo "Tunnel ID: $TUNNEL_ID"
echo "Tunnel URL: $TUNNEL_URL"
```

> **注意：匿名访问默认禁止。** 上述流程创建的隧道默认 `--deny-anonymous`，公网访问会返回 `authentication required`。如果需要公网直接访问（如暴露 Web 服务给外部用户），在 `db_port_create` 时加 `-a`：
>
> ```bash
> db_port_create "$TUNNEL_ID" -p 8080 --protocol auto -a   # 允许匿名访问
> ```

### Full Workflow (when user provides specific parameters)

### Step 1: Install or Update DevBridge CLI

```bash
devbridge version
# 先向用户说明将安装/升级 CLI 并取得同意，再下载安装脚本到临时文件执行（避免管道直接执行）
curl -fsSL https://gitcode.com/CloudDeveloperDepartment/devbrige/releases/download/latest/install.sh -o /tmp/devbridge_install.sh
bash /tmp/devbridge_install.sh -s
devbridge version
```

### Step 2: Load Adaptation Layer & Authenticate

```bash
export PATH="$HOME/.huawei/bin:$PATH"
source <skill_directory>/scripts/devbridge_cmd.sh
db_init                       # 只读检查自动执行；安装/升级/登录会先请求同意
devbridge auth status         # 已登录即可直接继续；未登录时按提示引导用户完成登录
HW_API_KEY="$HW_API_KEY" devbridge auth login   # 仅在取得同意后登录；密钥不进入 argv
# 也可用：printf '%s' "$HW_API_KEY" | devbridge auth login
```

### Step 3: Create a Tunnel

```bash
# <name> = user-specified or "dev-tunnel", <description> = user-specified or "开发隧道", <expiration> = user-specified or 72
# Note: description only allows Chinese characters, digits, and letters (no spaces), max 64 characters
db_create <name> -d "<description>" -e <expiration>
```

> **Tunnel name conflict handling.** If `db_create` fails with "This tunnel name is already in use", confirm with the user before reusing anything:
> 1. Run `db_list` to find the existing tunnel.
> 2. Check usage status silently: `db_port_list <tunnelId>` (ports configured?), `ps aux | grep "devbridge host <tunnelId>" | grep -v grep` (active host?), `ps aux | grep "devbridge connect <tunnelId>" | grep -v grep` (active connect sessions?).
> 3. Display tunnel details and usage status: **active** (host running/sessions active — reusing may conflict), **idle** (ports configured but no active process — safe to reuse), or **empty** (no ports — needs setup).
> 4. Present yes/no choice: "隧道名称已存在，当前状态为 <active/idle/empty>，是否复用现有隧道？"
>    - **yes** — reuse existing tunnel, continue to Step 4 (skip Step 5 if already active).
>    - **no** — ask for a new tunnel name and retry.

### Step 4: Configure Ports

```bash
# <port> = user-specified or 8080, <protocol> = user-specified or auto
# Anonymous access: default deny; use -a only if user explicitly asks
db_port_create <tunnelId> -p <port> --protocol <protocol>
```

> **端口变更的生效机制：** 动态端口模式（`devbridge host <tunnelId>` 未显式指定 `-p`）下，运行中的 Host 会自动感知端口变更：`port create` / `port update` / `port delete` 后无需重启 Host，新增/移除的端口通常约 1 秒内生效。以 `host -p <ports>` 指定静态端口（或使用 `--token` 的固定端口模式）时，Host 只转发启动时指定的端口，需要重启才能生效，CLI 会输出明确提示与重启命令。

### Step 5: Host Local Service

> **CRITICAL — 本地服务必须监听 `0.0.0.0`（或 `::` 等全部地址），不能只监听 `127.0.0.1`/`localhost`。**
> `devbridge host` 会通过中继把公网请求转发到本机端口，而只绑定回环地址的服务不会接受来自非回环接口的连接。结果是**隧道可以创建成功、`db_host` 也正常返回 URL，但公网地址始终打不开**——这是静默失败，务必在 host 之前先校验监听地址。

**① 先检查本地服务监听地址**（在 host 之前执行）：

```bash
ss -tlnp | grep <port>
# ✅ 期望：LISTEN 0 511 0.0.0.0:<port> 0.0.0.0:*     （全部地址，公网可转发）
# ❌ 异常：LISTEN 0 511 127.0.0.1:<port> 127.0.0.1:*  （仅回环，公网访问必然失败）
# ❌ 异常：LISTEN 0 511 [::1]:<port> ...            （仅 IPv6 回环，同样失败）
```

> macOS 无 `ss` 时用 `lsof -nP -iTCP:<port> -sTCP:LISTEN`，观察输出中的监听地址是否为 `*:<port>` 或 `0.0.0.0:<port>`，而非 `127.0.0.1:<port>`。

**② 启动服务时显式绑定 `0.0.0.0`**（示例不再依赖默认值）：

```bash
nohup python3 -m http.server <port> --bind 0.0.0.0 > /tmp/devbridge-service.log 2>&1 &
db_host <tunnelId>                   # 后台托管，输出 PID 和 Tunnel URL 到 stdout
TUNNEL_URL=$(db_tunnel_url <tunnelId>)  # 获取权威公网 URL
echo "$TUNNEL_URL"
```

**③ 代码智能体生成的 Node/Python/Go 应用常把 host 写死为 `localhost`/`127.0.0.1`，或所用框架开发模式默认只绑回环地址**（并非所有脚手架都如此，务必以 `ss` 实际输出为准）。若检查结果为 `127.0.0.1`，改为显式绑定全部地址后再启动：

```python
# Flask
app.run(host="0.0.0.0", port=<port>)
```

```bash
# Django
python manage.py runserver 0.0.0.0:<port>
```

```javascript
// Node.js (Express / 原生 http)
server.listen(<port>, "0.0.0.0");
```

```go
// Go net/http
http.ListenAndServe("0.0.0.0:<port>", nil)
```

```bash
# Vite 开发服务器
npm run dev -- --host 0.0.0.0
```

> 若隧道已创建但公网地址仍无法访问，按 [references/troubleshooting.md](references/troubleshooting.md#host-issues) 中 Host 相关问题条目排查（监听地址 0.0.0.0、Host 在线状态、端口热加载）。

用 `devbridge show <tunnelId>` 可查看 **Host 在线状态**（在线/离线）；添加端口后若公网不可达，先确认 Host 在线状态再检查端口是否已被运行中的 Host 加载。

Alternative one-shot temporary tunnel: `devbridge host -p 8080 -e 8` (creates a temp tunnel and hosts immediately).

> ⚠️ **中继域名随集群变化**，严禁按文档拼接 URL。一律用 `db_tunnel_url <id>` 读取权威地址。

### Step 6: Connect from Remote Device

```bash
db_connect <tunnelId>
```

Access the service via `http://localhost:8080` on the remote device.

### Step 7: Cleanup

```bash
db_processes                    # List running processes
db_process_stop <pid>           # Stop host/connect process
db_delete <tunnelId>            # Delete tunnel (prompts for confirmation; --yes for approved automation)
```

## Core Commands

> **NOTE:** All commands show the `db_*` wrapper form. The adaptation layer automatically detects correct flag names for the installed CLI version.

### Authentication

| Command | Description |
|---------|-------------|
| `devbridge auth login` | Interactive login (opens browser), or login with `HW_API_KEY` when it is set. |
| `printf '%s' "$HW_API_KEY" \| devbridge auth login` | Pipe the API key through stdin (keeps it out of argv and shell history). |
| `devbridge auth login --api-key <key>` | Legacy flag; the key is visible in shell history and process argv, so prefer env or stdin. |
| `devbridge auth status` | Check current login status. |
| `devbridge auth logout` | Clear local credentials. |

> **Removed in v0.2.x**: `--access-key`, `--secret-key`, `--security-token` (AK/SK) are no longer supported. Use API Key instead.

### Tunnel Management

| Command | Description |
|---------|-------------|
| `db_create <name> -d <desc> -e <hours>` | Create a tunnel. |
| `db_list` | List active tunnels in the current workspace. |
| `db_show <tunnelId>` | Show tunnel details, including the **Host online status** field. |
| `db_update <tunnelId> -n <name> -d <desc> -e <hours>` | Update tunnel name/description/expiration. |
| `db_delete <tunnelId> [--yes]` | Delete a tunnel; confirms interactively unless `--yes` is passed by approved automation. |
| `db_delete_all [--yes]` | Delete all tunnels in the current workspace; requires typing `delete-all` unless `--yes` is passed. |
| `devbridge token <tunnelId> -s host` | Issue a new Host token. |
| `devbridge token <tunnelId> -s connect` | Issue a new Connect token. |
| `devbridge set <tunnelId>` | Set the default tunnel for this machine. |
| `devbridge unset` | Clear the default tunnel. |
| `db_limits` | Show account quota / usage / balance. |

### Port Management

| Command | Description |
|---------|-------------|
| `db_port_create <tunnelId> -p <port> --protocol <protocol>` | Create a port (anonymous access denied by default; add `-a` to allow). |
| `db_port_list <tunnelId>` | List tunnel ports. |
| `devbridge port show <tunnelId> -p <port>` | Show port details. |
| `devbridge port update <tunnelId> -p <port> -a` | Update port anonymous access policy (allow). |
| `devbridge port update <tunnelId> -p <port> --deny-anonymous` | Update port anonymous access policy (deny). |
| `db_port_delete <tunnelId> -p <port> [--yes]` | Delete a port; confirms interactively unless `--yes` is passed. |

### Host and Connect

| Command | Description |
|---------|-------------|
| `db_host <tunnelId>` | Host all configured ports of an existing tunnel. |
| `devbridge host -p 8080 -e 8` | Create a temporary tunnel and host immediately. |
| `HW_API_KEY="$HW_API_KEY" devbridge host <tunnelId>` | Host using an API Key taken from an environment variable (the key stays out of argv). |
| `devbridge host <tunnelId> --token "$DEVBRIDGE_TOKEN"` | Host using a JWT taken from an environment variable. |
| `db_connect <tunnelId>` | Connect to a tunnel and establish local port mapping. |
| `HW_API_KEY="$HW_API_KEY" devbridge connect <tunnelId>` | Connect using an API Key taken from an environment variable (the key stays out of argv). |

### Diagnostics

| Command | Description |
|---------|-------------|
| `db_echo` | Start an HTTP echo service on a local port (default random, 127.0.0.1) to verify tunnel links. |
| `db_ping <uri>` | Send HTTP ping to a URI, print status code and latency. `devbridge ping` 持续探测直到中断：正常时每 3 秒（可用 `DB_PING_SECONDS` 调整）由 `timeout` 结束并判定为连通；网络层失败（隧道断开/网关错误/请求未到达隧道服务）时 ping 立即以退出码 1 退出，`db_ping` 透传该失败；业务服务自身返回的 4xx/5xx 不视为连接失败，继续探测。`DB_PING_SECONDS=0` 时直通持续观测（需手动终止）。 |
| `devbridge -v <command>` | Enable debug logging for any command. |

## Parameter Confirmation

Confirm the resolved values (tunnel name, port, protocol, expiration, anonymous access) before the first creating command. Destructive commands (`db_delete`, `db_delete_all`, `db_port_delete`) always prompt for confirmation; `--yes` is accepted only for approved automation.

> **Native CLI confirmation:** `devbridge delete`, `devbridge delete-all`, and `devbridge port delete` also confirm on their own: an interactive terminal prompts `[y/N]` and only `y`/`yes` proceeds; `--yes` / `-y` skips the prompt; in a non-interactive environment without `--yes` the CLI fails safely without deleting. The skill's `db_*` wrappers keep their own confirmation layer and pass `--yes` to the CLI after confirmation.

| Parameter | CLI Flag | Default | Range / Constraint | Description |
|-----------|----------|---------|---------------------|-------------|
| `<name>` | `db_create` | `dev-tunnel-<random>` | Max 64 chars; letters, digits, Chinese; hyphen allowed inside (no underscores) | Tunnel name. |
| `-d` | `db_create`, `db_update` | `开发隧道` | Chinese chars, digits, letters only (no spaces), max 64 chars | Tunnel description. |
| `-e` | `db_create`, `db_update`, `host` | `72` (hours) | 1–720 hours | Expiration time. |
| `-n` | `db_update` | None | — | New tunnel name. |
| `-s` | `token` | Required | `host` or `connect` | Token scope. |
| `-p` | `db_port_create`, `db_port_delete` | `8080` | 1–65535 | Port number (`--port-number` in CLI). |
| `--protocol` | `db_port_create` | `auto` | `http`, `https`, `auto` | Protocol. |
| `-a` / `--allow-anonymous` | `db_port_create` | Not set (deny) | — | Allow anonymous access. |
| `--deny-anonymous` | `db_port_create` | default | — | Deny anonymous access (CLI default). |
| `-k` / `--api-key` | `host`, `connect` | None | — | API Key auth, skip token issuance. |
| `-t` / `--token` | `host`, `connect` | None | — | JWT token auth. |
| `-v` / `--verbose` | global | false | — | Enable debug logging. |
| `DB_PING_SECONDS` | `db_ping` (env) | `3` | `0` or positive | `0` = continuous observation (never ends automatically); non-zero = `timeout` window in seconds for the health-check probe; a network-level failure returns a non-zero exit code. |

> **Destructive operations** (`db_delete`, `db_delete_all`, `db_port_delete`) always require explicit confirmation: list the affected tunnel/port first, then wait for the user to type `yes` (or pass `--yes` only in approved automation via `DEVBRIDGE_YES=1`). `db_delete_all` additionally requires typing the phrase `delete-all` at the skill layer. After confirmation, the wrapper passes the CLI's native `--yes` flag when the installed CLI supports it.

> **Credential handling**: pass secrets through environment variables (`HW_API_KEY`, `DEVBRIDGE_API_KEY`, `DEVBRIDGE_TOKEN`) or pipe the login API key through stdin. Command-line flags are visible in process argv and shell history, so avoid literal keys/tokens in `--api-key` / `--token`.

## Output Format

### Tunnel Creation Output (`db_create`)

Returns **just the tunnel ID** on stdout (extracted from CLI text output):

```text
noh56s7x
```

### Tunnel Show Output (`db_show`)

`devbridge show <tunnelId>` includes a **Host Online Status** field (e.g. `Host Online Status: online` / `offline`, or Chinese `在线` / `离线` depending on `DEVBRIDGE_LANG`), indicating whether any Host is currently connected to the tunnel. Use it to distinguish "tunnel exists but Host is offline" from other failures.

### Host Output (`db_host`)

Returns PID and tunnel URL on stdout (labeled format, one per line):

```text
PID: 3519475
Tunnel URL: https://noh56s7x-8080.devbridge-s2.hwtunnel.com
```

Parse with grep: `PID=$(db_host <id> | grep -oP 'PID: \K\d+')`

Use `db_tunnel_url <tunnelId>` to get the authoritative URL (do not construct manually — domain may change across clusters).

### Port Creation Output

```text
Port added: TunnelId=noh56s7x, Port=8080
```

### Token Output

```text
Tunnel ID:     noh56s7x
Scope:         host
Lifetime:      24:00:00
Expires At:    2026-08-09 06:57:10 UTC
Token:         <token-value>
```

### List Output

```text
Tunnel ID  Name             Description  Tunnel Expiration  Port Count
dwskt2pg   dev-tunnel-5941  开发隧道     3 days             1
```

> **Note**: v0.2.x removed the `--json` output flag from `list` and `port list`. Use the text table output; parse with `awk`/`grep` if needed.

## Verification

For detailed verification steps, see [references/verification-method.md](references/verification-method.md).

Quick verification:

```bash
db_init                  # CLI installed + authenticated
db_version               # v0.2.x+
db_auth_status           # Logged in
db_list                  # Tunnels listed
db_port_list <tunnelId>  # Ports listed
db_processes             # Host process running
db_tunnel_url <tunnelId> # Public URL accessible
```

## Best Practices

1. **Check auth read-only, then ask before login** — `devbridge auth status` is safe to run silently; guide the user through login only when needed. API Key via `HW_API_KEY` is recommended for automation.
2. **Set reasonable expiration times** — Use the shortest expiration that covers your work session (default 72 hours, max 720 hours).
3. **Deny anonymous access by default** — Only allow (`-a`) when the user explicitly requests it or content is explicitly public.
4. **Use persistent tunnels for repeated work** — Create a tunnel once and reuse it with `db_host <tunnelId>`.
5. **Set a default tunnel for convenience** — Use `devbridge set <tunnelId>` to avoid specifying the tunnel ID repeatedly.
6. **Clean up after use** — Stop Host/Connect processes and delete tunnels when no longer needed.
7. **Prefer dynamic port mode for live changes** — `db_host <tunnelId>` without `-p` picks up `port create` / `port delete` changes automatically; static `-p` hosts require a restart after port changes.
8. **Never expose management interfaces** — Admin panels, debug endpoints, and data-modifying APIs should always have anonymous access disabled.
9. **Not for production use** — Development tunnels are for development, debugging, and temporary sharing only.
10. **Keep CLI upgraded (v0.2.x+)** — The 2026-09-20 domain switch invalidated old clients; older versions can no longer connect.

## Reference Documents

- [CLI Installation Guide](references/cli-installation-guide.md) — DevBridge CLI installation, PATH configuration, and verification.
- [API Key & Access](references/iam-policies.md) — API Key management, authentication methods, permission failure handling.
- [Verification Method](references/verification-method.md) — Step-by-step verification of installation, configuration, and functionality.
- [Acceptance Criteria](references/acceptance-criteria.md) — Pass/fail criteria for skill testing.
- [CLI Command Reference](references/cli-command-reference.md) — Complete CLI command reference with all parameters.
- [REST API Reference](references/rest-api-reference.md) — REST API for programmatic tunnel and port management.
- [Troubleshooting](references/troubleshooting.md) — Common issues and solutions.

## Notes

### Security

- **Never hardcode an API Key in scripts, logs, or config files.** Read it from `HW_API_KEY` / `DEVBRIDGE_API_KEY` at runtime, or pipe it to `devbridge auth login` on stdin. A key passed through `--api-key` is visible in argv and shell history.
- **Tunnel tokens are sensitive** — Do not write them to logs, URLs, code repositories, or long-term config files. Pass them via `DEVBRIDGE_TOKEN` when a JWT is required.
- **Anonymous access** means anyone with the tunnel address can access the port without DevBridge identity. It stays denied by default; enabling `-a` requires an explicit, separate confirmation and is only for intentionally public content.
- **`delete-all` is destructive** — It removes every tunnel in the current workspace. List tunnels with `db_list` first, then require the user to type `delete-all` (or pass `--yes` only in approved automation). 共享/复用工作区时尤其要避免连带删除他人隧道。

### Limitations

- Maximum 10 active tunnels per workspace (default quota).
- Tunnel expiration: 1-720 hours (default 72 hours).
- Port range: 1-65535, ports cannot be duplicated within the same tunnel.
- CLI does not support modifying an existing port's protocol — delete and recreate.
- Port commands do not support the `-d` (description) parameter.
- No bulk port deletion command — delete ports individually or delete the entire tunnel.
- Host and Connect are managed background processes — use `db_process_stop <pid>` to stop.
- `list` / `port list` no longer support `--json` output in v0.2.x.

### Compatibility

- DevBridge CLI v0.2.x+ supports x86-64 and ARM64 architectures.
- Linux/macOS requires Bash and `curl`; Windows requires PowerShell 5.1+.
- CLI installs to `~/.huawei/bin`; configuration and state are stored in `~/.huawei/devbridge`.
- Never commit `~/.huawei/devbridge` to version control or share between users.
- **Dynamic command adaptation** — The `scripts/devbridge_cmd.sh` adaptation layer makes this skill compatible with any DevBridge CLI v0.2.x+ version by dynamically discovering supported flags via `--help`. No version pinning required.
