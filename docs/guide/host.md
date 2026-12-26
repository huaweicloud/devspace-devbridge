---
title: "Host: expose local services"
description: Use Host mode to connect one or more local ports to DevBridge.
---

# Host: expose local services

<p class="lead">Host runs on the device that provides the service, and registers the local ports with DevBridge through an outbound connection.</p>

## Host an existing tunnel

First, confirm the local service is listening:

```bash
python3 -m http.server 8080
```

Confirm that the corresponding port is configured on the same tunnel by running:

```bash
devbridge port list <tunnelId>
```

Then host the ports of that tunnel:

```bash
devbridge host <tunnelId>
```

Host automatically requests a new Host token, loads the tunnel's full port configuration, connects to the relay service, and begins forwarding. The command keeps running in the foreground; press `Ctrl+C` to stop it.

To apply a port list to an existing tunnel while hosting, pass `-p`:

```bash
devbridge host <tunnelId> -p 8080 -p 3000
```

The listed ports replace the tunnel's configured port list: missing ports are created with the `auto` protocol and anonymous access denied, and ports not in the list are removed from the tunnel. The Host then forwards these ports in static mode. After changing the port configuration, restart the Host with the updated list. See [How port changes take effect](./ports.md#how-port-changes-take-effect).

## Create and host immediately

When you don't have a reusable tunnel, you can have Host create a temporary tunnel:

```bash
devbridge host -p 8080 -d "tunnel description" -e 8
```

Here `-d` and `-e` apply to the new tunnel: they set the tunnel description and the expiration in hours, respectively. They are not port parameters.

If you need a stable address, multiple ports, or explicit access policies, configure them first with `devbridge create` and `devbridge port create`, then start Host.

## Use an existing token

When integrating other clients or skipping API calls, you can provide a JWT token directly:

```bash
devbridge host <tunnelId> --token <jwt>
```

The `--token` mode skips token issuance and port lookup; the gateway delivers the ports through the relay channel. You must specify the tunnel ID.

## Authenticate with an API key

Skip token issuance and authenticate directly with an API key over WebSocket:

```bash
devbridge host <tunnelId> --api-key <key>
```

This mode still queries the tunnel's port configuration through the API, but skips the token-issuance step.

## Port refresh and Host online status

When the Host is started without explicit ports, it refreshes the tunnel's port list through the API at most once per second. Ports added with `devbridge port create` (and removed with `devbridge port delete`) are therefore applied to a running Host without a restart. See [How port changes take effect](./ports.md#how-port-changes-take-effect) for the static port mode, where a restart is required.

`devbridge show <tunnelId>` reports a **Host Online Status** field: `online` means at least one Host is connected to the tunnel and forwarding traffic; `offline` means the tunnel is not currently served by any Host.

::: tip
`devbridge limits` is an account-level quota view and does not include per-tunnel Host status; use `devbridge show <tunnelId>` for that.
:::

## Access the tunnel URL

After Host succeeds, it prints the tunnel ID and access URL, in the following format:

```text
https://<tunnelId>-<port>.devbridge-s2.hwtunnel.com
```

In addition to the local mappings set up by Connect, you can open the URL directly in a browser to access the hosted service. The access behavior depends on the port's anonymous-access policy:

| Port policy                       | Browser behavior                                                                                            |
| --------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| Allows anonymous access (`-a`)    | Open the URL directly to access it — no DevBridge identity or credentials required.                         |
| Denies anonymous access (default) | You're redirected to a sign-in page; complete authentication to obtain credentials, then you can access it. |

::: tip Two ways to access

- **Access the tunnel URL directly**: open `https://<tunnelId>-<port>.devbridge-s2.hwtunnel.com` in a browser on any device. Best for quickly sharing and verifying.
- **Access via Connect**: run `devbridge connect <tunnelId>` on another device, then access `http://localhost:<port>`. Best when you need local port mappings.

