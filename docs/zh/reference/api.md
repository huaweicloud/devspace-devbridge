---
title: REST API
description: 使用 DevBridge REST API 管理开发隧道、端口和访问令牌。
---

# REST API

<p class="lead">使用 API Key 管理隧道和端口，获取连接令牌，查询流量余额。</p>

## 服务地址与认证

API 基础地址：

```text
https://bridge.developer.myhuaweicloud.com   # 隧道、端口、令牌、限制接口
https://ns.developer.myhuaweicloud.com        # /v1/api-keys/check
```

本文路径均包含 `/v1` 版本前缀。每次请求携带完整 Key：

```http
X-API-Key: devbridge_<API Key 内容>
```

在 [API Key 管理页面](https://devstation.connect.huaweicloud.com/space/devbridge?tab=apikey)
创建 DevBridge Key，将完整值填入 `X-API-Key`。

```bash
export API_BASE='https://bridge.developer.myhuaweicloud.com'
export NS_API_BASE='https://ns.developer.myhuaweicloud.com'
export DEVBRIDGE_API_KEY='<完整 DevBridge API Key>'

# 凭证校验接口由独立域名提供：
curl -k -i -X POST "$NS_API_BASE/v1/api-keys/check" -H "X-API-Key: $DEVBRIDGE_API_KEY"
```

成功返回 `204 No Content`。下文请求均携带 `X-API-Key`，
请求和响应使用 JSON，字段采用 camelCase。

示例中的 `-k` 用于跳过服务器证书校验。正式调用建议启用证书校验，
使用系统信任的 CA，或通过 `--cacert` 指定 CA 证书。

## 响应与错误

业务接口成功返回 `200`，响应体为对应的对象、数组或布尔值。
认证检查成功返回 `204`。

失败使用对应的 HTTP 4xx 或 5xx 状态码：

```json
{
  "error": {
    "code": "10002",
    "message": "tunnel not found"
  }
}
```

`error.code` 和 `error.message` 必有；`target` 可选，表示错误字段。
参数校验失败可包含 `details` 数组，每项含 `code`、`target`、`message`。
使用 HTTP 状态和 `error.code` 判断错误，`message` 用于展示说明。

控制面的 `429`（包括 `42900`）使用上文的 JSON 错误结构。数据面 `429` 由中继网关在访问隧道公网 URL 时返回，响应体为纯文本（`rate limit exceeded` 或 `too many concurrent connections`），没有 `error.code`；网关侧变更落地后还将携带 `Retry-After` 以及 `RateLimit-Limit` / `RateLimit-Remaining` / `RateLimit-Reset` 响应头（该变更作为跨仓依赖项在 [huaweicloud/devbridge-infra#33](https://github.com/huaweicloud/devbridge-infra/pull/33) 跟踪，尚未在本仓库端到端验证）；在所连网关返回这些响应头之前，需仅凭 body 文本区分两类限制；不要套用控制面错误码处理，详见[公网 URL 返回 429](./troubleshooting.md)。

| HTTP 状态 | 常见错误码                                    | 含义                                                                                                                                                            |
| --------- | --------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 400       | `40000`、`11001`                              | 参数或端口无效。                                                                                                                                                |
| 401       | `40100`                                       | Key 缺失、无效或对应身份不可用。                                                                                                                                |
| 403       | `40300`、`10005`、`12001`                     | scope 不允许、无权访问隧道或账户禁用。                                                                                                                          |
| 404       | `10001`、`10002`、`11003`                     | 集群、隧道或端口不存在。                                                                                                                                        |
| 409       | `10003`、`10007`、`11002`                     | 隧道 ID、名称或端口冲突。                                                                                                                                       |
| 410       | `10004`                                       | 隧道已过期。                                                                                                                                                    |
| 429       | `10006`、`11005`、`12002`                     | 隧道数、端口数或月度流量达到额度。                                                                                                                              |
| 429       | `42900`                                       | 控制面：请求过于频繁，需降低频率并退避重试。                                                                                                                    |
| 429       | （无错误码）`rate limit exceeded`             | 数据面：该 `(tunnel, port)` 的请求频率令牌桶（500 次/分钟）已耗尽；网关侧变更落地前仅能凭 body 文本区分限制，落地后附带 `Retry-After` 与 `RateLimit-*` 响应头。 |
| 429       | （无错误码）`too many concurrent connections` | 数据面：达到单隧道并发连接硬限制（100 个，隧道内所有端口共享）；网关侧变更落地前仅能凭 body 文本区分限制，落地后附带 `Retry-After` 与 `RateLimit-*` 响应头。    |
| 500       | `50000`、`30001`                              | 内部处理或令牌生成失败。                                                                                                                                        |
| 503       | `50300`                                       | 服务暂时不可用，稍后重试。                                                                                                                                      |

## 接口概览

| 方法   | 路径                                      | 用途                                                |
| ------ | ----------------------------------------- | --------------------------------------------------- |
| POST   | `/v1/api-keys/check`                      | 校验凭据（域名 `ns.developer.myhuaweicloud.com`）。 |
| POST   | `/v1/tunnels`                             | 创建隧道。                                          |
| GET    | `/v1/tunnels`                             | 查询当前用户的有效隧道。                            |
| DELETE | `/v1/tunnels`                             | 删除当前用户的全部隧道。                            |
| GET    | `/v1/tunnels/{tunnelId}`                  | 查询详情和运行状态。                                |
| PUT    | `/v1/tunnels/{tunnelId}`                  | 更新隧道。                                          |
| DELETE | `/v1/tunnels/{tunnelId}`                  | 删除指定隧道。                                      |
| POST   | `/v1/tunnels/{tunnelId}/token?scope=host` | 签发 host 或 connect 令牌。                         |
| POST   | `/v1/tunnels/{tunnelId}/ports`            | 创建端口。                                          |
| GET    | `/v1/tunnels/{tunnelId}/ports`            | 查询端口列表。                                      |
| GET    | `/v1/tunnels/{tunnelId}/ports/{port}`     | 查询端口详情。                                      |
| PUT    | `/v1/tunnels/{tunnelId}/ports/{port}`     | 更新端口策略。                                      |
| DELETE | `/v1/tunnels/{tunnelId}/ports/{port}`     | 删除端口。                                          |
| GET    | `/v1/limits`                              | 查询限制和余额。                                    |

## 创建隧道

```http
POST /v1/tunnels
Content-Type: application/json

{
  "name": "frontend-dev",
  "description": "Frontend development",
  "expiration": 24
}
```

| 请求字段      | 类型    | 必填 | 说明                                        |
| ------------- | ------- | ---- | ------------------------------------------- |
| `name`        | string  | 是   | 长度 1–128 字符，同一用户的隧道名称唯一。   |
| `description` | string  | 否   | 最长 512 字符。                             |
| `clusterId`   | string  | 否   | 当前区域的集群 ID；省略使用服务端默认集群。 |
| `expiration`  | integer | 否   | 有效期，单位小时，默认 72，范围 1–720。     |
| `type`        | string  | 否   | `bridge` 或 `devbox`，默认 `bridge`。       |

成功响应：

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

`url` 是隧道域名；`description` 可为 `null`。
`expirationHours` 是固定时长规格，`tunnelExpiration` 是动态过期时间。
创建后通过令牌接口获取连接令牌。

## 查询隧道

`GET /v1/tunnels` 返回当前用户的有效隧道，可用 `?clusterId=...` 筛选：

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

列表响应为空数组或隧道数组。`GET /v1/tunnels/{tunnelId}` 返回与创建结果相同的字段，
以及可选的运行状态 `status`。以下是 `status` 的内容：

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

`reportedAt` 是状态更新时间，`clientConnectionCount` 是客户端连接数。
详情的 `bandwidthUsed` 是已结算的上下行总流量，按分钟更新。

## 更新和删除隧道

```http
PUT /v1/tunnels/aaaadysa
Content-Type: application/json

{
  "description": "Updated development environment",
  "expiration": 48
}
```

`name`、`description`、`expiration`、`type` 均可选，省略或传 `null` 保持不变；
清空描述可传空字符串。传入 `expiration` 会从当前时间重新计算过期时间。
更新成功直接返回 JSON 布尔值 `true`。

以下删除接口也返回 `true`，同时移除端口和运行状态：

```text
DELETE /v1/tunnels/{tunnelId}
DELETE /v1/tunnels
```

`DELETE /v1/tunnels` 删除当前用户的全部隧道，包括过期隧道。

## 签发隧道令牌

每次调用签发新令牌。`scope` 是必填查询参数，取值为 `host` 或 `connect`：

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

`lifetime` 是有效时长，单位为秒；`expiration` 是令牌过期的 Unix 秒。
建立连接时，隧道和令牌均须处于有效期内。请妥善保管令牌。

## 创建和查询端口

```http
POST /v1/tunnels/aaaadysa/ports
Content-Type: application/json

{
  "port": 8080,
  "protocol": "http",
  "allowAnonymous": false
}
```

三个字段均必填：普通端口范围为 1–65535；`protocol` 为 `http`、`https` 或 `auto`；
`allowAnonymous` 控制是否允许匿名访问该端口。

成功响应：

```json
{
  "tunnelId": "aaaadysa",
  "tunnelCode": 123456,
  "port": 8080,
  "protocol": "http",
  "allowAnonymous": false
}
```

`GET /v1/tunnels/{tunnelId}/ports` 返回端口数组，空列表为 `[]`。
`GET /v1/tunnels/{tunnelId}/ports/{port}` 返回单个端口对象。

## 更新和删除端口

```http
PUT /v1/tunnels/aaaadysa/ports/8080
Content-Type: application/json

{
  "allowAnonymous": false
}
```

`protocol` 和 `allowAnonymous` 均可选，省略或传 `null` 保持不变。
路径中的 `port` 指定目标端口。成功返回更新后的端口对象。

`DELETE /v1/tunnels/{tunnelId}/ports/{port}` 成功返回 JSON 布尔值 `true`。

## 限制与余额

`GET /v1/limits` 返回：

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

示例额度以实际响应为准。`activeTunnels` 是当前用户的有效隧道数；
`maxTunnels` 是账户下所有用户共享的上限。
`quotaBytes` 和 `remainingBytes` 也是账户共享的月度额度和余额，
按北京时间每月 1 日 00:00 重置，`resetAt` 为下次重置的 Unix 秒。

响应还包含 `maxHttpRequestsPerMinutePerPort`（500：按 `(tunnel, port)` 建桶的令牌桶）与 `maxConnectionsPerPort`（100：实际由单条隧道所有端口共享的并发连接硬限制）。详见[限额语义](../guide/quota-and-debug.md)。

## 字段约定

- `tunnelId` 是隧道标识，访问接口时填入路径的同名参数。
- 请求 `expiration` 和响应 `expirationHours` 单位为小时。
- `tunnelExpiration`、`created`、`reportedAt`、`resetAt` 和令牌 `expiration` 使用 Unix 秒，展示时转换为本地时区。
- 流量字段单位为字节，速率字段单位为字节/秒。
