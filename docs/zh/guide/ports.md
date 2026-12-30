---
title: 管理端口
description: 配置隧道端口、协议和匿名访问策略。
---

# 管理端口

<p class="lead">隧道只转发已经配置的端口。每个端口拥有独立的协议和匿名访问策略。</p>

## 创建端口

创建一个明确禁止匿名访问的 HTTP 端口。端口默认也是禁止匿名访问：

```bash
devbridge port create <tunnelId> -p 8080 --protocol http --deny-anonymous
```

创建一个允许匿名访问的 HTTP 端口：

```bash
devbridge port create <tunnelId> -p 8080 --protocol http -a
```

创建一个使用默认 `auto` 协议的端口：

```bash
devbridge port create <tunnelId> -p 3000
```

创建时必须提供端口，协议默认为 `auto`。端口范围为 `1` 到 `65535`，同一条隧道内不能重复。

## 端口变更的生效机制

`devbridge port create`、`port update`、`port delete` 修改的是服务端的隧道端口配置。已经在运行的 Host 能否立即感知，取决于它的启动方式：

| Host 启动方式                                                                   | 端口变更后的行为                                                                                                                      |
| ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| 动态端口模式（不显式指定端口：`devbridge host <tunnelId>`）                     | 运行中的 Host 通过 API 刷新隧道的端口列表（最多每秒一次），并应用到下一次中继连接。新增端口通常在 1 秒左右可达，无需重启或重连 Host。 |
| 静态端口模式（`devbridge host <tunnelId> -p ...`，或使用 `--token` 且固定端口） | Host 只转发启动时指定的端口。需要重启才能生效：`devbridge host <tunnelId> -p <端口列表>`。                                            |

`port create`、`port update`、`port delete` 成功后都会输出上述规则，不会出现"创建成功但没有任何生效提示"的情况。

带隧道 ID 的 `-p` 还会把隧道的端口配置更新为给定的端口列表（创建缺失的端口、移除未列出的端口），再以静态端口模式托管。用 `devbridge port create` 新增端口后，需要用更新后的列表重启 Host。

SDK 使用者可通过 `HostConfig.OnPortsChanged` 感知刷新结果，回调参数为新增端口、移除端口和当前全量端口列表。

::: tip
排查新增端口不可达时，先用 `devbridge show <tunnelId>` 查看 **Host 在线状态** 字段。
:::

## 选择协议

| 协议    | 使用场景                 |
| ------- | ------------------------ |
| `http`  | 本地服务接收普通 HTTP。  |
| `https` | 本地服务自身提供 HTTPS。 |
| `auto`  | 由连接端自动识别协议。   |

协议描述的是 Host 侧本地服务。选择错误可能导致握手失败、连接中断或返回不可识别的数据。

## 控制匿名访问

`-a`、`--allow-anonymous` 表示该端口可匿名访问：

```bash
devbridge port create <tunnelId> -p 8080 --protocol http -a
```

`--deny-anonymous` 表示该端口必须经过身份认证：

```bash
devbridge port create <tunnelId> -p 8080 --protocol http --deny-anonymous
```

以下服务应始终禁止匿名访问：

- 管理后台；
- 调试和诊断端点；
- 包含用户数据的服务；
- 具备数据修改能力的接口。

::: warning
匿名访问意味着持有隧道地址的访问者不需要 DevBridge 身份即可访问端口。只对明确需要公开的开发内容启用。
:::

### 浏览器访问行为

在浏览器中直接打开隧道地址 `https://<tunnelId>-<port>.devbridge-s2.hwtunnel.com` 时，行为取决于端口的匿名访问策略：

- **允许匿名访问**：直接打开地址即可访问，不需要登录或凭证。
- **禁止匿名访问**：跳转到登录页，完成认证获取凭证后即可访问。

不需要在本地安装 CLI 或建立 Connect 连接，即可通过浏览器直接访问隧道地址。详见
[Host：托管本地服务](./host.md#访问隧道地址)。

## 列出端口

```bash
devbridge port list <tunnelId>
```

如果已经设置默认隧道，可以省略隧道 ID：

```bash
devbridge port list
```

## 查看端口

```bash
devbridge port show <tunnelId> -p 8080
```

结果包含隧道 ID、端口、协议和匿名访问状态。

## 更新端口

将端口改为禁止匿名访问：

```bash
devbridge port update <tunnelId> -p 8080 --deny-anonymous
```

将端口改为允许匿名访问：

```bash
devbridge port update <tunnelId> -p 8080 -a
```

更新命令只修改匿名访问策略。当前 CLI 不支持直接修改已有端口的协议；需要变更协议时，
先删除端口，再使用新协议重新创建。端口不支持描述字段，因此端口命令中没有 `-d`。

## 删除端口

```bash
devbridge port delete <tunnelId> -p 8080
```

端口没有公开的批量删除命令。需要移除整条隧道及其端口时，删除隧道。

`port delete` 在删除前会要求确认：交互式终端默认拒绝即中止，仅输入 `y`/`yes` 放行；`--yes` / `-y` 跳过确认；非交互环境（脚本/CI）必须携带 `--yes`，否则安全失败、不执行删除。

## 下一步

- [使用 Host 托管本地端口](./host.md)
- [使用 Connect 建立本地映射](./connect.md)
