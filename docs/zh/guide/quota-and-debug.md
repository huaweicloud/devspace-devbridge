---
title: 配额查询与调试工具
description: 使用 limits 查询配额，使用 echo 和 ping 调试隧道链路。
---

# 配额查询与调试工具

<p class="lead">DevBridge CLI 提供配额查询和链路调试命令，帮助确认资源用量和排查连接问题。</p>

## 查看配额与用量

使用 `devbridge limits` 查看当前账户的配额与用量：

```bash
devbridge limits
```

输出包含：

| 项目                     | 说明                                                                  |
| ------------------------ | --------------------------------------------------------------------- |
| 重置时间                 | 配额计量的重置时间点。                                                |
| 流量配额 / 已用流量      | 隧道转发的流量上限和当前用量。                                        |
| 活跃隧道数               | 当前工作空间中的有效隧道数量。                                        |
| 隧道 / 端口 / Host 上限  | 各资源的最大数量限制。                                                |
| 隧道带宽上限             | 单条隧道的带宽限制。                                                  |
| 单端口 HTTP 请求频率上限 | 单个 `(tunnel, port)` 的令牌桶请求频率上限；见[限额语义](#限额语义)。 |
| 单隧道并发连接上限       | 单条隧道所有端口共享的并发连接硬限制。                                |

::: tip 何时查看配额

- 创建隧道或端口失败时，确认是否达到数量上限；
- Host 或 Connect 流量异常时，确认是否达到流量或带宽上限；
- 请求被限流时，确认是否达到请求频率或并发连接上限；
- 公网 URL 返回 `429` 时，先按响应体（`rate limit exceeded` 或 `too many concurrent connections`）区分限制类型并参考[问题排查](../reference/troubleshooting.md）；网关返回 `Retry-After` 后再读取该响应头。

:::

## 限额语义

`devbridge limits` 展示的是限额配置值；数据面由中继网关按以下语义执行。

### HTTP 请求频率上限（500 次/分钟）

`maxHttpRequestsPerMinutePerPort`（500 次/分钟）是按 `(tunnel, port)` 维度建立的令牌桶：

- **突发容量等于每分钟限额**：新桶初始为满桶（500 个令牌），并以每分钟 500 个的速率补充（约每 120 ms 补充 1 个）。
- **首分钟理论上限约 2× 限额**：由于桶初始为满桶且持续补充，按令牌桶模型外推，平滑发送时首分钟理论上限约 1000 次请求（并非实测保证）。这解释了单连接 800 次/分钟为何不会触发 `429`。
- **突发时第 501 次请求在令牌补充前被拒**：初始突发耗尽后，在下一个令牌补充前到达的请求会收到 `429`，body 为 `rate limit exceeded`。
- **统计维度**：每个 `(tunnel, port)` 独立建桶，不同端口或不同隧道之间不共享额度。

### 并发连接上限（单隧道 100 个）

`maxConnectionsPerPort`（100）是**按隧道共享的硬限制**，而非单个端口各自 100 个（字段名为历史命名）：

- 同一条隧道的所有端口共享这 100 个并发连接；
- 第 101 个并发连接会收到 `429`，body 为 `too many concurrent connections`；
- 已有连接关闭后立即释放名额，此时重试即可成功。

### 限流响应头

中继网关侧的变更落地后，其返回的数据面 `429` 响应将携带：

- `Retry-After`：建议客户端等待后重试的时长；
- `RateLimit-Limit`、`RateLimit-Remaining`、`RateLimit-Reset`：当前限流窗口信息。

::: warning 当前网关行为
这些响应头由中继网关实现，不在本仓库内；该变更作为跨仓依赖项在 [huaweicloud/devbridge-infra#33](https://github.com/huaweicloud/devbridge-infra/pull/33) 跟踪，尚未在本仓库端到端验证。在所连网关返回这些响应头之前，仅能通过纯文本 body（`rate limit exceeded` 与 `too many concurrent connections`）区分两类限制，并由客户端自行退避与抖动重试。
:::

响应头存在时，优先按 `Retry-After` 等待重试；始终通过 body 文本区分触发的是哪类限制。

### 客户端处理建议

- 响应头存在时读取 `Retry-After`，按该时长叠加退避与抖动后重试；该响应头缺失时自行退避与抖动重试，避免紧密循环立即重试；
- 单隧道连接池上限设为 100 或更低，并让隧道内所有端口共享该预算，而不是每个端口各设 100；
- 单个 `(tunnel, port)` 桶饱和时，把流量分摊到多条隧道或多个端口；
- 复用 keep-alive 连接并及时关闭空闲连接；浏览器单页可能建立 6–10 个连接，SSE/WebSocket 等长连接也会占用名额。

## 使用 echo 验证链路

`devbridge echo` 启动一个 HTTP echo 服务，返回请求的详细信息，用于验证 Host 和 Connect 链路是否通畅。

### 启动 echo 服务

```bash
# 默认随机端口，监听 127.0.0.1
devbridge echo

# 指定端口和监听地址
devbridge echo -p 8080 -i 0.0.0.0
```

| 参数 | 说明                         |
| ---- | ---------------------------- |
| `-p` | 监听端口，默认随机分配。     |
| `-i` | 监听地址，默认 `127.0.0.1`。 |

### 配合 Host 验证

1. 在终端 1 启动 echo 服务：

   ```bash
   devbridge echo -p 8080
   ```

2. 在终端 2 启动 Host 托管 `8080` 端口：

   ```bash
   devbridge host -p 8080
   ```

3. 在另一台设备通过 Connect 或浏览器访问隧道地址，如果返回 echo 服务的响应，说明链路通畅。

echo 服务返回的是请求详情（方法、路径、请求头等），与 `python3 -m http.server` 返回目录列表不同，适合确认请求是否正确到达。

## 使用 ping 探测连通性

`devbridge ping` 对指定 URI 发起 HTTP ping 探测，输出状态码和延迟，用于检查隧道地址是否可达。默认持续探测直到中断（`Ctrl+C` / SIGTERM）；业务服务自身返回的 4xx/5xx 视为正常响应、继续探测，网络层失败（隧道断开、网关错误、请求未到达隧道服务）则打印错误行并立即退出，退出码 1。

### 基本用法

```bash
# 对隧道地址发起探测，默认 1000ms 间隔
devbridge ping https://<tunnelId>-8080.devbridge-s2.hwtunnel.com

# 指定探测间隔（毫秒）
devbridge ping https://<tunnelId>-8080.devbridge-s2.hwtunnel.com -i 500
```

也可以探测本地端口（例如 Connect 建立映射后）：

```bash
devbridge ping http://127.0.0.1:8080 -i 3000
```

输出形如：

```text
HTTP 200 OK -- 4 ms
```

| 参数 | 说明                              |
| ---- | --------------------------------- |
| `-i` | 探测间隔，单位为毫秒，默认 1000。 |

### 探测场景

| 探测目标                             | 说明                                       |
| ------------------------------------ | ------------------------------------------ |
| 隧道公网地址                         | 验证 Host 是否正常运行、隧道地址是否可达。 |
| `http://127.0.0.1:<port>`            | 验证 Connect 本地映射是否正常工作。        |
| `http://127.0.0.1:<port>`（Host 侧） | 确认本地服务正在监听。                     |

按 `Ctrl+C` 停止探测。

## 调试日志

任一命令追加 `-v` / `--verbose` 启用 Debug 级别日志，输出请求地址、重试次数和耗时等诊断信息：

```bash
devbridge -v host <tunnelId>
devbridge connect <tunnelId> --verbose
devbridge -v list
```

`--verbose` 不输出 API Key 或令牌明文。

## 相关内容

- [CLI 命令参考](../reference/cli.md)
- [Host：托管本地服务](./host.md)
- [Connect：连接远程服务](./connect.md)
- [问题排查](../reference/troubleshooting.md)