The two ways are equivalent and both reach the service on the Host device. See [Connect: connect to remote services](./connect.md).
:::

A port's anonymous-access policy is set at creation time with `-a` or `--deny-anonymous`. See [Manage ports](./ports.md).

## Request headers forwarded to the local service

The relay gateway hands the visitor's request to the local service the way a reverse proxy does, so the service can tell where the request really came from.

`Host` is forwarded **unchanged**: the local service sees the public tunnel host (`<tunnelId>-<port>.<cluster-domain>`), not a loopback address. Applications that build absolute URLs from the host, and host-based routing such as `ALLOWED_HOSTS`, Spring virtual hosts, or per-tenant subdomains, therefore behave as they do behind a normal reverse proxy.

The gateway sets the following headers on every forwarded request:

| Header              | Value                                                                                                          |
| ------------------- | -------------------------------------------------------------------------------------------------------------- |
| `X-Forwarded-For`   | The visitor's address, appended to any chain the visitor already sent: `<existing>, <client>`.                 |
| `X-Real-IP`         | Always the address of the peer that reached the gateway, i.e. the direct hop — never a visitor-supplied value. |
| `X-Forwarded-Proto` | Scheme the visitor used: `https`.                                                                              |
| `X-Forwarded-Host`  | The visitor's original `Host`, including a non-default port when the visitor used one.                         |
| `X-Forwarded-Port`  | Port the visitor connected to: taken from `Host` when it carries one, otherwise the scheme default (`443`).    |

`X-Forwarded-Proto`, `X-Forwarded-Host`, and `X-Forwarded-Port` describe the visitor-to-gateway hop, so the gateway always overwrites them and a visitor cannot forge them.

`X-Forwarded-For` instead keeps the visitor-supplied chain for auditability. Only its rightmost entry (`X-Real-IP`) is verified; treat everything to the left of it as unauthenticated input. If the gateway cannot determine the peer address, it drops `X-Forwarded-For` and `X-Real-IP` rather than forwarding an unverified value.

A local echo service sees, for a request arriving over `https`:

```json
{
  "Host": "my-tunnel-8080.example.com",
  "X-Forwarded-For": "203.0.113.9, 198.51.100.7",
  "X-Real-IP": "198.51.100.7",
  "X-Forwarded-Proto": "https",
  "X-Forwarded-Host": "my-tunnel-8080.example.com",
  "X-Forwarded-Port": "443"
}
```

Here `203.0.113.9` is an upstream proxy the visitor came through (unverified) and `198.51.100.7` is the address the gateway actually observed.

::: warning A client cannot pick the upstream `Host`
The gateway routes each request by the tunnel host name in `Host`, so a request that carries a different `Host` is not forwarded to your service — the gateway answers it instead. Read `X-Forwarded-Host` on the service side when you need the original authority; sending your own `Host` header will not pass it through.
:::

## Automatic reconnection

Host automatically tries to reconnect after brief network interruptions. The following states require manual handling:

- login credentials have expired
- the tunnel has expired or been deleted
- the Host token cannot be reissued
- no service is listening on the local port
- the current network can't reach DevBridge

Automatic reconnection doesn't recreate deleted tunnels or bypass port access policies.

## Stop Host

Press `Ctrl+C` in the Host terminal. Stopping Host only ends the current forwarding:

- persistent tunnels and port configuration are retained
- the Connect side can no longer access ports without a running Host
- run the Host command again to resume hosting

Delete tunnels you no longer use with `devbridge delete <tunnelId>`.

## Security recommendations

- Host only the ports you need for the current integration testing session.
- Confirm the port's anonymous-access policy before hosting.
- Don't print full tokens in Host output.
- Don't run ordinary development services as an administrator or root.
- Stop Host when integration testing is finished.

## Next steps

- [Connect to the tunnel from another device](./connect.md)
- [Troubleshoot Host connection issues](../reference/troubleshooting.md)
