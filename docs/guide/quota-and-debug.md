---
title: Quota query and debug tools
description: Use limits to query quota, and echo and ping to debug the tunnel link.
---

# Quota query and debug tools

<p class="lead">The DevBridge CLI provides quota query and link debugging commands to help you confirm resource usage and troubleshoot connection issues.</p>

## View quota and usage

Use `devbridge limits` to view the current account's quota and usage:

```bash
devbridge limits
```

The output includes:

| Item                              | Description                                                                                                 |
| --------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| Reset time                        | The point in time when quota metering resets.                                                               |
| Traffic quota / traffic used      | The traffic limit and current usage of tunnel forwarding.                                                   |
| Active tunnels                    | The number of valid tunnels in the current workspace.                                                       |
| Tunnel / port / Host limits       | The maximum allowed count for each resource.                                                                |
| Tunnel bandwidth limit            | The bandwidth limit of a single tunnel.                                                                     |
| Per-port HTTP request-rate limit  | The token-bucket request-rate limit for one `(tunnel, port)` pair; see [Limit semantics](#limit-semantics). |
| Concurrent connections per tunnel | The hard concurrent-connection limit shared by all ports of one tunnel.                                     |

::: tip When to check quotas

- When creating a tunnel or port fails, check whether you've hit the count limit.
- When Host or Connect traffic looks abnormal, check whether you've hit the traffic or bandwidth limit.
- When requests are rate-limited, check whether you've hit the request-rate or concurrent-connection limit.
- When a public URL returns `429`, check the response body (`rate limit exceeded` vs. `too many concurrent connections`) and see the [troubleshooting guide](../reference/troubleshooting.md); also read `Retry-After` once the gateway returns it.

:::

## Limit semantics

The `devbridge limits` output shows the configured limit values; the relay gateway enforces them on the data plane as follows.

### HTTP request-rate limit (500 requests/minute)

`maxHttpRequestsPerMinutePerPort` (500 requests/minute) is enforced as a token bucket keyed by `(tunnel, port)`:

- **Burst capacity equals the per-minute limit**: a new bucket starts full with 500 tokens and refills at 500 tokens per minute (about 1 token every 120 ms).
- **First-minute burst can theoretically reach about 2×**: because the bucket starts full and keeps refilling, the token-bucket model puts the theoretical first-minute ceiling at roughly 1000 requests (a model extrapolation, not an empirical guarantee). This is why a single connection sending 800 requests/minute can succeed without a `429`.
- **The 501st rapid request is rejected before tokens refill**: once the initial burst is consumed, a request that arrives before the next token is added receives `429` with body `rate limit exceeded`.
- **Scope**: each `(tunnel, port)` pair has its own bucket; requests to different ports or tunnels do not share it.

### Concurrent connection limit (100 per tunnel)

`maxConnectionsPerPort` (100) is a **hard concurrency limit shared by the whole tunnel**, not by a single port (the field name is historical):

- All ports of the same tunnel share the 100 concurrent connections.
- The 101st concurrent connection receives `429` with body `too many concurrent connections`.
- Closing an existing connection releases a slot; retrying after that succeeds when a slot is free.

### Rate-limit response headers

Once the relay-gateway rollout lands, data-plane `429` responses from the relay gateway will carry:

- `Retry-After`: how long the client should wait before retrying.
- `RateLimit-Limit`, `RateLimit-Remaining`, `RateLimit-Reset`: current allowance information.

::: warning Current gateway behavior
These headers are implemented by the relay gateway, which is not part of this repository; the rollout is tracked as a cross-repository dependency in [huaweicloud/devbridge-infra#33](https://github.com/huaweicloud/devbridge-infra/pull/33) and is not verified end to end in this repository. Until the gateway you connect to returns them, distinguish the two limits only by the plain-text body (`rate limit exceeded` vs. `too many concurrent connections`) and retry with your own backoff and jitter.
:::

When the headers are present, use `Retry-After` as the primary wait signal; always use the body text to tell which limit was hit.

### Client recommendations

- Read `Retry-After` when present and retry after that interval with backoff and jitter; when the header is absent, apply your own backoff and jitter; do not retry immediately in a tight loop.
- Cap the connection pool per tunnel at 100 or lower, and share that budget across all ports of the tunnel instead of setting 100 per port.
- Spread traffic across multiple tunnels or ports when a single `(tunnel, port)` bucket is saturated.
- Reuse keep-alive connections and close idle ones; a browser may open 6–10 connections per page, and long-lived connections (SSE/WebSocket) also occupy slots.

## Use echo to verify the link

`devbridge echo` starts an HTTP echo service that returns detailed request information, for verifying that the Host and Connect link is working.

### Start the echo service

```bash
# Random port by default, listening on 127.0.0.1
devbridge echo

# Specify the port and listening address
devbridge echo -p 8080 -i 0.0.0.0
```

| Flag | Description                             |
| ---- | --------------------------------------- |
| `-p` | Listening port; random by default.      |
| `-i` | Listening address, default `127.0.0.1`. |

### Verify together with Host

1. Start the echo service in terminal 1:

   ```bash
   devbridge echo -p 8080
   ```

2. Start Host in terminal 2 to host port `8080`:

   ```bash
   devbridge host -p 8080
   ```

3. On another device, access the tunnel URL through Connect or a browser. If you get the echo service's response back, the link is working.

The echo service returns request details (method, path, headers, and so on) rather than a directory listing like `python3 -m http.server`, making it useful for confirming whether a request arrives correctly.

## Use ping to probe connectivity

`devbridge ping` sends HTTP ping probes to a URI and prints the status code and latency, for checking whether a tunnel URL is reachable. It keeps probing until interrupted (`Ctrl+C` / SIGTERM); a 4xx/5xx from the tunneled service itself is treated as a normal response and probing continues, while a transport-level failure (tunnel disconnected, gateway error, or the request not reaching the tunnel service) prints the error line and exits immediately with code 1.

### Basic usage

```bash
# Probe a tunnel URL, default interval 1000 ms
devbridge ping https://<tunnelId>-8080.devbridge-s2.hwtunnel.com

# Specify the probe interval (milliseconds)
devbridge ping https://<tunnelId>-8080.devbridge-s2.hwtunnel.com -i 500
```

You can also probe a local port (for example, after Connect sets up mappings):

```bash
devbridge ping http://127.0.0.1:8080 -i 3000
```

Output looks like:

```text
HTTP 200 OK -- 4 ms
```

| Flag | Description                                   |
| ---- | --------------------------------------------- |
| `-i` | Probe interval in milliseconds, default 1000. |

### Probe scenarios

| Probe target                          | Description                                                  |
| ------------------------------------- | ------------------------------------------------------------ |
| Tunnel public URL                     | Verify that Host is running and the tunnel URL is reachable. |
| `http://127.0.0.1:<port>`             | Verify that Connect's local mapping works.                   |
| `http://127.0.0.1:<port>` (Host side) | Confirm the local service is listening.                      |

Press `Ctrl+C` to stop probing.

## Debug logging

Append `-v` / `--verbose` to any command to enable debug-level logging, which prints diagnostic information such as the request address, retry count, and time taken:

```bash
devbridge -v host <tunnelId>
devbridge connect <tunnelId> --verbose
devbridge -v list
```

`--verbose` doesn't print API keys or tokens in plaintext.

## Related content

- [CLI command reference](../reference/cli.md)
- [Host: expose local services](./host.md)
- [Connect: connect to remote services](./connect.md)
- [Troubleshooting](../reference/troubleshooting.md)
