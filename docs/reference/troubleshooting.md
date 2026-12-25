---
title: Troubleshooting
description: Troubleshoot DevBridge installation, login, tunnel, Host, and Connect issues.
---

# Troubleshooting

<p class="lead">First confirm the local command, identity, tunnel status, and port configuration, then check the network connectivity of Host and Connect.</p>

## devbridge command not found

Confirm the default install directory exists and add it to the current terminal's `PATH`:

```bash
export PATH="$HOME/.huawei/bin:$PATH"
devbridge version
```

If you use PowerShell, run:

```powershell
$env:Path = "$HOME/.huawei/bin;$env:Path"
devbridge version
```

If it still fails, rerun the [official installation command](../guide/install.md) and check the output.

## Install script fails to download

Check:

1. whether the current network can reach the install address
2. whether DNS and the HTTPS proxy work
3. if you're using the Bash method, whether `curl` is available
4. if you're using the PowerShell method, whether `irm` is available
5. whether the install address is complete and not wrapped or truncated

Don't switch to an install script of unknown origin when a download fails.

## Login fails or credentials expire

First check the status:

```bash
devbridge auth status
```

Then log in again:

```bash
devbridge auth logout
devbridge auth login
```

When logging in with an API key, confirm the key is valid and hasn't expired. When passing it via an environment variable, check that `HW_API_KEY` is set correctly.

## Tunnel not found

```bash
devbridge list
devbridge show <tunnelId>
```

Common causes:

- tunnel ID entered incorrectly
- the current login identity doesn't belong to the tunnel's workspace
- the tunnel has expired or been deleted
- the current environment is connected to a different cluster or region

## Can't create more tunnels

Each workspace holds up to 10 valid tunnels by default. Run:

```bash
devbridge list
```

Reuse an existing tunnel, or delete tunnels you no longer need.

## Host can't connect

Confirm in order:

1. `devbridge auth status` shows valid credentials
2. `devbridge show <tunnelId>` can read the tunnel
3. `devbridge port list <tunnelId>` includes the ports to host
4. the local service is actually listening on that port
5. the current network can reach DevBridge

Check the local port:

```bash
curl -v http://127.0.0.1:8080
```

If the port uses `https`, check over HTTPS and confirm the certificate and local service configuration are correct.

## Connect can't access the service

Confirm:

- the Host process is still running
- Connect and Host use the same tunnel
- the port still exists
- the current identity can access the non-anonymous port
- the local port on the Connect device isn't in use
- the port protocol matches the local service on the Host side

Connect's automatic reconnection handles brief network interruptions and Host registration races after a gateway restart; it can't recover tunnels that have been deleted or expired.

### Connect WebSocket close codes

The gateway reports tunnel state through WebSocket application close codes:

| Close code | Meaning                                                                            | Connect behavior                                                                                                                                                                                                                                                                                           |
| ---------- | ---------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `4002`     | Tunnel not found (older gateways may also send this while the Host is registering) | If this process has connected before, or a one-time tunnel existence probe succeeds, Connect retries with the normal bounded backoff (at most 5 consecutive failures) and resumes local listeners after the Host registers. If the tunnel really is missing or the probe fails, Connect exits immediately. |
| `4004`     | Host offline: the tunnel exists but no Host has registered yet                     | Connect retries with the same bounded backoff and exits after the attempts are exhausted. Older gateways may send policy violation `1008` with reason `host offline`, which has the same meaning.                                                                                                          |

This matches the HTTP `503` + `Retry-After` + `host offline` contract for a tunnel with an offline Host tracked in issue #50. A missing or expired tunnel still fails fast instead of entering the retry loop.

## Public URL returns 404 or 503

A public URL (`https://<tunnelId>-<port>.devbridge-s2.hwtunnel.com`) reflects the tunnel and Host state:

| Status code                                 | Meaning                                               | Action                                                                   |
| ------------------------------------------- | ----------------------------------------------------- | ------------------------------------------------------------------------ |
| `404` with `tunnel not found`               | The tunnel does not exist or has expired.             | Check the tunnel ID; confirm with `devbridge show <tunnelId>`.           |
| `404` with `port not bound`                 | The port is not configured on this tunnel.            | Run `devbridge port list <tunnelId>`.                                    |
| `503` with `Retry-After` and `host offline` | The tunnel exists but no Host is currently connected. | Wait for the `Retry-After` interval and retry; restart the Host process. |

