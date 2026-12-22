---
title: REST API
description: Use the DevBridge REST API to manage tunnels, ports, and access tokens.
---

# REST API

<p class="lead">Use an API key to manage tunnels and ports, get connection tokens, and query traffic balance.</p>

## Service address and authentication

API base URL:

```text
https://bridge.developer.myhuaweicloud.com   # tunnels, ports, tokens, limits
https://ns.developer.myhuaweicloud.com        # /v1/api-keys/check
```

Paths in this document include the `/v1` version prefix. Every request carries the full API key:

```http
X-API-Key: devbridge_<API key content>
```

Create a DevBridge key on the [API key management page](https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey)
and put the full value into `X-API-Key`.

```bash
export API_BASE='https://bridge.developer.myhuaweicloud.com'
export NS_API_BASE='https://ns.developer.myhuaweicloud.com'
export DEVBRIDGE_API_KEY='<full DevBridge API key>'

# The credential-check endpoint is served on a separate host:
curl -k -i -X POST "$NS_API_BASE/v1/api-keys/check" -H "X-API-Key: $DEVBRIDGE_API_KEY"
```

A successful request returns `204 No Content`. All requests below carry `X-API-Key`;
requests and responses use JSON with camelCase fields.

The `-k` in the examples skips server certificate validation. For production calls,
keep certificate validation on, use a system-trusted CA, or pass a CA certificate via `--cacert`.

## Responses and errors

Business endpoints return `200` on success, with the response body as the corresponding object, array, or boolean.
The authentication check returns `204` on success.

Failures use the corresponding HTTP 4xx or 5xx status code:

```json
{
  "error": {
    "code": "10002",
    "message": "tunnel not found"
  }
}
```

`error.code` and `error.message` are always present; `target` is optional and indicates the error field.
Parameter-validation failures may include a `details` array, each item containing `code`, `target`, and `message`.
Use the HTTP status and `error.code` to decide how to handle the error; `message` is for display only.

