# Troubleshooting Guide

This document covers common issues and their solutions when using DevBridge CLI (v0.2.x+).

## Table of Contents

1. [Installation Issues](#installation-issues)
2. [Authentication Issues](#authentication-issues)
3. [Tunnel Creation Issues](#tunnel-creation-issues)
4. [Port Management Issues](#port-management-issues)
5. [Host Issues](#host-issues)
6. [Connect Issues](#connect-issues)
7. [Network Issues](#network-issues)
8. [Permission / Auth Failure Issues](#permission--auth-failure-issues)

---

## Installation Issues

### Problem: `command not found: devbridge`

**Cause:** The CLI binary is not in PATH.

**✅ Correct fix:**

```bash
# Check if binary exists
ls -l "$HOME/.huawei/bin/devbridge"

# If exists, add to PATH
echo 'export PATH="$HOME/.huawei/bin:$PATH"' >> ~/.bashrc
source ~/.bashrc
```

**❌ Incorrect fix (forgetting to source the config):**

```bash
echo 'export PATH="$HOME/.huawei/bin:$PATH"' >> ~/.bashrc
# Forgot to run 'source ~/.bashrc' — PATH not updated in current session
```

### Problem: `permission denied: devbridge`

**Cause:** The binary lacks execute permission.

**Solution:**

```bash
chmod +x ~/.huawei/bin/devbridge
```

### Problem: Installation script fails with `unbound variable` / `/dev/tty: No such device`

**Cause:** Script detected an existing installation and prompted "overwrite?" reading `/dev/tty`; no terminal exists in headless/CI environments.

**Solution:** Always run the installer with the silent flag:

```bash
curl -fsSL https://gitcode.com/CloudDeveloperDepartment/devbrige/releases/download/latest/install.sh -o /tmp/devbridge_install.sh
bash /tmp/devbridge_install.sh -s
```

### Problem: Version is 0.1.x (old client cannot connect after 2026-09-20)

**Cause:** The installed client predates the tunnel domain switch from `*.cn-north-4-bridge.myhuaweicloud.com` to the new cluster domain.

**Solution:** Reinstall from the official channel (see [CLI Installation Guide](cli-installation-guide.md)) to get v0.2.x+, then **re-create tunnels** (old tunnels were invalidated).

### Problem: Installation script fails to download

**Cause:** Network issues or unsupported platform.

**Solution:**

1. Verify network connectivity to the installation source.
2. Check if a proxy is needed: `export https_proxy=<proxy-url>`
3. Verify OS and architecture: `uname -m` (should be `x86_64`/`amd64` or `aarch64`/`arm64`)

---

## Authentication Issues

### Problem: `devbridge auth login` does not open browser

**Cause:** No default browser configured, headless/container/SSH environment without a graphical session, or the login callback timed out.

**Solution:**

1. In headless / container / SSH environments, the CLI detects that no graphical session exists, skips the browser wait, and exits with guidance to use an API Key (`--api-key`). Use an **API Key** directly as below.
2. If a graphical session exists, the CLI prints a URL — copy and open it manually in a browser.
3. For headless environments, use an **API Key**:

```bash
export HW_API_KEY="<your-api-key>"
devbridge auth login --api-key "$HW_API_KEY"
```

### Problem: `Authentication failed: invalid credentials`

**Cause:** Invalid, expired, or deleted API Key.

**Solution:**

1. Re-create an API Key at `https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey` (full value shown only at creation; up to 20 per scenario).
2. Re-inject via environment variable and re-login:

```bash
export HW_API_KEY="<new-api-key>"
devbridge auth logout
devbridge auth login --api-key "$HW_API_KEY"
```

### Problem: `Authentication failed: access denied`

**Cause:** Credential lacks permission / wrong scenario.

**Solution:**

1. Check auth status: `devbridge auth status`.
2. Delete the old key and create a new DevBridge-scenario API Key at the management page.
3. Re-authenticate after the new key is injected.

**✅ Correct approach:**

```bash
# Check auth status, identify credential issue, re-create key, retry
devbridge auth status
# → Re-create API Key if deleted/expired
# → Inject via HW_API_KEY
devbridge auth login --api-key "$HW_API_KEY"
```

**❌ Incorrect approach:**

```bash
# Repeatedly retrying without fixing credentials
devbridge create my-tunnel -d "测试" -e 8
# → Error: authentication failed
devbridge create my-tunnel -d "测试" -e 8
# → Error: authentication failed (still fails)
```

---

## Tunnel Creation Issues

### Problem: `Failed to create tunnel: quota exceeded`

**Cause:** Account has reached the maximum number of tunnels (default 10 per workspace).

**Solution:**

1. List existing tunnels: `devbridge list`
2. Check usage: `devbridge limits`
3. Delete unused tunnels: `devbridge delete <tunnelId>`

### Problem: `Failed to create tunnel: invalid name`

**Cause:** Tunnel name contains invalid characters.

**Solution:**

- Use letters, numbers, and hyphens; no spaces in descriptions.
- Example: `devbridge create my-tunnel-001 -d "测试隧道"`

### Problem: `Failed to create tunnel: network error`

**Cause:** Cannot reach DevBridge service.

**Solution:**

1. Check network connectivity.
2. Run a bounded probe: `timeout 5 devbridge ping <uri>` (or Ctrl+C after watching a few lines).
3. Confirm your client is v0.2.x+ (old clients cannot connect after the domain switch).

---

## Port Management Issues

### Problem: `Port already exists`

**Cause:** The port number is already in use on the tunnel.

**Solution:**

1. List existing ports: `devbridge port list <tunnelId>`
2. Use a different port number, or delete the existing port first:

```bash
devbridge port delete <tunnelId> -p 8080
devbridge port create <tunnelId> -p 8080 --protocol auto
```

### Problem: `Invalid port number`

**Cause:** Port number is out of valid range.

**Solution:**

- Use port numbers between 1 and 65535.
- Ports below 1024 may require elevated privileges.

### Problem: Need to change a port's protocol

**Cause:** CLI does not support modifying an existing port's protocol.

**Solution:** Delete the port and recreate with the new protocol:

```bash
devbridge port delete <tunnelId> -p 8080
devbridge port create <tunnelId> -p 8080 --protocol https
```

---

## Host Issues

### Problem: `Host failed: local service not reachable`

**Cause:** No service is running on the specified local port, or the service listens only on the loopback address.

**Solution:**

1. Check the listening address first — not just whether the process is alive:

```bash
ss -tlnp | grep 8080
# ✅ Expected: LISTEN 0 511 0.0.0.0:8080 0.0.0.0:*
# ❌ Problem:  LISTEN 0 511 127.0.0.1:8080 127.0.0.1:*   (loopback only)
```

1. If the address is `127.0.0.1`/`::1`, rebind to `0.0.0.0` (see the entry below) and restart the service before running `devbridge host`.
1. If the address is already `0.0.0.0`, confirm the service responds:

```bash
curl http://localhost:8080
```

1. Start the service before running `devbridge host`.

### Problem: Tunnel created but the public URL is unreachable (Host is running)

**Cause:** The local service listens only on the loopback address (`127.0.0.1`/`localhost`/`::1`) instead of `0.0.0.0`. `devbridge host` can still create the tunnel and print a public URL, but relay traffic forwarded to the host's non-loopback interface never reaches the service — a silent failure.

> ⚠️ A successful `curl http://localhost:<port>` does **not** prove the bind is correct: loopback curl succeeds even if the service binds only `127.0.0.1`. Check the listening address directly.

**Solution:**

1. Check the actual listening address:

```bash
ss -tlnp | grep <port>
# ✅ Expected: LISTEN 0 511 0.0.0.0:<port> 0.0.0.0:*
# ❌ Problem:  LISTEN 0 511 127.0.0.1:<port> 127.0.0.1:*   (loopback only)
```

1. If it is `127.0.0.1`/`::1`, bind the service to `0.0.0.0`: `python3 -m http.server <port> --bind 0.0.0.0`; Flask `app.run(host="0.0.0.0")`; Django `runserver 0.0.0.0:<port>`; Node `server.listen(<port>, "0.0.0.0")`; Go `http.ListenAndServe("0.0.0.0:<port>", nil)`; Vite `npm run dev -- --host 0.0.0.0`.
1. Restart the service so it listens on the new address; verify with `ss -tlnp | grep <port>` that it is now `0.0.0.0:<port>`.
1. If needed, restart the host process (`db_process_stop <pid>` then `db_host <tunnelId>`).
1. Get the authoritative public URL with `db_tunnel_url <tunnelId>` (do not construct the domain manually) and verify access again.

### Problem: Tunnel exists but public URL returns 404 or 502/503 (`host offline`)

**Cause:** The tunnel exists, but no Host is currently connected to it (or the gateway has not yet returned a dedicated offline status). A missing/expired tunnel also yields `404 tunnel not found`, so the two cases can look the same.

**Solution:**

1. Run `devbridge show <tunnelId>` and check the **Host Online Status** field:
   - **Online** — at least one Host is connected; check the local service, port configuration and protocol.
   - **Offline** — no Host is connected; start it with `db_host <tunnelId>`.
2. If the tunnel was deleted or expired, recreate it and reconfigure ports.
3. If the URL returns `502`/`503` with `Retry-After`, wait for the indicated time and retry; the gateway is reporting that the tunnel has no Host serving it.

### Problem: A newly added (or deleted) port does not take effect while Host is running

**Cause:** If Host was started with explicit static ports (`devbridge host <tunnelId> -p <ports>`, or fixed ports from `--token`), it forwards only those ports. In dynamic port mode (`devbridge host <tunnelId>` without `-p`), the running Host refreshes the tunnel's port list automatically (about once per second), so port changes usually take effect within about a second without a restart.

**Solution:**

1. Check **Host Online Status** with `devbridge show <tunnelId>`; if Offline, start the Host.
2. Confirm whether Host was started with `-p`. If so, restart it with the updated port list; the CLI prints the restart command in its hint.
3. For dynamic mode, wait about a second after `port create` / `port delete` and try the public URL again.
4. If the port is still unreachable, check that the local service listens on `0.0.0.0` (see above) and that the port's anonymous-access policy allows the intended access.

### Problem: `Host failed: tunnel expired`

**Cause:** The tunnel has reached its expiration time.

**Solution:**

1. Check tunnel status: `devbridge show <tunnelId>`
2. If expired, create a new tunnel and reconfigure ports.
3. Host can also create a temporary tunnel: `devbridge host -p 8080 -e 8`.

### Problem: `Host disconnected unexpectedly`

**Cause:** Network interruption or service crash.

**Solution:**

1. Check local service status.
2. Check network connectivity.
3. Restart host: `devbridge host <tunnelId>`
4. Use debug logging for details:

```bash
devbridge -v host <tunnelId>
```

### Problem: Host output shows old domain (`cn-north-4-bridge`)

**Cause:** Client is outdated (v0.1.x); the 2026-09-20 domain switch invalidated old endpoints.

**Solution:** Upgrade to v0.2.x+ and recreate tunnels.

---

## Connect Issues

### Problem: `Connect failed: tunnel not found`

**Cause:** The tunnel ID is incorrect or the tunnel has been deleted.

**Solution:**

1. Verify the tunnel ID: `devbridge show <tunnelId>`
2. If deleted, request the correct tunnel ID from the host operator.

### Problem: `Connect failed: local port in use`

**Cause:** The local port is already occupied by another process.

**Solution:**

1. Find and stop the process using the port:

```bash
lsof -i :8080
kill <PID>
```

2. Release the port or change the local service port, then reconnect.

### Problem: `Connection drops frequently`

**Cause:** Unstable network or idle timeout.

**Solution:**

1. Check network stability.
2. The CLI automatically reconnects on transient failures.
3. If issues persist, restart the connect session.

---

## Network Issues

### Problem: `Connection timeout`

**Cause:** Firewall or network restrictions blocking DevBridge traffic.

**Solution:**

1. Check firewall rules for outbound HTTPS (443) access.
2. Configure proxy if needed:

```bash
export https_proxy=http://<proxy-host>:<proxy-port>
devbridge host <tunnelId>
```

### Problem: `SSL certificate verification failed`

**Cause:** Corporate proxy intercepting SSL traffic.

**Solution:**

1. Configure the proxy's CA certificate.
2. Contact your network administrator for the CA certificate.
3. Set the certificate path:

```bash
export SSL_CERT_FILE=/path/to/ca-bundle.crt
```

### Problem: Public URL returns HTTP 429 (Too Many Requests)

**Cause:** The relay's data-plane rate limit was hit:

- Response body `rate limit exceeded` — the per-(tunnel, port) HTTP request-rate limit was exhausted.
- Response body `too many concurrent connections` — the per-tunnel concurrent-connection limit was reached.

**Solution:**

1. Read the response body to distinguish which limit was hit.
2. Reduce request rate or close idle connections / lower concurrency.
3. Retry with backoff (and jitter); when the gateway returns `Retry-After`, wait for the indicated time before retrying. Do not retry tightly — it keeps the limit exhausted.

### Problem: Old domain no longer works

**Cause:** 2026-09-20 domain switch: old `*.cn-north-4-bridge.myhuaweicloud.com` endpoints stopped working; old clients cannot connect.

**Solution:** Upgrade client to v0.2.x+ and recreate tunnels. New addresses use the new cluster domain, e.g. `https://<tunnelId>.<clusterId>.myhuaweicloud.com` (in practice `*.devbridge-s2.hwtunnel.com`).

---

## Permission / Auth Failure Issues

### Problem: `401 Unauthorized` / `token not found`

**Cause:** Missing or invalid API Key.

**Solution:**

1. Re-create an API Key at `https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey`.
2. Inject and re-login: `export HW_API_KEY="<your-api-key>"` then `devbridge auth login` (the CLI reads the env var, so the key never appears in argv).

### Problem: `403 Forbidden: token expired`

**Cause:** API Key deleted/revoked.

**Solution:**

```bash
devbridge auth logout
export HW_API_KEY="<new-api-key>"
devbridge auth login --api-key "$HW_API_KEY"
```

---

## Getting Help

If the issue persists after trying the solutions above:

1. **Enable verbose logging** for detailed logs:

```bash
devbridge -v <command>
```

2. **Check version** — ensure you are using v0.2.x+ (latest recommended):

```bash
devbridge version
```

3. **Collect diagnostic information:**

```bash
devbridge auth status
devbridge list
devbridge -v <failing-command>
```

4. **Contact Huawei Cloud support** with the diagnostic information.
5. Report issues to the DevBridge team: DevBridge team Issue feedback (see official docs).