::: warning Server-side boundary
The public status code is decided by the gateway (relay service), which is not part of this repository. The target contract is `404 tunnel not found` for a missing or expired tunnel and `502`/`503` plus `Retry-After` for a tunnel whose Host is offline. Implementing it is tracked as a cross-repository dependency of issue #50 and is not verified end to end in this repository. Until the gateway ships it, an offline Host may still produce `404 tunnel not found`; use the **Host Online Status** field of `devbridge show <tunnelId>` to tell the two cases apart.
:::

### A newly added port is still unreachable

Check, in order:

1. `devbridge show <tunnelId>` reports `Host Online Status: online`;
2. `devbridge port list <tunnelId>` contains the port;
3. the Host runs in dynamic port mode (`devbridge host <tunnelId>` without `-p`). A Host started with explicit ports forwards only that list, so restart it: `devbridge host <tunnelId> -p <ports>`;
4. the local service behind the new port is listening on the Host machine.

## Public URL returns 429

A public URL returning `429` comes from the relay gateway's data-plane rate limiter. The plain-text response body tells which limit was hit:

| Body                              | Meaning                                                                                                  | Action                                                                                                                                                                                                                                                                                                                                                                                                                               |
| --------------------------------- | -------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `rate limit exceeded`             | The `(tunnel, port)` request-rate token bucket (500 requests/minute) is exhausted.                       | Distinguish limits by body text; once infra PR #33 is deployed, read `Retry-After` and retry after that interval with backoff and jitter (before then, use your own backoff). Reduce the request rate. The bucket starts full at 500 and refills at 500/minute, so the token-bucket model extrapolates a theoretical first-minute ceiling of about 1000 requests; the 501st rapid request is rejected before the next token arrives. |
| `too many concurrent connections` | The tunnel-wide hard limit of 100 concurrent connections (shared by all ports of the tunnel) is reached. | Wait for existing connections to close or close idle ones, then retry with backoff and jitter; once infra PR #33 is deployed, read `Retry-After` (before then, use your own backoff). Cap the connection pool across all ports of the tunnel at 100 or lower.                                                                                                                                                                        |

Once infra PR #33 is deployed, both responses will also carry `Retry-After` and `RateLimit-Limit` / `RateLimit-Remaining` / `RateLimit-Reset` headers. The current production gateway does not return these headers yet, so until then tell the two limits apart only by the body text and back off on your own; see [Limit semantics](../guide/quota-and-debug.md#limit-semantics).

Common causes:

- a browser opens 6–10 connections per page over HTTP/1.1 keep-alive
- multiple users or devices share the same tunnel
- long-lived connections (SSE, WebSocket, streaming) occupy slots without finishing
- a retry loop that ignores the `Retry-After` hint (or, before it is available, does not back off on its own) keeps the bucket empty

If a Host or Connect WebSocket is closed with application code `4001` and reason `retry after Ns`, the gateway is rejecting the connection for the same quota or concurrency limits. The Go SDK returns an error matching `ErrQuotaExceeded` with the suggested wait in the error message and in `*sdk.QuotaExceededError` (`RetryAfter`); its reconnect loop treats quota rejection as terminal, so retry from the application after that delay.

## Incorrect HTTP and HTTPS behavior

View the port protocol:

```bash
devbridge port show <tunnelId> -p 8080
```

If the local service is plain HTTP, the protocol should be `http`; use `https` when the local service handles TLS itself; use `auto` only when auto-detection is genuinely needed.

The current CLI doesn't support changing an existing port's protocol directly. To change it, delete the port and recreate it with the correct protocol:

```bash
devbridge port delete <tunnelId> -p 8080
devbridge port create <tunnelId> -p 8080 --protocol http
```

## Still unresolved

Collect the following non-sensitive information:

- `devbridge version`
- operating system and architecture
- the commands you ran, excluding API keys and tokens
- tunnel ID, port, and protocol
- the time the error occurred
- the error message, already redacted

Don't submit full credentials, JWTs, the configuration directory, or terminal transcripts containing secrets.