Control-plane `429` responses, including `42900`, use the JSON error envelope above. Data-plane `429` responses are returned by the relay gateway when a tunnel public URL is accessed; their body is plain text (`rate limit exceeded` or `too many concurrent connections`) with no `error.code`. They will also carry `Retry-After` plus `RateLimit-Limit` / `RateLimit-Remaining` / `RateLimit-Reset` once the relay-gateway rollout lands (a cross-repository change tracked in [huaweicloud/devbridge-infra#33](https://github.com/huaweicloud/devbridge-infra/pull/33), not verified end to end in this repository); until the gateway you connect to returns these headers, distinguish the two limits by the body text. Do not apply control-plane error-code handling to them; see [Public URL returns 429](./troubleshooting.md).

| HTTP status | Common error codes                                  | Meaning                                                                                                                                                                                                                                            |
| ----------- | --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 400         | `40000`, `11001`                                    | Invalid parameter or port.                                                                                                                                                                                                                         |
| 401         | `40100`                                             | Key missing, invalid, or the corresponding identity is unavailable.                                                                                                                                                                                |
| 403         | `40300`, `10005`, `12001`                           | Scope not allowed, no access to the tunnel, or account disabled.                                                                                                                                                                                   |
| 404         | `10001`, `10002`, `11003`                           | Cluster, tunnel, or port not found.                                                                                                                                                                                                                |
| 409         | `10003`, `10007`, `11002`                           | Tunnel ID, name, or port conflict.                                                                                                                                                                                                                 |
| 410         | `10004`                                             | Tunnel has expired.                                                                                                                                                                                                                                |
| 429         | `10006`, `11005`, `12002`                           | Tunnel count, port count, or monthly traffic quota reached.                                                                                                                                                                                        |
| 429         | `42900`                                             | Control plane: requests too frequent; slow down and retry with backoff.                                                                                                                                                                            |
| 429         | _(no error code)_ `rate limit exceeded`             | Data plane: the `(tunnel, port)` request-rate token bucket (500 requests/minute) is exhausted. Body text is the only signal until the gateway rollout lands; then also carries `Retry-After` and `RateLimit-*` headers.                            |
| 429         | _(no error code)_ `too many concurrent connections` | Data plane: the tunnel-wide concurrency limit (100 concurrent connections, shared by all ports of the tunnel) is reached. Body text is the only signal until the gateway rollout lands; then also carries `Retry-After` and `RateLimit-*` headers. |
| 500         | `50000`, `30001`                                    | Internal processing or token generation failed.                                                                                                                                                                                                    |
| 503         | `50300`                                             | Service temporarily unavailable; retry later.                                                                                                                                                                                                      |

## API overview

| Method | Path                                      | Purpose                                                   |
| ------ | ----------------------------------------- | --------------------------------------------------------- |
| POST   | `/v1/api-keys/check`                      | Verify credentials (on `ns.developer.myhuaweicloud.com`). |
| POST   | `/v1/tunnels`                             | Create a tunnel.                                          |
| GET    | `/v1/tunnels`                             | Query the current user's valid tunnels.                   |
| DELETE | `/v1/tunnels`                             | Delete all of the current user's tunnels.                 |
| GET    | `/v1/tunnels/{tunnelId}`                  | Query details and runtime status.                         |
| PUT    | `/v1/tunnels/{tunnelId}`                  | Update a tunnel.                                          |
| DELETE | `/v1/tunnels/{tunnelId}`                  | Delete a specific tunnel.                                 |
| POST   | `/v1/tunnels/{tunnelId}/token?scope=host` | Issue a host or connect token.                            |
| POST   | `/v1/tunnels/{tunnelId}/ports`            | Create a port.                                            |
| GET    | `/v1/tunnels/{tunnelId}/ports`            | Query the port list.                                      |
| GET    | `/v1/tunnels/{tunnelId}/ports/{port}`     | Query a port's details.                                   |
| PUT    | `/v1/tunnels/{tunnelId}/ports/{port}`     | Update a port policy.                                     |
| DELETE | `/v1/tunnels/{tunnelId}/ports/{port}`     | Delete a port.                                            |
| GET    | `/v1/limits`                              | Query limits and balance.                                 |

## Create a tunnel

```http
POST /v1/tunnels
Content-Type: application/json

{
  "name": "frontend-dev",
  "description": "Frontend development",
  "expiration": 24
}
```

| Request field | Type    | Required | Description                                                                             |
| ------------- | ------- | -------- | --------------------------------------------------------------------------------------- |
| `name`        | string  | Yes      | 1–128 characters, unique per user.                                                      |
| `description` | string  | No       | Up to 512 characters.                                                                   |
| `clusterId`   | string  | No       | Cluster ID for the current region; defaults to the server's default cluster if omitted. |
| `expiration`  | integer | No       | Expiration in hours, default 72, range 1–720.                                           |
| `type`        | string  | No       | `bridge` or `devbox`, default `bridge`.                                                 |

Success response:

```json
{
  "name": "frontend-dev",
  "tunnelId": "aaaadysa",
  "tunnelCode": 123456,
  "clusterId": "cn-north-4-bridge",
  "description": "Frontend development",
  "bandwidthUsed": 0,
  "expirationHours": 24,
  "tunnelExpiration": 1789603200,
  "created": 1789516800,
  "url": "aaaadysa.cn-north-4-bridge.myhuaweicloud.com",
  "type": "bridge"
}
```

`url` is the tunnel domain; `description` may be `null`.
`expirationHours` is the fixed duration setting, and `tunnelExpiration` is the dynamically computed expiration time.
After creation, obtain connection tokens via the token endpoint.

## Query tunnels

`GET /v1/tunnels` returns the current user's valid tunnels and can be filtered with `?clusterId=...`:

```json
[
  {
    "tunnelId": "aaaadysa",
    "tunnelCode": 123456,
    "clusterId": "cn-north-4-bridge",
    "name": "frontend-dev",
    "description": "Frontend development",
    "expirationHours": 24,
    "tunnelExpiration": 1789603200,
    "created": 1789516800,
    "url": "aaaadysa.cn-north-4-bridge.myhuaweicloud.com",
    "portCount": 1
  }
]
```

A list response is either an empty array or an array of tunnels. `GET /v1/tunnels/{tunnelId}` returns the same fields as creation,
plus the optional runtime `status`. Here is what `status` contains:

```json
{
  "hostConnectionCount": 1,
  "clientConnectionCount": 2,
  "uploadBytesPerSecond": 1024,
  "downloadBytesPerSecond": 2048,
  "totalUploadBytes": 1048576,
  "totalDownloadBytes": 2097152,
  "reportedAt": 1789516860
}
```

`reportedAt` is the time the status was updated, and `clientConnectionCount` is the number of client connections.
The `bandwidthUsed` in details is the settled total upload and download traffic, updated every minute.

## Update and delete a tunnel

```http
PUT /v1/tunnels/aaaadysa
Content-Type: application/json

{
  "description": "Updated development environment",
  "expiration": 48
}
```

`name`, `description`, `expiration`, and `type` are all optional; omit them or pass `null` to leave them unchanged,
and pass an empty string to clear the description. Passing `expiration` recomputes the expiration time from now.
A successful update returns the JSON boolean `true` directly.

The following delete endpoints also return `true`, while removing ports and runtime status:

```text
DELETE /v1/tunnels/{tunnelId}
DELETE /v1/tunnels
```

`DELETE /v1/tunnels` deletes all of the current user's tunnels, including expired ones.

## Issue a tunnel token

Each call issues a new token. `scope` is a required query parameter, either `host` or `connect`:

```bash
curl -k -X POST "$API_BASE/v1/tunnels/aaaadysa/token?scope=host" -H "X-API-Key: $DEVBRIDGE_API_KEY"
```

```json
{
  "tunnelId": "aaaadysa",
  "scope": "host",
  "lifetime": 86400,
  "expiration": 1789603200,
  "token": "<JWT>"
}
```

`lifetime` is the validity duration in seconds; `expiration` is the Unix time (in seconds) at which the token expires.
When establishing a connection, both the tunnel and the token must be within their validity periods. Keep tokens safe.

## Create and query ports

```http
POST /v1/tunnels/aaaadysa/ports
Content-Type: application/json

{
  "port": 8080,
  "protocol": "http",
  "allowAnonymous": false
}
```

All three fields are required: the port ranges from 1 to 65535; `protocol` is `http`, `https`, or `auto`;
and `allowAnonymous` controls whether anonymous access to the port is allowed.

Success response:

```json
{
  "tunnelId": "aaaadysa",
  "tunnelCode": 123456,
  "port": 8080,
  "protocol": "http",
  "allowAnonymous": false
}
```

`GET /v1/tunnels/{tunnelId}/ports` returns an array of ports, `[]` when empty.
`GET /v1/tunnels/{tunnelId}/ports/{port}` returns a single port object.

## Update and delete a port

```http
PUT /v1/tunnels/aaaadysa/ports/8080
Content-Type: application/json

{
  "allowAnonymous": false
}
```

`protocol` and `allowAnonymous` are both optional; omit them or pass `null` to leave them unchanged.
The `port` in the path specifies the target port. On success, returns the updated port object.

`DELETE /v1/tunnels/{tunnelId}/ports/{port}` returns the JSON boolean `true` on success.

## Limits and balance

`GET /v1/limits` returns:

```json
{
  "resetAt": 1790784000,
  "quotaBytes": 53687091200,
  "remainingBytes": 53683945472,
  "activeTunnels": 1,
  "maxTunnels": 10,
  "maxPortsPerTunnel": 10,
  "maxHostsPerTunnel": 1
}
```

Example quotas are for illustration only; use the actual response. `activeTunnels` is the current user's number of valid tunnels;
`maxTunnels` is the limit shared by all users under the account.
`quotaBytes` and `remainingBytes` are also account-shared monthly quota and balance, reset at 00:00 Beijing time on the 1st of each month;
`resetAt` is the Unix time (in seconds) of the next reset.

The response also includes `maxHttpRequestsPerMinutePerPort` (500: a token bucket keyed by `(tunnel, port)`) and `maxConnectionsPerPort` (100: a hard concurrency limit that is actually shared by all ports of one tunnel). See [Limit semantics](../guide/quota-and-debug.md) for details.

## Field conventions

- `tunnelId` is the tunnel identifier; pass it in the same-named path parameter.
- The request `expiration` and response `expirationHours` are in hours.
- `tunnelExpiration`, `created`, `reportedAt`, `resetAt`, and the token `expiration` use Unix time in seconds; convert to local time for display.
- Traffic fields are in bytes; rate fields are in bytes per second.
