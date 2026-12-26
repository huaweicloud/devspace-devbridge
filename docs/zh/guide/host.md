---
title: Host：托管本地服务
description: 使用 Host 模式把一个或多个本地端口连接到 DevBridge。
---

# Host：托管本地服务

<p class="lead">Host 运行在服务所在设备，通过出站连接把本地端口注册到 DevBridge。</p>

## 托管已有隧道

先确认本地服务正在监听：

```bash
python3 -m http.server 8080
```

确认对应端口已经配置在同一条隧道上，通过该命令查询：

```bash
devbridge port list <tunnelId>
```

然后托管已创建隧道的端口：

```bash
devbridge host <tunnelId>
```

Host 会自动申请新的 Host 令牌，加载隧道中的全部端口配置，连接中继服务并开始转发。命令在前台持续运行，按 `Ctrl+C` 停止。

托管已有隧道时，可以用 `-p` 指定端口列表：

```bash
devbridge host <tunnelId> -p 8080 -p 3000
```

列表中的端口会替换隧道已有的端口配置：缺失的端口按 `auto` 协议、禁止匿名访问创建，不在列表中的端口会从隧道移除。随后 Host 以静态端口模式转发这些端口。修改端口配置后，需要用新的端口列表重启 Host。详见[端口变更的生效机制](./ports.md#端口变更的生效机制)。

## 创建并立即托管

没有可复用隧道时，可以让 Host 创建一条临时使用的隧道：

```bash
devbridge host -p 8080 -d "隧道描述信息" -e 8
```

这里的 `-d` 和 `-e` 属于新建隧道：分别设置隧道描述和有效期小时数。它们不是端口参数。

需要稳定地址、多个端口或明确访问策略时，建议先使用 `devbridge create` 和
`devbridge port create` 完成配置，再启动 Host。

## 使用已有令牌

集成其他客户端或跳过 API 调用时，可以直接提供 JWT 令牌：

```bash
devbridge host <tunnelId> --token <jwt>
```

`--token` 模式跳过令牌签发和端口查询，端口由网关通过中继通道下发。必须显式指定隧道 ID。

## 使用 API Key 鉴权

跳过令牌签发，直接使用 API Key 通过 WebSocket 认证：

```bash
devbridge host <tunnelId> --api-key <key>
```

此模式仍会通过 API 查询隧道端口配置，但跳过 TunnelToken 签发步骤。

## 端口刷新与 Host 在线状态

未显式指定端口时，Host 会通过 API 刷新隧道的端口列表（最多每秒一次）。因此用 `devbridge port create` 新增的端口（以及用 `devbridge port delete` 移除的端口）无需重启即可应用到运行中的 Host。静态端口模式仍需重启，详见[端口变更的生效机制](./ports.md#端口变更的生效机制)。

`devbridge show <tunnelId>` 会输出 **Host 在线状态** 字段：`在线` 表示当前至少有一个 Host 连接该隧道并转发流量；`离线` 表示该隧道当前没有 Host 在服务。

::: tip
`devbridge limits` 是账户级配额视图，不包含按隧道的 Host 状态；查询隧道级状态请使用 `devbridge show <tunnelId>`。
:::

## 访问隧道地址

Host 成功后会输出隧道 ID 和访问地址，形如：

```text
https://<tunnelId>-<port>.devbridge-s2.hwtunnel.com
```

除了通过 Connect 建立本地映射访问外，也可以直接在浏览器中打开该地址访问托管的服务。访问行为取决于端口的匿名访问策略：

| 端口策略             | 浏览器访问行为                                      |
| -------------------- | --------------------------------------------------- |
| 允许匿名访问（`-a`） | 直接打开地址即可访问，不需要 DevBridge 身份或凭证。 |
| 禁止匿名访问（默认） | 跳转到登录页，完成认证获取凭证后即可访问。          |

::: tip 两种访问方式

- **直接访问隧道地址**：在任意设备浏览器中打开 `https://<tunnelId>-<port>.devbridge-s2.hwtunnel.com`，适合快速分享和验证。
- **通过 Connect 访问**：在另一台设备运行 `devbridge connect <tunnelId>`，再访问 `http://localhost:<port>`，适合需要本地端口映射的场景。

两种方式等价，都能访问 Host 托管的服务。详见[Connect：连接远程服务](./connect.md)。
:::

端口的匿名访问策略在创建端口时通过 `-a` 或 `--deny-anonymous` 指定，详见[管理端口](./ports.md)。

## 转发到本地服务的请求头

网关把访客请求交给本地服务时，按反向代理的惯例处理，本地服务因此能判断请求的真实来源。

`Host` **原样透传**：本地服务看到的是公网隧道域名（`<tunnelId>-<port>.<集群域名>`），而不是回环地址。因此依赖 Host 拼绝对 URL 的应用，以及 `ALLOWED_HOSTS`、Spring 虚拟主机、按域名分租户等基于 Host 的路由，都和在普通反向代理后面一致。

网关在每次转发的请求上设置以下请求头：

| 请求头              | 取值                                                                     |
| ------------------- | ------------------------------------------------------------------------ |
| `X-Forwarded-For`   | 访客地址，追加在访客已有链之后：`<已有>, <本次客户端>`。                 |
| `X-Real-IP`         | 始终为直连网关的对端地址，即本次连接的实际来源，不取访客提供的值。       |
| `X-Forwarded-Proto` | 访客使用的协议：`https`。                                                |
| `X-Forwarded-Host`  | 访客原始的 `Host`；访客使用了非默认端口时一并保留。                      |
| `X-Forwarded-Port`  | 访客连接到的端口：`Host` 带端口时取该端口，否则取协议默认端口（`443`）。 |

`X-Forwarded-Proto`、`X-Forwarded-Host`、`X-Forwarded-Port` 描述的是「访客 → 网关」这一跳，网关每次都覆盖写入，访客无法伪造。

`X-Forwarded-For` 则保留访客提供的链以便审计，因此**只有最右侧一项（即 `X-Real-IP`）经过校验**，其左侧内容应视为不可信输入。若网关无法确定对端地址，会删除 `X-Forwarded-For` 与 `X-Real-IP`，而不是转发未经验证的取值。

一个回显请求头的本地服务，在请求经 `https` 到达时会收到：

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

其中 `203.0.113.9` 是访客经过的上游代理（未校验），`198.51.100.7` 是网关实际观测到的地址。

::: warning 客户端无法自行指定发往源站的 `Host`
网关按 `Host` 中的隧道域名路由，因此带有其他 `Host` 的请求不会被转发到你的服务，而是由网关直接应答。需要原始域名时请在服务侧读取 `X-Forwarded-Host`；自行设置 `Host` 头无法把它透传到源站。
:::

## 自动重连

Host 在网络短暂中断后自动尝试重连。以下状态需要人工处理：

- 登录凭证已失效；
- 隧道已经过期或删除；
- Host 令牌无法重新签发；
- 本地端口没有服务监听；
- 当前网络无法连接 DevBridge。

自动重连不会重新创建已删除的隧道，也不会绕过端口访问策略。

## 停止 Host

在 Host 终端按 `Ctrl+C`。停止 Host 只结束当前转发：

- 持久隧道和端口配置仍然保留；
- Connect 端无法继续访问没有 Host 的端口；
- 再次执行 Host 命令即可恢复托管。

不再使用的隧道应通过 `devbridge delete <tunnelId>` 删除。

## 安全建议

- 只托管本次联调需要的端口；
- 托管前确认端口的匿名访问策略；
- 不在 Host 输出中打印完整令牌；
- 不使用管理员或 root 身份运行普通开发服务；
- 完成联调后停止 Host。

## 下一步

- [从另一台设备连接隧道](./connect.md)
- [排查 Host 连接问题](../reference/troubleshooting.md)
